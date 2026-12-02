import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

const frontend = process.cwd();
const temporary = await mkdtemp(join(tmpdir(), 'caminho-voice-'));
const processes: ReturnType<typeof Bun.spawn>[] = [];
const logs: string[] = [];
let remote: WebSocket | undefined;

function spawn(command: string[], cwd = frontend, env = Bun.env) {
  const child = Bun.spawn(command, { cwd, env, stdout: 'pipe', stderr: 'pipe' });
  processes.push(child);
  let output = '';
  for (const stream of [child.stdout, child.stderr]) {
    if (typeof stream !== 'object') continue;
    void (async () => {
      for await (const bytes of stream) {
        const chunk = new TextDecoder().decode(bytes);
        output += chunk;
        logs.push(chunk);
      }
    })();
  }
  return { child, output: () => output };
}

async function until<T>(test: () => T | Promise<T>, label: string): Promise<NonNullable<T>> {
  const deadline = Date.now() + 18000;
  for (;;) {
    const result = await test();
    if (result) return result;
    if (Date.now() > deadline) throw Error(`Timeout: ${label}`);
    await Bun.sleep(60);
  }
}

try {
  const binary = join(temporary, 'api');
  const build = spawn(['go', 'build', '-o', binary, './cmd/api'], resolve(frontend, '../backend'));
  assert.equal(await build.child.exited, 0, build.output());
  const forceRelay = process.argv.includes('--relay');
  const env = { ...Bun.env, CAMINHO_VOICE_TURN_URLS: '', CAMINHO_VOICE_TURN_SECRET_FILE: '' };
  if (forceRelay) {
    const probe = await Bun.udpSocket({ hostname: '127.0.0.1', port: 0, socket: { data() {} } });
    const relayPort = probe.port;
    probe.close();
    const secret = crypto.randomUUID() + crypto.randomUUID();
    const secretFile = join(temporary, 'turn-secret');
    const turnConfig = join(temporary, 'turn.conf');
    await writeFile(secretFile, secret, { mode: 0o600 });
    await writeFile(turnConfig, [
      'listening-ip=127.0.0.1', 'relay-ip=127.0.0.1', `listening-port=${relayPort}`,
      'realm=descompila.test', 'use-auth-secret', `static-auth-secret=${secret}`,
      'relay-threads=1', 'no-cli', 'no-tls', 'no-dtls', 'no-tcp', 'no-tcp-relay',
      'allow-loopback-peers', 'log-file=stdout', 'verbose',
      `pidfile=${join(temporary, 'turn.pid')}`, `userdb=${join(temporary, 'turn.db')}`,
    ].join('\n'), { mode: 0o600 });
    const relay = spawn([Bun.env.CAMINHO_TEST_TURN_BINARY || 'turnserver', '-c', turnConfig], temporary);
    await until(() => relay.output().includes(`UDP listener opened on: 127.0.0.1:${relayPort}`), 'Local TURN server');
    env.CAMINHO_VOICE_TURN_URLS = `turn:127.0.0.1:${relayPort}?transport=udp`;
    env.CAMINHO_VOICE_TURN_SECRET_FILE = secretFile;
  }
  const server = spawn([binary, '-addr', '127.0.0.1:0', '-db', join(temporary, 'test.db')], frontend, env);
  const api = await until(() => server.output().match(/http:\/\/127\.0\.0\.1:\d+/)?.[0], 'API startup');
  const portProbe = Bun.listen({ hostname: '127.0.0.1', port: 0, socket: { data() {} } });
  const port = portProbe.port;
  portProbe.stop();
  const base = `http://127.0.0.1:${port}`;
  const config = join(temporary, 'vite.config.mjs');
  await writeFile(config, 'export default ' + JSON.stringify({
    root: frontend, cacheDir: join(temporary, 'vite-cache'),
    server: { host: '127.0.0.1', port, strictPort: true, proxy: { '/api': { target: api, changeOrigin: false, ws: true } } },
  }));
  spawn(['bun', 'run', 'dev', '--config', config]);
  await until(async () => { try { return (await fetch(base)).ok; } catch { return false; } }, 'Vite startup');
  const profile = join(temporary, 'firefox');
  await mkdir(profile);
  // Use the browser's synthetic microphone with real WebRTC tracks and RTP.
  await writeFile(join(profile, 'user.js'), [
    'user_pref("media.navigator.streams.fake", true);',
    'user_pref("media.navigator.permission.disabled", true);',
    'user_pref("media.autoplay.default", 0);',
    'user_pref("media.peerconnection.ice.loopback", true);',
  ].join('\n'));
  const browser = spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0']);
  const endpoint = await until(() => browser.output().match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0], 'Firefox startup');
  const ws = remote = new WebSocket(endpoint + '/session');
  await until(() => ws.readyState === WebSocket.OPEN, 'WebDriver BiDi');
  let id = 0;
  const pending = new Map<number, (message: any) => void>();
  ws.onmessage = ({ data }) => {
    const message = JSON.parse(String(data));
    pending.get(message.id)?.(message);
  };
  function send(method: string, params: object): Promise<any> {
    const commandID = ++id;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => { pending.delete(commandID); reject(Error(method + ' timed out')); }, 20000);
      pending.set(commandID, message => {
        clearTimeout(timer);
        pending.delete(commandID);
        if (message.type === 'error') reject(Error(JSON.stringify(message)));
        else resolve(message.result);
      });
      ws.send(JSON.stringify({ id: commandID, method, params }));
    });
  }
  async function evaluate(context: string, expression: string) {
    const result = await send('script.evaluate', { target: { context }, expression, awaitPromise: true });
    if (result.type === 'exception') throw Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  }
  async function click(context: string, label: string, scope = 'dialog[open]') {
    const find = `[...(document.querySelector(${JSON.stringify(scope)}) ?? document).querySelectorAll('button,summary')].find(el =>
      (el.getAttribute('aria-label') === ${JSON.stringify(label)} || el.textContent.trim() === ${JSON.stringify(label)})
      && !el.disabled && !el.closest('[inert]') && el.getClientRects().length > 0)`;
    await until(() => evaluate(context, `Boolean(${find})`), label);
    await evaluate(context, `(${find}).click(); true`);
  }
  async function enterField(context: string, label: string, value: string) {
    await evaluate(context, `(() => {
      const el = [...document.querySelectorAll('dialog[open] label')].find(label => label.textContent.includes(${JSON.stringify(label)})).querySelector('input');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(el, ${JSON.stringify(value)});
      el.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
  }
  async function openRoomView(accountName?: string) {
    const { userContext } = await send('browser.createUserContext', {});
    const { context } = await send('browsingContext.create', { type: 'tab', userContext });
    await send('browsingContext.navigate', { context, url: base + '/workspace', wait: 'complete' });
    if (accountName) {
      assert.equal(await evaluate(context, `fetch('/api/auth/register', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: ${JSON.stringify(accountName)}, password: 'test-voice-photo-password', role: 'aluno' }),
      }).then(response => response.status)`), 201);
      assert.equal(await evaluate(context, `fetch('/api/auth/login', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: ${JSON.stringify(accountName)}, password: 'test-voice-photo-password' }),
      }).then(response => response.status)`), 200);
      await send('browsingContext.navigate', { context, url: base + '/workspace', wait: 'complete' });
    }
    await click(context, 'Sala');
    return context as string;
  }

  await send('session.new', { capabilities: {} });
  await send('script.addPreloadScript', { functionDeclaration: `() => {
    window.voiceTestLinks = []; window.voiceTestTracks = []; window.voiceTestSockets = [];
    window.voiceTestAudioContexts = [];
    const NativeAudioContext = window.AudioContext;
    window.AudioContext = class extends NativeAudioContext {
      constructor() {
        super();
        window.voiceTestAudioContexts.push(this);
      }
    };
    const NativePC = window.RTCPeerConnection;
    window.RTCPeerConnection = class extends NativePC {
      constructor(config) {
        super(${forceRelay ? "{ ...config, iceTransportPolicy: 'relay' }" : "config"});
        window.voiceTestLinks.push(this);
      }
    };
    const media = navigator.mediaDevices;
    if (media) {
      const original = media.getUserMedia.bind(media);
      media.getUserMedia = async (...args) => {
        if (window.voiceTestControlledMic) {
          const context = new AudioContext();
          const tone = context.createOscillator();
          const level = context.createGain();
          const output = context.createMediaStreamDestination();
          level.gain.value = .15;
          tone.connect(level).connect(output);
          tone.start();
          window.voiceTestSetInputLevel = value => { level.gain.value = value; };
          window.voiceTestTracks.push(...output.stream.getTracks());
          return output.stream;
        }
        const stream = await original(...args);
        window.voiceTestTracks.push(...stream.getTracks());
        return stream;
      };
    }
    const NativeWS = window.WebSocket;
    window.WebSocket = class extends NativeWS {
      constructor(...args) { super(...args); window.voiceTestSockets.push(this); }
    };
    window.voicePackets = async kind => {
      const active = window.voiceTestLinks.filter(pc => pc.connectionState === 'connected');
      const reports = await Promise.all(active.map(pc => pc.getStats()));
      return reports.flatMap(report => [...report.values()])
        .filter(value => value.type === kind && value.kind === 'audio')
        .reduce((sum, stat) => sum + (stat.packetsReceived ?? stat.packetsSent ?? 0), 0);
    };
  }` });

  async function enterRoom(name: string, code: string, account = false) {
    const context = await openRoomView(account ? name : undefined);
    await click(context, 'Entrar com um código');
    if (!account) await enterField(context, 'Seu nome', name);
    await enterField(context, 'Código da sala', code);
    await click(context, 'Entrar');
    return context;
  }

  async function selectProfilePhoto(context: string, width: number, height: number, color: string) {
    await click(context, 'Perfil', '.learn-rail');
    await until(() => evaluate(context, 'document.querySelector(".profile-dialog input[type=file]:enabled") !== null'), 'Profile photo input');
    await evaluate(context, `(async () => {
      const canvas = document.createElement('canvas');
      canvas.width = ${width}; canvas.height = ${height};
      const context = canvas.getContext('2d');
      context.fillStyle = ${JSON.stringify(color)};
      context.fillRect(0, 0, canvas.width, canvas.height);
      const blob = await new Promise(resolve => canvas.toBlob(resolve));
      const transfer = new DataTransfer();
      transfer.items.add(new File([blob], 'avatar.png', { type: 'image/png' }));
      const input = document.querySelector('.profile-dialog input[type=file]');
      input.files = transfer.files;
      input.dispatchEvent(new Event('change', { bubbles: true }));
      return true;
    })()`);
    await until(() => evaluate(context, 'document.querySelector(".profile-avatar img")?.naturalWidth === ' + width), 'Selected profile photo loads');
    await click(context, 'Fechar perfil');
  }

  const a = await openRoomView();
  await click(a, 'Criar sala');
  await enterField(a, 'Seu nome', 'Ana');
  await click(a, 'Criar sala');
  const code = await until(() => evaluate(a, 'document.querySelector(".room-code")?.textContent'), 'Ana creates a room');
  await send('browsingContext.setViewport', { context: a, viewport: { width: 1280, height: 800 } });
  const roomCardsAligned = () => evaluate(a, `(() => {
    const panel = document.querySelector('.room-context-content');
    const footer = panel.querySelector('.room-context-footer');
    const attachments = footer.querySelector('.room-attachments').getBoundingClientRect();
    const call = footer.querySelector('.room-voice-preview').getBoundingClientRect();
    const header = panel.querySelector('.live-room-header').getBoundingClientRect();
    const bounds = panel.getBoundingClientRect();
    const { paddingTop, paddingBottom } = getComputedStyle(panel);
    const access = panel.querySelector('.room-access').getBoundingClientRect();
    return Math.abs(bounds.top + parseFloat(paddingTop) - header.top) < 2
      && Math.abs(attachments.top - panel.querySelector('.room-live-context').getBoundingClientRect().bottom - 10) < 1 && access.height < 70
      && Math.abs(bounds.bottom - parseFloat(paddingBottom) - call.bottom) < 2
      && Math.abs(call.top - attachments.bottom - 10) < 1
      && header.left === attachments.left && header.right === attachments.right
      && call.left === attachments.left && call.right === attachments.right;
  })()`);
  await until(roomCardsAligned, 'The room code is compact and aligned with attachments and voice');
  await until(() => evaluate(a, 'document.querySelector(".room-sidebar-participants .room-participant-creator")?.closest("li")?.textContent.includes("Ana")'), 'The creator is identified in the inline list');
  assert.equal(await evaluate(a, 'Boolean(document.querySelector(".room-context-voice"))'), false);
  assert.equal(await evaluate(a, 'document.querySelector(".room-live-context").textContent.includes("Entradas e execução")'), false);
  await evaluate(a, `(() => {
    const currentFetch = window.fetch;
    window.restoreRoomFetch = () => { window.fetch = currentFetch; };
    window.fetch = async (url, options) => {
      const response = await currentFetch(url, options);
      if (typeof url !== 'string' || !/^\\/api\\/rooms\\/[a-f0-9]{32}$/.test(url) || !response.ok) return response;
      const snapshot = await response.json();
      delete snapshot.attachments;
      delete snapshot.attachmentCapacity;
      return new Response(JSON.stringify(snapshot), { headers: { 'Content-Type': 'application/json' } });
    };
  })()`);
  await click(a, 'Abrir anexos da sala');
  await until(() => evaluate(a, 'document.querySelector(".room-attachments-dialog [role=status]")?.textContent.includes("Atualize a API")'),
    'A room on an older API shows that attachment support needs an update');
  assert.equal(await evaluate(a, 'Boolean(document.querySelector(".room-attachment-picker"))'), false);
  await evaluate(a, 'window.restoreRoomFetch()');
  await until(() => evaluate(a, 'Boolean(document.querySelector(".room-attachment-picker"))'), 'Attachment controls return when the API supports them');
  await click(a, 'Fechar Anexos da sala');
  await click(a, 'Links (0)');
  assert.equal(await evaluate(a, 'Boolean(document.querySelector(".local-board"))'), false, 'Attachments work before opening the whiteboard');
  await evaluate(a, `(() => {
    const input = document.querySelector('.room-attachments-dialog input[type=url]');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'https://example.org/aula');
    input.dispatchEvent(new Event('input', { bubbles: true }));
  })()`);
  await click(a, 'Adicionar link');
  await until(() => evaluate(a, 'document.querySelector(".room-attachments-dialog .is-link a")?.href === "https://example.org/aula"'), 'The link appears in its category');
  await click(a, 'PDFs (0)');
  const selectAttachmentFiles = (pdf: boolean, imageStart: number, imageCount: number) => evaluate(a, `(() => {
    const input = document.querySelector('.room-attachments-dialog input[type=file]');
    if (!input.multiple) throw Error('The file picker must allow multiple files');
    const transfer = new DataTransfer();
    if (${pdf}) transfer.items.add(new File(['%PDF-1.4'], 'aula.pdf', { type: 'application/pdf' }));
    const pixel = Uint8Array.from(atob('R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAEALAAAAAABAAEAAAIBRAA7'), c => c.charCodeAt(0));
    for (let i = ${imageStart}; i < ${imageStart + imageCount}; i++) {
      transfer.items.add(new File([pixel], 'Imagem-' + i + '-com-nome-comprido.gif', { type: 'image/gif' }));
    }
    input.files = transfer.files;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await selectAttachmentFiles(true, 0, 1);
  await until(() => evaluate(a, 'document.querySelectorAll(".room-attachment-queue li").length === 2'), 'PDF and image wait in the selection');
  assert.equal(await evaluate(a, 'document.querySelectorAll(".room-attachment-recent li").length'), 1);
  await selectAttachmentFiles(false, 1, 30);
  await until(() => evaluate(a, 'document.querySelector(".room-attachment-error")?.textContent.includes("31 arquivos")'),
    'Selection respects the room capacity after adding a link');
  assert.equal(await evaluate(a, 'document.querySelectorAll(".room-attachment-queue li").length'), 2);
  await selectAttachmentFiles(false, 1, 11);
  await send('browsingContext.setViewport', { context: a, viewport: { width: 390, height: 550 } });
  await until(() => evaluate(a, `(() => {
    const list = document.querySelector('.room-attachment-queue');
    const button = document.querySelector('.room-attachment-send');
    return list?.scrollHeight > list.clientHeight && button?.getBoundingClientRect().bottom < innerHeight;
  })()`), 'The selection scrolls and the send button stays visible on mobile');
  await click(a, 'Enviar 13 arquivos');
  await send('browsingContext.setViewport', { context: a, viewport: { width: 1280, height: 800 } });
  await until(() => evaluate(a, 'document.querySelector(".room-attachment-status")?.textContent === "13 arquivos enviados."'), 'One action sends the mixed selection');
  await until(() => evaluate(a, 'document.querySelector(".room-attachments-dialog .is-pdf .attachment-card-action")?.getAttribute("aria-label") === "Baixar aula.pdf"'), 'The PDF appears in its category');
  await click(a, 'Imagens (12)');
  assert.equal(await evaluate(a, 'document.querySelectorAll(".room-attachments-dialog .attachment-card.is-image").length'), 12);
  assert.equal(await evaluate(a, 'document.querySelectorAll(".room-attachments-dialog .attachment-card.is-link, .room-attachments-dialog .attachment-card.is-pdf").length'), 0);
  await send('browsingContext.setViewport', { context: a, viewport: { width: 390, height: 550 } });
  await until(() => evaluate(a, `(() => {
    const dialog = document.querySelector('dialog[open]');
    const box = dialog.getBoundingClientRect();
    return box.left >= 0 && box.right <= innerWidth && box.top >= 0 && box.bottom <= innerHeight
      && dialog.scrollHeight > dialog.clientHeight && dialog.scrollWidth <= dialog.clientWidth + 1;
  })()`), 'The full attachment list scrolls inside the popup on a narrow viewport');
  await send('browsingContext.setViewport', { context: a, viewport: { width: 1280, height: 800 } });
  await click(a, 'Fechar Anexos da sala');
  await until(() => evaluate(a, 'document.querySelectorAll(".room-attachment-recent li").length === 14'), 'The larger group can be reached from the sidebar');
  await until(roomCardsAligned, 'The compact card and footer stay aligned after adding attachments');
  await send('browsingContext.setViewport', { context: a, viewport: { width: 320, height: 600 } });
  await until(() => evaluate(a, `(() => {
    const panel = document.querySelector('.room-context-content');
    const footer = panel.querySelector('.room-context-footer');
    const attachments = footer.querySelector('.room-attachments');
    const call = footer.querySelector('.room-voice-preview');
    const roomCode = document.createRange();
    roomCode.selectNodeContents(panel.querySelector('.room-code'));
    const copy = panel.querySelector('.room-copy-button');
    const box = copy.getBoundingClientRect();
    return panel.scrollWidth <= panel.clientWidth + 1 && roomCode.getClientRects().length === 1
      && copy.contains(document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2))
      && call.getBoundingClientRect().top >= attachments.getBoundingClientRect().bottom;
  })()`), 'Code, copy and footer cards fit a narrow room panel');
  await click(a, 'Menu da sala');
  await until(() => evaluate(a, `(() => {
    const menu = document.querySelector('.room-options[open] .room-popover');
    if (!menu) return false;
    const { left, right, top, bottom } = menu.getBoundingClientRect();
    return left >= 0 && right <= innerWidth && top >= 0 && bottom <= innerHeight
      && [...menu.querySelectorAll('button')].every(button => {
        const { left, right, top, bottom } = button.getBoundingClientRect();
        return button.contains(document.elementFromPoint((left + right) / 2, (top + bottom) / 2));
      });
  })()`), 'Every room menu action is reachable on a narrow viewport');
  assert.equal(await evaluate(a, 'JSON.stringify([...document.querySelectorAll(".room-options button")].map(button => button.textContent.trim()))'),
    JSON.stringify(['Reconectar', 'Atualizar estado', 'Histórico da sala', 'Sair da sala']), 'Guests see room actions without the owner-only command');
  await click(a, 'Histórico da sala', '.room-options');
  await until(() => evaluate(a, 'document.querySelector("dialog[open] h2")?.textContent === "Histórico da sala"'), 'History opens from the room menu');
  await click(a, 'Fechar Histórico da sala');
  await send('browsingContext.setViewport', { context: a, viewport: { width: 1280, height: 800 } });

  await click(a, 'Lousa');
  await click(a, 'Limpar lousa');
  assert.equal(await evaluate(a, 'Boolean(document.querySelector(".board-tools .board-attachment"))'), false);
  await click(a, 'PDFs (1)');
  assert.equal(await evaluate(a, 'Boolean(document.querySelector(".room-attachments-dialog .is-pdf"))'), true, 'Clearing the whiteboard preserves room attachments');
  const b = await enterRoom('Bia', code, true);
  await until(() => evaluate(b, 'document.querySelectorAll(".room-attachment-recent li").length === 14'), 'Late joiner receives the attachment list');
  await click(b, 'PDFs (1)');
  assert.equal(await evaluate(b, 'Boolean(document.querySelector(".room-attachments-dialog .is-pdf .attachment-remove"))'), false);
  await evaluate(b, `(() => {
    const click = HTMLAnchorElement.prototype.click;
    HTMLAnchorElement.prototype.click = function() {
      if (this.download === 'aula.pdf' && this.href.startsWith('blob:')) {
        window.testRoomPDF = fetch(this.href).then(response => response.text());
      } else {
        click.call(this);
      }
    };
    return true;
  })()`);
  await click(b, 'Baixar aula.pdf');
  await until(() => evaluate(b, 'window.testRoomPDF?.then(text => text === "%PDF-1.4")'), 'Another participant downloads the exact PDF bytes');
  await click(a, 'Remover aula.pdf');
  await until(async () => !await evaluate(a, 'Boolean(document.querySelector(".room-attachments-dialog .is-pdf"))') &&
    !await evaluate(b, 'Boolean(document.querySelector(".room-attachments-dialog .is-pdf"))'), 'Removal reaches both participants');
  await click(a, 'Links (1)');
  await click(b, 'Links (1)');
  await enterField(b, 'Link', 'https://example.com/exercicio');
  await click(b, 'Adicionar link');
  await until(() => evaluate(a, 'Array.from(document.querySelectorAll(".room-attachments-dialog .is-link a")).some(link => link.href === "https://example.com/exercicio")'),
    'A newly added link appears for an already connected participant');
  await click(b, 'Fechar Anexos da sala');
  await click(a, 'Fechar Anexos da sala');
  await click(a, 'Lousa');
  await until(() => evaluate(b, `(() => {
    const list = document.querySelector('.room-sidebar-participants');
    const rows = list?.querySelectorAll('li');
    return rows?.length === 2 && rows[0].textContent.includes('Ana')
      && Boolean(rows[0].querySelector('.room-participant-creator'))
      && rows[1].textContent.includes('Bia') && rows[1].textContent.includes('Você')
      && !rows[1].querySelector('.room-participant-creator');
  })()`), 'A participant sees the creator and their own name in the visible roster');
  await selectProfilePhoto(a, 600, 120, '#c49f3a');
  const c = await enterRoom('Cris', code);
  await click(c, 'Chamada de voz');
  const seesCallPreview = (context: string, names: string[]) => evaluate(context, `(() => {
    const panel = document.querySelector('.room-voice-preview');
    const shown = [...panel.querySelectorAll('.room-voice-roster strong')].map(el => el.textContent.trim()).sort();
    const expected = ${JSON.stringify([...names].sort())};
    return Boolean(panel.querySelector('.room-voice-join')) && !panel.querySelector('.room-voice-member-status')
      && shown.length === expected.length && shown.every((name, index) => name === expected[index]);
  })()`);
  assert.equal(await seesCallPreview(c, []), true, 'Room members have an empty preview before anyone joins voice');

  await click(a, 'Chamada de voz');
  await click(b, 'Chamada de voz');
  await click(a, 'Entrar na chamada');
  await until(() => seesCallPreview(c, ['Ana']), 'C sees A enter voice without joining');
  await click(b, 'Entrar na chamada');
  await until(() => seesCallPreview(c, ['Ana', 'Bia']), 'C sees the second participant join');
  assert.equal(await evaluate(c, 'document.querySelector(".room-voice-trigger-text small").textContent'), '2 pessoas na chamada');
  await click(c, 'Expandir chamada no editor');
  await until(() => evaluate(c, `[...document.querySelectorAll('.room-voice-tile-name')].map(el => el.textContent).sort().join(',') === 'Ana,Bia'`),
    'The expanded preview shows the participant names before joining');
  assert.equal(await evaluate(c, `window.voiceTestSockets.some(socket => socket.url.includes('/api/rooms-voice/'))
    || window.voiceTestLinks.length > 0 || window.voiceTestTracks.length > 0
    || window.voiceTestAudioContexts.length > 0 || Boolean(document.querySelector('audio'))`),
    false, 'Previewing a call starts no voice connection or audio');
  await click(c, 'Recolher chamada', '.room-voice-screen');
  const rosterSize = (context: string) => evaluate(context, 'document.querySelectorAll(".room-voice-member").length');
  await until(async () => await rosterSize(a) === 2 && await rosterSize(b) === 2, 'Both users see call roster');
  assert.equal(await evaluate(b, `(() => {
    const toggles = [...document.querySelectorAll('.room-voice-controls button[aria-pressed]')];
    return toggles.length === 2 && toggles.every(button =>
      button.querySelector('svg') && !button.textContent.trim() && button.title
      && button.getBoundingClientRect().height >= 40);
  })()`), true, 'The sidebar controls show only their icons and keep a labeled hit area');
  const hasVoiceStatus = (context: string, name: string, microphone: string, audio: string) => evaluate(context, `(() => {
    const row = [...document.querySelectorAll('.room-voice-member')].find(item =>
      item.querySelector('strong').textContent === ${JSON.stringify(name)});
    const icons = [...(row?.querySelectorAll('.room-voice-member-status [role="img"]') ?? [])];
    return icons.length === 2 && !row.querySelector('.room-voice-member-name small')
      && icons.every(icon => icon.querySelector('svg') && !icon.textContent.trim())
      && icons[0].getAttribute('aria-label') === ${JSON.stringify(microphone)}
      && icons[1].getAttribute('aria-label') === ${JSON.stringify(audio)};
  })()`);
  await until(() => hasVoiceStatus(a, 'Bia', 'Microfone desligado', 'Áudio recebido ligado'),
    'The roster shows microphone and audio as icons');
  const hasRemotePhoto = (context: string, name: string) => evaluate(context, `(() => {
    const row = [...document.querySelectorAll('.room-voice-member')].find(item => item.querySelector('strong').textContent === ${JSON.stringify(name)});
    const img = row?.querySelector('img');
    return img?.naturalWidth === 192 && img.naturalHeight === 192 && img.src.startsWith('blob:');
  })()`);
  await until(() => hasRemotePhoto(b, 'Ana'), 'A guest profile photo is visible to the other participant');
  await selectProfilePhoto(b, 120, 640, '#4a94ad');
  await until(() => hasRemotePhoto(a, 'Bia'), 'A saved profile photo change is visible during the call');
  assert.equal(await evaluate(a, 'window.voiceTestTracks.length'), 0, 'Joining is silent by default');
  await evaluate(a, 'window.voiceTestControlledMic = true');
  await click(a, 'Microfone');
  await until(() => evaluate(b, 'window.voicePackets("inbound-rtp").then(packets => packets > 3)'), 'B receives synthetic microphone packets from A');
  await until(() => evaluate(b, 'document.querySelector("audio")?.currentTime > 0'), 'B plays the incoming stream');
  const speakingAvatar = (context: string, name: string) => evaluate(context, `(() => {
    const row = [...document.querySelectorAll('.room-voice-member')].find(item =>
      item.querySelector('strong').textContent === ${JSON.stringify(name)});
    return Boolean(row?.querySelector('.room-voice-avatar[data-speaking=true]'));
  })()`);
  await until(() => speakingAvatar(b, 'Ana'), 'Remote audio lights the participant outline');
  await until(() => speakingAvatar(a, 'Ana (você)'), 'The local speaker sees their outline');
  await evaluate(a, 'window.voiceTestSetInputLevel(0); true');
  await until(async () => await speakingAvatar(b, 'Ana') === false, 'The outline turns off when the incoming audio is silent');
  assert.equal(await evaluate(a, `document.querySelector('.room-voice-controls [aria-label="Microfone"]').getAttribute('aria-pressed')`), 'true',
    'The outline follows audio level while the microphone stays on');
  await evaluate(a, 'window.voiceTestSetInputLevel(.15); true');
  await click(b, 'Microfone');
  await until(() => evaluate(a, 'window.voicePackets("inbound-rtp").then(packets => packets > 3)'), 'A receives synthetic microphone packets from B');
  await click(b, 'Áudio recebido');
  await until(() => evaluate(b, 'document.querySelector("audio")?.muted && window.voiceTestTracks.some(track => track.readyState === "live")'), 'B silences received audio and keeps sending');
  await until(() => hasVoiceStatus(b, 'Bia (você)', 'Microfone ligado', 'Áudio recebido silenciado'),
    'B sees their local audio toggle reflected in the roster');
  await until(() => hasVoiceStatus(a, 'Bia', 'Microfone ligado', 'Áudio recebido silenciado'),
    'A sees that B silenced their audio independently of the microphone');
  await evaluate(b, `window.voiceTestSockets.find(ws => ws.url.includes('/api/rooms-sync/'))?.close(); true`);
  await until(() => evaluate(b, 'window.voiceTestSockets.filter(ws => ws.url.includes("/api/rooms-sync/")).length > 1'), 'Editor reconnects separately');
  assert.equal(await evaluate(b, 'window.voiceTestLinks.length'), 1);
  assert.equal(await evaluate(b, 'window.voiceTestLinks[0].connectionState'), 'connected');
  await evaluate(b, `window.voiceTestSockets.find(ws => ws.url.includes('/api/rooms-voice/'))?.dispatchEvent(new CloseEvent('close', { code: 1006 })); true`);
  await until(() => evaluate(b, 'window.voiceTestLinks.length === 2 && window.voiceTestLinks[1].connectionState === "connected"'), 'Call reconnects and renegotiates media');
  await until(() => evaluate(a, 'window.voicePackets("inbound-rtp").then(packets => packets > 3)'), 'A receives audio after voice reconnection');
  await until(() => hasRemotePhoto(a, 'Bia'), 'The profile photo is shared again after voice reconnection');
  await until(() => evaluate(b, 'document.querySelector("audio")?.muted === true'), 'B keeps received audio muted after reconnecting');
  await until(() => hasVoiceStatus(a, 'Bia', 'Microfone ligado', 'Áudio recebido silenciado'),
    'A sees the restored audio preference after B reconnects');
  await click(b, 'Áudio recebido');
  await until(() => evaluate(b, 'document.querySelector("audio")?.muted === false'), 'B restores received audio');
  await until(() => hasVoiceStatus(a, 'Bia', 'Microfone ligado', 'Áudio recebido ligado'),
    'A sees that B restored received audio');
  await click(b, 'Microfone');
  await until(() => evaluate(b, 'window.voiceTestTracks.length === 1 && window.voiceTestTracks[0].readyState === "live" && !window.voiceTestTracks[0].enabled'), 'Muting silences the existing track');
  await click(c, 'Entrar na chamada');
  await until(() => evaluate(c, 'window.voiceTestLinks.filter(pc => pc.connectionState === "connected").length === 2'), 'Third user connects to each peer');
  await until(() => evaluate(c, 'window.voicePackets("inbound-rtp").then(packets => packets > 3)'), 'Third user receives A microphone');
  await click(b, 'Microfone');
  await until(() => evaluate(b, `window.voiceTestTracks.length === 1 && window.voiceTestTracks[0].enabled
    && window.voiceTestLinks.filter(pc => pc.connectionState === "connected").length === 2
    && window.voiceTestLinks.filter(pc => pc.connectionState === "connected")
      .every(pc => pc.getSenders().length === 1 && pc.getSenders()[0].track === window.voiceTestTracks[0])`),
    'Unmuting reuses one capture across both connected peers');
  await click(b, 'Microfone');
  const resize = (width: number) => send('browsingContext.setViewport', { context: b, viewport: { width, height: 800 } });
  const voiceFitsEditor = () => evaluate(b, `(() => {
    const rect = selector => document.querySelector(selector).getBoundingClientRect();
    const voice = rect('.room-voice-screen');
    const toolbar = rect('.learn-editor-bar');
    const footer = rect('.learn-stage-footer');
    const rail = rect('.learn-rail');
    const aligned = Math.abs(voice.left - toolbar.left) < 1 && Math.abs(voice.top - toolbar.top) < 1
      && Math.abs(voice.right - toolbar.right) < 1 && Math.abs(voice.bottom - footer.bottom) < 1;
    const railAvailable = ['Espaço livre', 'Desafios', 'Sala', 'Perfil'].every(label => {
      const button = document.querySelector('.learn-rail button[aria-label="' + label + '"]');
      const bounds = button.getBoundingClientRect();
      const left = Math.max(bounds.left, rail.left);
      const right = Math.min(bounds.right, rail.right);
      return right > left && !button.closest('[inert]')
        && button.contains(document.elementFromPoint((left + right) / 2, (bounds.top + bounds.bottom) / 2));
    });
    return aligned && voice.left >= rail.right - 1 && voice.width > 0 && railAvailable
      && document.querySelector('.learn-editor-body').inert && document.fullscreenElement === null;
  })()`);
  await resize(1280);
  await click(b, 'Expandir chamada no editor');
  await until(() => evaluate(b, 'document.querySelectorAll(".room-voice-tile").length === 3'), 'Roster appears in the editor');
  await until(voiceFitsEditor, 'Expanded call covers the editor and keeps the desktop rail usable');
  await until(() => evaluate(b, `(() => {
    const tile = document.querySelector('.room-voice-tile[aria-label^="Ana,"][data-speaking=true]');
    if (!tile) return false;
    const style = getComputedStyle(tile);
    return style.borderTopWidth === '1px' && style.animationName === 'none' && style.transitionDuration === '0s';
  })()`), 'The expanded speaker tile gets a static outline after reconnection');
  await until(() => evaluate(b, `(() => {
    const photo = document.querySelector('.room-voice-tile[aria-label^="Ana,"] img');
    const guest = document.querySelector('.room-voice-tile[aria-label^="Cris,"] .room-voice-tile-avatar');
    return photo?.naturalWidth === 192 && guest?.textContent === 'C';
  })()`), 'Expanded view shows the remote photo and falls back to initials');
  assert.equal(await evaluate(b, `[...document.querySelectorAll('.room-voice-tile')].every(tile =>
    tile.innerText === tile.querySelector('.room-voice-tile-avatar').innerText && Boolean(tile.getAttribute('aria-label'))
  )`), true, 'Expanded participants show only their avatars and keep an accessible label');
  await click(b, 'Perfil', '.learn-rail');
  await until(() => evaluate(b, 'Boolean(document.querySelector(".profile-dialog[open]"))'), 'Profile opens with the call expanded');
  await click(b, 'Fechar perfil');
  await click(b, 'Expandir navegação', '.learn-rail');
  await until(voiceFitsEditor, 'Expanded call follows the editor after expanding navigation');
  await click(b, 'Recolher navegação', '.learn-rail');
  await resize(480);
  await until(voiceFitsEditor, 'Expanded call follows the editor on a narrow viewport');
  await resize(1280);
  await evaluate(b, 'document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })); true');
  await until(() => evaluate(b, '!document.querySelector(".room-voice-screen") && !document.querySelector(".learn-editor-body").inert'), 'Escape restores the editor');
  assert.equal(await rosterSize(b), 3, 'Collapsing keeps the participant in the call');
  await click(b, 'Expandir chamada no editor');
  await click(b, 'Sair da chamada', '.room-voice-screen');
  await until(async () => await rosterSize(a) === 2 && await seesCallPreview(b, ['Ana', 'Cris']),
    'Leaving voice returns B to the preview with the remaining participants');
  assert.equal(await evaluate(b, 'document.querySelector(".room-code")?.textContent'), code);
  assert.equal(await evaluate(b, 'document.querySelectorAll("audio").length'), 0);
  await until(() => evaluate(b, 'window.voiceTestAudioContexts.every(context => context.state === "closed")'),
    'Leaving the call closes the audio analysis context');
  await click(c, 'Sair da chamada', '.room-voice-controls');
  await until(() => seesCallPreview(b, ['Ana']), 'The preview removes a participant who leaves the call');
  await click(b, 'Menu da sala');
  await click(b, 'Sair da sala', '.room-options');
  await until(() => evaluate(b, '!document.querySelector(".room-code")'), 'Leaving from the menu clears that room participation');
  assert.equal(await evaluate(a, 'document.querySelector(".room-code")?.textContent'), code, 'The remaining participants keep their room');

  console.log(`Voice call passed${forceRelay ? ' via local TURN' : ''}: presence before joining, shared attachments and photos, bidirectional RTP, speaker outline, mute, reconnect, editor overlay and leave.`);
} catch (error) {
  console.error(logs.join('').slice(-3500));
  throw error;
} finally {
  remote?.close();
  processes.reverse();
  for (const process of processes) process.kill();
  await Promise.all(processes.map(process => process.exited));
  await rm(temporary, { recursive: true, force: true });
}
