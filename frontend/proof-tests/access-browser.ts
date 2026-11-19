// Firefox with the real Vite proxy and a new API database for each run.
// Set CAMINHO_BACKEND_DIR if the API and the frontend use separate worktrees.
import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { Database } from 'bun:sqlite';

const frontend = resolve(import.meta.dir, '..');
const backend = resolve(process.env.CAMINHO_BACKEND_DIR ?? join(frontend, '..', 'backend'));
const temporary = await mkdtemp(join(tmpdir(), 'caminho-access-'));
const database = join(temporary, 'access.db');
const processes: ReturnType<typeof Bun.spawn>[] = [];
let socket: WebSocket | undefined;
let apiLogs = '', viteLogs = '', browserLogs = '';

async function collect(stream: ReadableStream<Uint8Array>, append: (chunk: string) => void) {
  for await (const chunk of stream) append(new TextDecoder().decode(chunk));
}

async function until(check: () => unknown | Promise<unknown>, label: string) {
  const deadline = Date.now() + 15000;
  while (!await check()) {
    if (Date.now() > deadline) throw Error('Timeout: ' + label + '\n' + apiLogs + viteLogs + browserLogs);
    await Bun.sleep(25);
  }
}

try {
  const binary = join(temporary, 'api');
  const build = Bun.spawn(['go', 'build', '-o', binary, './cmd/api'], {
    cwd: backend, stdout: 'inherit', stderr: 'inherit',
  });
  assert.equal(await build.exited, 0, 'build temporary API');
  const api = Bun.spawn([binary, '-addr', '127.0.0.1:0', '-db', database], { stdout: 'pipe', stderr: 'pipe' });
  processes.push(api);
  void collect(api.stdout, chunk => { apiLogs += chunk; });
  void collect(api.stderr, chunk => { apiLogs += chunk; });
  let target: string | undefined;
  await until(() => target = apiLogs.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0], 'temporary API address');

  const lease = Bun.serve({ hostname: '127.0.0.1', port: 0, fetch: () => new Response() });
  const port = lease.port!;
  await lease.stop(true);
  const base = 'http://127.0.0.1:' + port;
  const vite = Bun.spawn(['node', join(frontend, 'node_modules/vite/bin/vite.js'),
    '--host', '127.0.0.1', '--port', String(port), '--strictPort'], {
    cwd: frontend, env: { ...process.env, CAMINHO_API_TARGET: target }, stdout: 'pipe', stderr: 'pipe',
  });
  processes.push(vite);
  void collect(vite.stdout, chunk => { viteLogs += chunk; });
  void collect(vite.stderr, chunk => { viteLogs += chunk; });
  await until(async () => (await fetch(base).catch(() => null))?.ok, 'Vite address');

  const profile = join(temporary, 'firefox');
  await mkdir(profile);
  const browser = Bun.spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0'], {
    stdout: 'pipe', stderr: 'pipe',
  });
  processes.push(browser);
  void collect(browser.stdout, chunk => { browserLogs += chunk; });
  void collect(browser.stderr, chunk => { browserLogs += chunk; });
  let endpoint: string | undefined;
  await until(() => endpoint = browserLogs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0], 'Firefox');
  socket = new WebSocket(endpoint + '/session');
  await until(() => socket!.readyState === WebSocket.OPEN, 'BiDi');

  let sequence = 0;
  const pending = new Map<number, { resolve(value: any): void; reject(reason: Error): void }>();
  socket.onmessage = event => {
    const message = JSON.parse(String(event.data)), task = pending.get(message.id);
    if (!task) return;
    pending.delete(message.id);
    if (message.type === 'error') task.reject(Error(message.message));
    else task.resolve(message.result);
  };
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => {
    const id = ++sequence;
    const timer = setTimeout(() => { pending.delete(id); reject(Error(method + ' timeout')); }, 15000);
    pending.set(id, {
      resolve(value) { clearTimeout(timer); resolve(value); },
      reject(reason) { clearTimeout(timer); reject(reason); },
    });
    socket!.send(JSON.stringify({ id, method, params }));
  });
  await send('session.new', { capabilities: {} });
  await send('script.addPreloadScript', { functionDeclaration: '() => {\n' +
    'window.accessStatuses = [];\n' +
    'const request = window.fetch;\n' +
    'window.fetch = async function(resource, options) {\n' +
    ' const response = await request.call(this, resource, options);\n' +
    ' if (typeof resource === "string" && resource.startsWith("/api/auth/")) window.accessStatuses.push([resource, response.status]);\n' +
    ' return response;\n' +
    '};\n' +
  '}' });
  const { context: primary } = await send('browsingContext.create', { type: 'tab' });
  let context = primary;
  async function evaluate(expression: string) {
    const result = await send('script.evaluate', { expression, target: { context }, awaitPromise: true });
    if (result.type === 'exception') throw Error(result.exceptionDetails.text);
    return result.result.value;
  }
  const lookup = (selector: string) => 'document.querySelector(' + JSON.stringify(selector) + ')';
  async function waitFor(selector: string, label = 'control ' + selector) {
    await until(() => evaluate('Boolean(' + lookup(selector) + ')'), label);
  }
  async function click(selector: string) {
    await waitFor(selector);
    await evaluate(lookup(selector) + '.click();true');
  }
  async function fill(name: string, value: string) {
    const input = lookup('form input[name=' + name + ']');
    await evaluate('(()=>{const input=' + input + ';Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(input,' +
      JSON.stringify(value) + ');input.dispatchEvent(new Event("input",{bubbles:true}));return true;})()');
  }
  const fieldValue = (name: string) => evaluate(lookup('form input[name=' + name + ']') + '.value');
  async function key(value: string) {
    await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [
      { type: 'keyDown', value }, { type: 'keyUp', value },
    ] }] });
  }
  async function navigate(path: string) {
    await send('browsingContext.navigate', { context, url: base + path, wait: 'complete' });
  }
  async function viewport(width: number, height: number) {
    await send('browsingContext.setViewport', { context, viewport: { width, height }, devicePixelRatio: 1 });
  }
  const submit = 'form button[type=submit]';
  const profileTitle = '.profile-dialog[open] h2';
  async function currentStatus() {
    return evaluate('fetch("/api/auth/session").then(response => response.status)');
  }
  async function openProfile(label: string) {
    await click('button.profile-trigger');
    await waitFor(profileTitle, label);
  }


  async function clickText(label: string, scope = 'document') {
    const control = '(' + scope + ' && Array.from(' + scope +
      '.querySelectorAll("button, summary, a")).find(el => el.textContent.trim() === ' + JSON.stringify(label) +
      ' && !el.disabled && el.getClientRects().length > 0 && !el.closest("[inert]")))';
    await until(() => evaluate('Boolean(' + control + ')'), 'enabled control ' + label);
    await evaluate(control + '.click();true');
  }
  async function field(selector: string, value: string) {
    await waitFor(selector);
    await evaluate('(()=>{const el=' + lookup(selector) +
      ';const proto=el.tagName==="TEXTAREA"?HTMLTextAreaElement.prototype:HTMLInputElement.prototype;' +
      'Object.getOwnPropertyDescriptor(proto,"value").set.call(el,' + JSON.stringify(value) +
      ');el.dispatchEvent(new Event("input",{bubbles:true}));return true;})()');
  }
  async function writeCode(code: string) {
    await evaluate('(()=>{const editor=document.querySelector(".cm-content");editor.focus();' +
      'window.getSelection().selectAllChildren(editor);document.execCommand("insertText",false,' + JSON.stringify(code) + ');return true;})()');
  }
  async function hasText(selector: string, value: string, label: string) {
    await until(() => evaluate('Boolean(' + lookup(selector) + '?.textContent.includes(' + JSON.stringify(value) + '))'), label);
  }

  await viewport(1280, 900);
  await navigate('/');
  await waitFor('.terminal-cursor[aria-hidden=true]');
  const docs = await evaluate('Array.from(document.querySelectorAll(".actions a")).find(a=>a.textContent==="Documentação").href');
  assert.equal(await evaluate('window.accessStatuses.length'), 0);
  await click('.actions a[href="/acesso"]');
  await waitFor('.access-form');
  assert.equal(await currentStatus(), 401);
  assert.equal(await evaluate('document.querySelectorAll("input[type=radio]").length'), 0);
  await click(submit);
  await waitFor('input[name=password][aria-invalid=true]');
  assert.equal(await evaluate('document.activeElement.name'), 'name');

  const name = 'Ana á 😀';
  const password = '  uma senha Caminho 😀  ';
  await fill('name', '  Ana a\u0301 😀  ');
  await fill('password', password);
  await click('button[aria-label="Mostrar senha"]');
  assert.equal(await evaluate('document.querySelector("input[name=password]").type'), 'text');
  await evaluate('document.querySelector("[role=tab]").focus();true');
  await key('\uE014'); // ArrowRight
  await waitFor('input[type=radio][value=professor]');
  assert.equal(await fieldValue('password'), '', 'password cleared when switching tabs');
  assert.equal(await evaluate('document.activeElement.getAttribute("aria-selected")'), 'true');
  await click('input[type=radio][value=professor]');
  await fill('password', 'a'.repeat(14));
  await click(submit);
  await waitFor('input[name=password][aria-invalid=true]');
  assert.equal(await evaluate('window.accessStatuses.some(([path])=>path.endsWith("/register"))'), false);
  await fill('password', password);
  await click(submit);
  await waitFor('.access-feedback[role=status]');
  assert.equal(await fieldValue('name'), name, 'registration uses the canonical server name');
  assert.equal(await fieldValue('password'), '');
  assert.equal(await currentStatus(), 401, 'registration waits for explicit login');
  assert.equal(await evaluate('window.accessStatuses.some(([path,status])=>path.endsWith("/register")&&status===201)'), true);

  await click('[role=tab]:nth-child(2)');
  await fill('name', name.toUpperCase());
  await fill('password', password);
  await click(submit);
  await waitFor('.access-feedback[role=alert]');
  assert.equal(await evaluate('document.querySelector(".access-feedback").textContent'), 'Esse nome de acesso já está em uso.');
  assert.equal(await fieldValue('password'), '');
  await click('[role=tab]:nth-child(1)');
  await fill('password', 'uma senha de teste errada');
  await click(submit);
  await waitFor('.access-feedback[role=alert]');
  assert.equal(await evaluate('document.querySelector(".access-feedback").textContent'), 'Nome ou senha inválidos.');
  assert.equal(await fieldValue('password'), '');

  await fill('password', password);
  await click(submit);
  await waitFor('.learn-layout .cm-content');
  assert.equal(await evaluate('location.pathname + location.search + location.hash'), '/workspace');
  assert.equal(await evaluate('document.querySelector(".learn-rail nav [aria-current=page]").getAttribute("aria-label")'), 'Espaço livre');
  assert.equal(await currentStatus(), 200);
  const { cookies } = await send('storage.getCookies', { partition: { type: 'context', context } });
  const cookie = cookies.find((value: { name: string }) => value.name === 'caminho_session');
  assert.ok(cookie, 'server set a session cookie');
  assert.equal(cookie.httpOnly, true);
  assert.equal(cookie.path, '/api');
  assert.equal(await evaluate('localStorage.length + sessionStorage.length'), 0, 'access stores nothing in web storage');
  await openProfile('profile after login');
  assert.equal(await evaluate(lookup(profileTitle) + '.textContent'), name);
  assert.equal(await evaluate('document.querySelector(".profile-badge").textContent'), 'Professor');

  await send('browsingContext.reload', { context, wait: 'complete' });
  await openProfile('profile after reloading');
  await until(() => evaluate(lookup(profileTitle) + '.textContent===' + JSON.stringify(name)), 'reload restores profile from session');
  await navigate('/acesso');
  await waitFor('.access-form-heading + a[href="/workspace"]');
  assert.equal(await evaluate('document.querySelector(".access-form-heading h2").textContent'), name);
  await click('.access-form-heading + a[href="/workspace"]');
  await waitFor('.cm-content');


  const modal = 'document.querySelector("dialog[open]")';
  assert.deepEqual(
    JSON.parse(await evaluate('JSON.stringify(Array.from(document.querySelectorAll(".learn-rail nav button"), item => item.getAttribute("aria-label")))')),
    ['Espaço livre', 'Desafios', 'Sala ao vivo'],
    'the workspace navigation contains the three supported sections',
  );
  const program = 'var valor: numero\nleia valor\nexiba "Dobro: $' + '{valor * 2}"';
  await writeCode('exiba "Início"\n' + program);
  await clickText('Executar');
  await waitFor('.read-field input', 'real execution asks for the missing input');
  assert.equal(await evaluate('document.querySelector(".console-output").textContent'), 'Início\n');
  await field('.read-field input', '5');
  await clickText('Enviar entrada');
  await hasText('.console-output', 'Dobro: 10', 'program really consumes the supplied input');
  await clickText('Passo a passo');
  await waitFor('.step-explanation');
  await hasText('.step-explanation', 'Início da execução', 'step comes from the interpreter');
  await clickText('Próximo');
  await hasText('.step-explanation', 'Passo 2 de', 'step controls advance real events');
  await writeCode('exiba desconhecido');
  await clickText('Executar');
  await click('button[aria-label="Abrir diagnóstico de execução"]');
  await waitFor('.learn-diagnostics section');
  await hasText('.learn-diagnostics', 'Semântica', 'real diagnostics grouped by stage');
  await click('.learn-diagnostics article button');
  await until(() => evaluate('document.activeElement===document.querySelector(".cm-content")'), 'diagnostic moves focus to editor');

  const fixtureResponse = await fetch(target + '/api/challenges', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title: 'Dobro verificado', description: 'Leia um número e exiba o dobro.',
      initialSource: 'exiba "modelo"', testCases: [{ inputs: ['5'], expectedOutput: 'Dobro: 10\n' }] }),
  });
  assert.equal(fixtureResponse.status, 201);
  const fixture = await fixtureResponse.json();
  await writeCode(program);
  await click('button[aria-label="Desafios"]');
  await click('button[aria-label="Abrir desafio Dobro verificado"]');
  await hasText('.learn-context h1', 'Dobro verificado', 'real challenge loaded');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".cm-content .cm-line"),line=>line.textContent).join("\\n")'), program);
  await clickText('Testar solução');
  await hasText('.results-preview', '1 de 1 casos aprovados', 'test uses the real output');
  const attemptsUrl = target + '/api/challenges/' + fixture.id + '/attempts';
  assert.equal((await (await fetch(attemptsUrl)).json()).items.length, 0, 'testing does not submit an attempt');
  await clickText('Enviar solução');
  await hasText('.results-preview', 'Solução enviada e avaliada.', 'submission is confirmed by the API');
  const userId = await evaluate('fetch("/api/auth/session").then(response=>response.json()).then(result=>result.user.id)');
  const attemptPage = await (await fetch(attemptsUrl)).json();
  assert.equal(attemptPage.items[0].author.userId, userId, 'server assigns the attempt to the authenticated account');
  await openProfile('profile after submission');
  await hasText('.profile-progress-value strong', '1', 'profile reads genuine solved progress');
  await key('\uE00C');

  await click('button[aria-label="Espaço livre"]');
  await click('button[aria-label="Layout"]');
  await clickText('Editor em foco');
  await click('button[aria-label="Layout"]');
  await clickText('Salvar layout');
  await hasText('.workspace-layout-options', 'Layout salvo.', 'layout save confirmed');
  await send('browsingContext.reload', { context, wait: 'complete' });
  await waitFor('.learn-layout[data-focus="true"]', 'saved layout restored on reload');
  await click('button[aria-label="Layout"]');
  await clickText('Restaurar layout padrão');
  await waitFor('.learn-layout[data-focus="false"]', 'saved preference was removed');
  await hasText('.workspace-layout-options', 'Layout padrão restaurado.', 'layout reset confirmed');
  await key('\uE00C');

  await click('.learn-rail nav button[aria-label="Sala ao vivo"]');
  await click('.room-entry-actions .primary-button');
  await waitFor('dialog .room-form input[readonly]');
  assert.equal(await evaluate('document.querySelector("dialog .room-form input").value'), name);
  assert.equal(await evaluate('document.querySelector("dialog .room-form select:disabled").value'), 'professor');
  await field('dialog .room-form input[placeholder="Opcional"]', 'Sala Firefox');
  await click('dialog .room-form button.room-primary');
  await waitFor('.room-connection-dot[aria-label="Conectado"]');
  await waitFor('.room-code');
  const accessCode = await evaluate('document.querySelector(".room-code").textContent');

  const { userContext } = await send('browser.createUserContext', {});
  context = (await send('browsingContext.create', { type: 'window', userContext })).context;
  await navigate('/acesso');
  await waitFor('.access-form');
  assert.equal(await currentStatus(), 401, 'another browser context is anonymous');
  for (const [width, height] of [[1280, 900], [768, 900], [390, 844], [390, 420]]) {
    await viewport(width, height);
    for (const tab of [1, 2]) {
      await click('[role=tab]:nth-child(' + tab + ')');
      assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'), true, width + 'px: no horizontal overflow');
      assert.equal(await evaluate('Array.from(document.querySelectorAll("form input:not([type=radio]),form button[type=submit],.access-role-option")).every(el=>{const rect=el.getBoundingClientRect();return rect.left>=0&&rect.right<=innerWidth})'), true);
      await evaluate(lookup(submit) + '.scrollIntoView({block:"center"});true');
      assert.equal(await evaluate('(()=>{const r=' + lookup(submit) + '.getBoundingClientRect();return r.top>=0&&r.bottom<=innerHeight&&r.height>=40;})()'), true);
    }
  }
  await click('.access-guest button');
  await waitFor('.cm-content');
  await openProfile('guest profile');
  await waitFor('.profile-account a[href="/acesso"]');
  assert.equal(await currentStatus(), 401);
  assert.equal(await evaluate(lookup(profileTitle) + '.textContent'), 'Seu nome');
  await key('\uE00C'); // Escape

  const visitor = context;
  await click('button[aria-label="Sala ao vivo"]');
  await click('.room-entry-actions .secondary-button');
  await field('dialog .room-form input[autocomplete=nickname]', 'Lia convidada');
  await field('dialog .room-form input[placeholder="Código de acesso"]', accessCode);
  await click('dialog .room-form button.room-primary');
  await waitFor('.room-connection-dot[aria-label="Conectado"]');
  await click('button[aria-label="Abrir chat"]');

  context = primary;
  await click('button[aria-label="Abrir chat"]');
  await field('.room-chat textarea', 'Mensagem que chegou');
  await click('button[aria-label="Fechar chat"]');
  await click('button[aria-label="Abrir chat"]');
  assert.equal(await evaluate('document.querySelector(".room-chat textarea").value'), 'Mensagem que chegou');
  // Lose one acknowledgement after the API has committed, then retry the same intent.
  await evaluate('window.chatFetch=fetch;window.dropChatAck=true;fetch=async(url,options)=>{' +
    'const response=await window.chatFetch(url,options);if(window.dropChatAck&&String(url).endsWith("/messages")&&options?.method==="POST"){' +
    'window.dropChatAck=false;throw new TypeError("ack perdido");}return response;};true');
  await click('button[aria-label="Enviar mensagem"]');
  await hasText('.chat-send-error', 'Envio não confirmado', 'chat preserves the draft after a lost ack');
  context = visitor;
  await hasText('.chat-messages', 'Mensagem que chegou', 'another Firefox session receives the real chat message');
  assert.equal(await evaluate('document.querySelector(".chat-messages strong").textContent'), name);
  context = primary;
  await click('button[aria-label="Enviar mensagem"]');
  await until(() => evaluate('document.querySelector(".room-chat textarea").value===""'), 'retry is acknowledged');
  assert.equal(await evaluate('document.querySelectorAll(".chat-messages li").length'), 1, 'same intent appears only once');

  await writeCode('exiba "Execução registrada"');
  context = visitor;
  await hasText('.cm-content', 'Execução registrada', 'room code reaches the other session');
  context = primary;
  await clickText('Executar');
  await hasText('.ws-output', 'Execução registrada', 'shared execution still works');
  await click('summary[aria-label="Menu da sala"]');
  await clickText('Histórico da sala');
  await click('dialog[open] .resource-items li button');
  await hasText('dialog[open] .resource-snapshot', 'Execução registrada', 'history includes the shared result and source');
  await clickText('Mensagens', modal);
  await hasText('dialog[open] .chat-messages', 'Mensagem que chegou', 'history reads stored chat');
  await click('button[aria-label="Fechar Histórico da sala"]');
  await click('summary[aria-label="Menu da sala"]');
  await clickText('Encerrar sala');
  await clickText('Encerrar sala', modal);
  await hasText('.room-live-context', 'Sala encerrada', 'owner closes the live room');
  context = visitor;
  await hasText('.room-live-context', 'Sala encerrada', 'room closure reaches another participant');
  await navigate('/acesso');
  await waitFor('.access-form');
  await click('[role=tab]:nth-child(2)');
  await fill('name', 'Lia Firefox');
  await fill('password', password);
  await click(submit);
  await hasText('.access-feedback', 'Conta criada', 'second isolated account registered');
  await fill('password', password);
  await click(submit);
  await waitFor('.cm-content');
  await click('.rail-home');
  await waitFor('.terminal-cursor');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".actions a")).find(a=>a.textContent==="Documentação").href'), docs);

  context = primary;
  await clickText('Voltar ao editor');
  await clickText('Minhas salas');
  await clickText('Sala Firefox', modal);
  await clickText('Mensagens', modal);
  await hasText('dialog[open] .chat-messages', 'Mensagem que chegou', 'owner reads stored chat after room closure');
  await click('button[aria-label="Fechar Minhas salas"]');
  await openProfile('profile after opening a room');
  await click('.profile-account button');
  await waitFor('.access-form');
  assert.equal(await currentStatus(), 401, 'logout revokes the server session');
  const afterLogout = await send('storage.getCookies', { partition: { type: 'context', context } });
  assert.equal(afterLogout.cookies.some((value: { name: string }) => value.name === 'caminho_session'), false);
  await fill('name', name);
  await fill('password', password);
  await click(submit);
  await waitFor('.cm-content');
  assert.equal(await currentStatus(), 200);
  // Revoke the session in this test's temporary database to exercise the
  // normal session refresh and the linked profile's transition to guest.
  const db = new Database(database);
  try { db.run('DELETE FROM user_sessions'); } finally { db.close(); }
  await evaluate('window.dispatchEvent(new Event("focus"));true');
  await openProfile('profile after revoking the session');
  await until(() => evaluate('document.querySelector(".profile-account")?.textContent.includes("Sua sessão expirou")'), 'expired session feedback');
  assert.equal(await evaluate(lookup(profileTitle) + '.textContent'), 'Seu nome');
  await click('.profile-account a[href="/acesso"]');
  await waitFor('.access-form');

  api.kill();
  await api.exited;
  await fill('name', name);
  await fill('password', password);
  await click(submit);
  await waitFor('.access-feedback[role=alert]');
  assert.equal(await evaluate('document.querySelector(".access-feedback").textContent'), 'Não foi possível acessar o servidor. Tente novamente.');
  await click('.access-guest button');
  await waitFor('.cm-content');

  console.log('PASS real workspace: access and logout, execution with input, diagnostics and steps, tests and persisted submission, progress, saved layouts, real chat in two contexts with deduplication, room closure and historical messages. Access forms fit 1280px, 768px and 390px.');
  await send('session.end', {});
} finally {
  socket?.close();
  for (const process of processes.reverse()) process.kill();
  await Promise.all(processes.map(process => process.exited));
  await rm(temporary, { recursive: true, force: true });
}
