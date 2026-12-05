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
    'window.editorRequests = [];\n' +
    'const request = window.fetch;\n' +
    'window.fetch = async function(resource, options) {\n' +
    ' const response = await request.call(this, resource, options);\n' +
    ' if (typeof resource === "string" && resource.startsWith("/api/auth/")) window.accessStatuses.push([resource, response.status]);\n' +
    ' if (["/api/check", "/api/execute"].includes(resource)) window.editorRequests.push([resource, response.status]);\n' +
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

  async function assertLayout(presets: string[], panels: string[]) {
    await click('button[aria-label="Layout"]');
    const options = JSON.parse(await evaluate(`(() => {
      const menu = document.querySelector('.workspace-layout-options');
      const labels = selector => Array.from(menu.querySelectorAll(selector), element => element.textContent.trim());
      const [source, , target] = menu.querySelectorAll('select');
      return JSON.stringify({
        presets: labels('.layout-presets button'),
        panels: labels('fieldset:first-of-type label'),
        sources: Array.from(source.options, option => option.textContent),
        targets: Array.from(target.options, option => option.textContent),
      });
    })()`));
    assert.deepEqual(options.presets, presets);
    assert.deepEqual(options.sources, panels);
    assert.deepEqual(options.targets, panels);
    assert.deepEqual(options.panels, panels.filter(panel => panel !== 'Editor'));
    await key('\uE00C');
  }
  async function assertNoRoomTools() {
    assert.equal(await evaluate(`Boolean(document.querySelector('.local-board, .workspace-board, .room-chat, button[aria-label="Abrir chat"]'))`), false);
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
  const password = '  cam😀  ';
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
  await fill('password', 'a'.repeat(7));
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
    ['Espaço livre', 'Desafios', 'Sala'],
    'the workspace navigation contains the three supported sections',
  );
  const freePresets = ['Padrão', 'Editor em foco', 'Personalizado'];
  const freePanels = ['Editor', 'Console', 'Diagnósticos'];
  const roomPresets = ['Padrão', 'Editor em foco', 'Sala', 'Personalizado'];
  const roomPanels = ['Informações da sala', ...freePanels];
  await assertLayout(freePresets, freePanels);
  await assertNoRoomTools();

  const settledLayout = () => until(() => evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating !== "true"'), 'workspace motion settled');
  const boundsOf = async (selector: string) => JSON.parse(await evaluate(
    'JSON.stringify(' + lookup(selector) + '.getBoundingClientRect().toJSON())',
  ));
  const arrangePointer = (actions: object[]) => send('input.performActions', { context, actions: [
    { type: 'pointer', id: 'workspace-layout', parameters: { pointerType: 'mouse' }, actions },
  ] });
  const pointAt = async (selector: string, across = .5, down = .5) => {
    const rect = await boundsOf(selector);
    return { x: Math.round(rect.left + rect.width * across), y: Math.round(rect.top + rect.height * down) };
  };
  const dragFrom = async (selector: string, destination: { x: number; y: number }) => arrangePointer([
    { type: 'pointerMove', ...await pointAt(selector) },
    { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', ...destination },
  ]);
  const release = () => arrangePointer([{ type: 'pointerUp', button: 0 }]);
  const layoutButton = 'button[aria-label="Layout"]';
  const stage = '.learn-editor-body';
  const diagnostics = '.learn-diagnostics';
  const grip = diagnostics + ' .workspace-dock-handle';

  await viewport(1440, 900);
  await clickText('Abrir console');
  await click(layoutButton);
  await evaluate('Array.from(document.querySelectorAll(".workspace-layout-options label")).find(el=>el.textContent.trim()==="Diagnósticos").querySelector("input").click();true');
  await key('\uE00C');
  await waitFor(diagnostics + ':not([hidden])');
  await settledLayout();
  await evaluate('window.retainedEditor=document.querySelector(".cm-content");window.retainedConsole=document.querySelector(".bottom-console");true');
  const beforeDock = await boundsOf(diagnostics);
  await dragFrom(grip, await pointAt(stage, .95));
  await waitFor('.workspace-dock-preview[data-panel=diagnostics][data-target=editor][data-edge=right]');
  await arrangePointer([{ type: 'pointerMove', ...await pointAt(stage, .035) }]);
  await waitFor('.workspace-dock-preview[data-panel=diagnostics][data-target=editor][data-edge=left]');
  assert.equal(await evaluate('document.querySelectorAll(".workspace-drop-layer > div").length'), 1, 'only the current placement is shown');
  const proposed = await boundsOf('.workspace-dock-preview');
  assert.deepEqual(await boundsOf(diagnostics), beforeDock, 'preview does not move the real panel before release');
  await release();
  await settledLayout();
  const docked = await boundsOf(diagnostics);
  assert.ok(docked.right < (await boundsOf(stage)).left, 'dropping places diagnostics at the indicated edge');
  assert.ok(Math.abs(docked.x + 4 - proposed.x) < 1 && Math.abs(docked.width - 8 - proposed.width) < 1, 'the preview matches the resulting bounds');
  assert.equal(await evaluate('!document.querySelector(".workspace-dock-preview,.workspace-layout-options") && document.querySelector(".cm-content") === window.retainedEditor && document.querySelector(".bottom-console") === window.retainedConsole'), true, 'reordering retains the live editor and console');

  await dragFrom(grip, await pointAt(stage, .95));
  await waitFor('.workspace-dock-preview[data-edge=right]');
  await key('\uE00C');
  await release();
  assert.deepEqual(await boundsOf(diagnostics), docked, 'Escape cancels the gesture without changing placement');
  await click(grip);
  await waitFor('.workspace-layout-options', 'the grip still opens the keyboard layout menu');
  await key('\uE00C');

  await viewport(940, 640);
  const railDivider = '[role=separator][aria-label="Largura da navegação"]';
  await dragFrom(railDivider, { x: 926, y: 320 });
  await release();
  assert.equal(Math.round((await boundsOf('.learn-rail')).width), 240, 'navigation width is capped');
  const horizontalDivider = '[data-layout-divider=dock-diagnostics-editor]';
  const dividerY = (await pointAt(horizontalDivider)).y;
  await dragFrom(horizontalDivider, { x: 926, y: dividerY });
  await release();
  assert.ok((await boundsOf(stage)).width >= 399, 'extreme pointer resize keeps the editor usable');
  await dragFrom(horizontalDivider, { x: 8, y: dividerY });
  await release();
  assert.ok((await boundsOf(diagnostics)).width >= 223, 'extreme resize in the other direction keeps diagnostics readable');
  const verticalDivider = '[data-layout-divider=editor-height]';
  await evaluate(lookup(verticalDivider) + '.focus();true');
  await key('\uE011');
  assert.ok((await boundsOf('.learn-editor-bar')).height + (await boundsOf(stage)).height + (await boundsOf('.learn-stage-footer')).height >= 279);
  await key('\uE010');
  assert.ok((await boundsOf('.bottom-console')).height >= 191, 'the console retains usable height at the end of the range');

  await viewport(390, 844);
  await evaluate(lookup(railDivider) + '.focus();true');
  await key('\uE011');
  await settledLayout();
  assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true);
  assert.ok((await boundsOf(diagnostics)).bottom < (await boundsOf('.learn-editor-bar')).top, 'small screens stack the panes without crushing their width');
  const slideTouch = (actions: object[]) => send('input.performActions', { context, actions: [
    { type: 'pointer', id: 'workspace-touch', parameters: { pointerType: 'touch' }, actions },
  ] });
  await slideTouch([
    { type: 'pointerMove', ...await pointAt(grip) }, { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', ...await pointAt(stage, .5, .9), duration: 150 },
  ]);
  await waitFor('.workspace-dock-preview[data-edge=bottom]', 'touch drag previews vertical placement');
  await slideTouch([{ type: 'pointerUp', button: 0 }]);
  await settledLayout();
  assert.ok((await boundsOf(diagnostics)).top >= (await boundsOf('.learn-stage-footer')).bottom, 'touch drag docks below the editor');
  await viewport(1280, 900);
  await click(layoutButton);
  await clickText('Restaurar layout padrão');
  await hasText('.workspace-layout-options', 'Layout padrão restaurado.', 'restore layout after drag and resize');
  await key('\uE00C');

  await writeCode('escreva desconhecido');
  await hasText('.cm-caminho-diagnostic-mark', 'desconhecido', 'the wrong token is underlined while editing');
  const inline = '.cm-line .cm-caminho-diagnostic-inline';
  await hasText(inline, 'desconhecido', 'the editor shows a diagnostic beside the active line');
  assert.equal(await evaluate(lookup(inline) + '.textContent'), 'A variável "desconhecido" não foi declarada.');
  const underline = await boundsOf('.cm-caminho-diagnostic-mark');
  const message = await boundsOf(inline);
  assert.ok(message.left > underline.right && message.top < underline.bottom && message.bottom > underline.top,
    'the explanation appears at the end of the code on the same row');
  const eye = '.cm-caminho-diagnostic-eye';
  const guidance = '.cm-caminho-diagnostic-details';
  await until(async () => {
    const icon = await boundsOf(eye);
    const label = await boundsOf(inline);
    return icon.width > 0 && icon.left >= label.left - 1 && icon.right <= label.right + 1;
  }, 'the eye sits inside the inline diagnostic');
  await arrangePointer([
    { type: 'pointerMove', ...await pointAt(eye) }, { type: 'pointerDown', button: 0 }, { type: 'pointerUp', button: 0 },
  ]);
  await hasText(guidance, 'Como resolver', 'the eye opens the hint on demand');
  await hasText(guidance + ' code', 'var desconhecido = 0', 'undeclared-variable example uses the right name');
  assert.equal(await evaluate(lookup(eye) + '.getAttribute("aria-expanded")'), 'true');
  await key('\uE00C');
  await until(() => evaluate('!document.querySelector(' + JSON.stringify(guidance) + ')'), 'Escape closes the hint');
  await viewport(390, 844);
  await settledLayout();
  await until(async () => {
    const label = await boundsOf(inline);
    return label.width > 0 && label.right <= (await boundsOf('.cm-scroller')).right;
  }, 'the explanation fits in the narrow editor');
  await slideTouch([
    { type: 'pointerMove', ...await pointAt(eye) }, { type: 'pointerDown', button: 0 }, { type: 'pointerUp', button: 0 },
  ]);
  await hasText(guidance + ' code', 'var desconhecido = 0', 'tapping the eye opens the same hint on a phone');
  await evaluate(lookup('.learn-editor-bar') + '.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true })); true');
  await until(() => evaluate('!document.querySelector(' + JSON.stringify(guidance) + ')'), 'an outside pointer closes the hint');
  await viewport(1280, 900);
  await waitFor('.cm-caminho-diagnostic-number', 'line number with a diagnostic');
  assert.equal(await evaluate('window.editorRequests.some(([path, status]) => path === "/api/check" && status === 200)'), true);
  assert.equal(await evaluate('window.editorRequests.some(([path]) => path === "/api/execute")'), false);
  const checked = await evaluate('window.editorRequests.length');
  await writeCode('escreva "Tudo certo"');
  await until(() => evaluate('window.editorRequests.length > ' + checked + ' && !document.querySelector(".cm-caminho-diagnostic-mark, .cm-caminho-diagnostic-inline")'),
    'correcting the source clears the diagnostics');

  await writeCode([
    '# Teste de diagnósticos', 'var idade = 11', 'var total = idade + pontos', '',
    'escreva mensagem', '', 'decidir idade >= "dez":', '    escreva premio', 'outro:', '    escreva saldo',
    'escreva resultado',
  ].join('\n'));
  await until(() => evaluate(`(() => {
    const marked = Array.from(document.querySelectorAll('.cm-caminho-diagnostic-mark'), mark => mark.textContent);
    return ['pontos', 'mensagem', 'resultado'].every(word => marked.includes(word)) &&
      Array.from(document.querySelectorAll('.cm-caminho-diagnostic-number')).some(line => line.textContent === '7');
  })()`), 'syntax errors leave the earlier and later independent errors marked in the editor');
  await hasText(inline, 'resultado', 'the active line shows its own diagnostic alongside earlier marks');

  await writeCode('se 1 >= "texto"\n    escreva 1');
  await hasText('.cm-caminho-diagnostic-mark', '>=', 'the complete operator is marked even with a missing colon');
  await waitFor('.cm-caminho-diagnostic-end', 'the error at the end of the line has its own mark');
  await click('.cm-caminho-diagnostic-number');
  await hasText(guidance, 'Coloque dois-pontos', 'the missing colon has its own hint');
  await hasText(guidance, '10 >= 2', 'a type error on the same line keeps its own example');

  await writeCode('escreva "😀 ' + '${cafe\u0301}"');
  await until(() => evaluate('Array.from(document.querySelectorAll(".cm-caminho-diagnostic-mark"), mark => mark.textContent).join("") === "cafe\\u0301"'),
    'diagnostic offsets handle astral characters and include the full accented identifier');
  await writeCode('\ufeff');
  await hasText(inline, 'não é reconhecido', 'a pasted BOM must be checked instead of treated as an empty document');
  await key('\uE038'); // F8
  await hasText(guidance, 'Apague o caractere invisível', 'the diagnostic explains how to remove pasted invisible characters');

  await writeCode('escreva "Olá');
  await hasText(inline, 'aspas duplas', 'unterminated string is reported');
  await click(eye);
  await hasText(guidance, 'Feche o texto com aspas duplas', 'the eye opens guidance for strings');
  await hasText(guidance + ' code', 'escreva "Olá!"', 'the lexical example includes both quotes');
  assert.equal(await evaluate('document.querySelectorAll(' + JSON.stringify(guidance + ' code') + ').length'), 1,
    'diagnostics with the same example only show it once');

  await writeCode('var nome: texto\nescreva nome');
  await hasText(inline, 'ainda não foi inicializada', 'the read before initialization is reported');
  await key('\uE038'); // F8
  await hasText(guidance + ' code', 'nome = "Olá"', 'the initialization example matches the declared type');

  for (const status of [429, 503]) {
    const source = 'escreva aviso' + status;
    await evaluate(`(() => {
      const original = window.diagnosticFetch = window.fetch;
      window.diagnosticAttempts = 0;
      window.fetch = (url, options) => {
        if (url === '/api/check' && JSON.parse(options.body).source === ${JSON.stringify(source)} && ++window.diagnosticAttempts === 1) {
          return Promise.resolve(new Response('{}', { status: ${status}, headers: { 'Retry-After': '1' } }));
        }
        return original(url, options);
      };
      return true;
    })()`);
    await writeCode(source);
    await hasText(inline, 'aviso' + status, 'temporary HTTP ' + status + ' recovers without another edit');
    assert.equal(await evaluate('window.diagnosticAttempts'), 2);
    await evaluate('window.fetch = window.diagnosticFetch; true');
  }

  await evaluate(`(() => {
    const original = window.diagnosticFetch = window.fetch;
    window.fetch = (url, options) => {
      if (url === '/api/check' && JSON.parse(options.body).source === 'escreva antigo') {
        return new Promise(resolve => {
          window.releaseOldCheck = () => original(url, { ...options, signal: undefined }).then(response => { resolve(response); return true; });
        });
      }
      return original(url, options);
    };
    return true;
  })()`);
  await writeCode('escreva antigo');
  await until(() => evaluate('Boolean(window.releaseOldCheck)'), 'the first diagnostic is held back in transit');
  await writeCode('escreva atual');
  await hasText(inline, 'atual', 'current diagnostic wins while an old request is pending');
  await evaluate('window.releaseOldCheck()');
  await Bun.sleep(100);
  assert.equal(await evaluate(lookup(inline) + '.textContent'), 'A variável "atual" não foi declarada.');
  await evaluate('window.fetch = window.diagnosticFetch; true');

  await viewport(390, 844);
  await writeCode('escreva "' + 'uma linha de código muito comprida '.repeat(4) + '${faltando}"');
  await hasText(inline, 'faltando', 'long line has a diagnostic');
  const lineNumber = '.cm-caminho-diagnostic-number';
  await slideTouch([
    { type: 'pointerMove', ...await pointAt(lineNumber) }, { type: 'pointerDown', button: 0 }, { type: 'pointerUp', button: 0 },
  ]);
  const fullMessage = '.cm-caminho-diagnostic-hover';
  await hasText(fullMessage, 'faltando', 'touch on the marked number opens the full message');
  await until(async () => {
    const bounds = await boundsOf(fullMessage);
    return bounds.top >= 0 && bounds.height > 0 && bounds.right <= 391;
  }, 'the full diagnosis is visible on a phone even with horizontal scrolling');
  await evaluate('document.querySelector(".cm-content").focus(); true');
  await key('\uE00C');
  await until(() => evaluate('!document.querySelector(' + JSON.stringify(fullMessage) + ')'), 'Escape closes the diagnostic');
  await key('\uE038'); // F8
  await hasText(fullMessage, 'var faltando = 0', 'F8 opens the hint on the active line');
  await key('\uE00C');
  await viewport(390, 844);

  const consoleRead = '.execution-continue textarea';
  const program = 'var valores[2]: numero\nleia valores[0]\nescreva "Dobro: $' + '{valores[0] * 2}"\n' +
    'leia valores[1]\nescreva "Total: $' + '{valores[0] + valores[1]}"';
  await writeCode('escreva "Início"\n' + program);
  await clickText('Executar');
  await hasText('.execution-status', 'Aguardando entrada', 'real execution asks for the missing input');
  assert.equal(await evaluate('document.querySelector(".console-output").textContent'), 'Início\n');
  await waitFor(consoleRead);
  await settledLayout();
  await until(async () => {
    const fields = await boundsOf('.execution-continue-controls');
    const panel = await boundsOf('.bottom-content');
    return fields.top >= panel.top - 1 && fields.bottom <= panel.bottom + 1;
  }, 'the pending read and send button are in view on a phone');
  assert.equal(await evaluate('Boolean(document.querySelector(".execution-console > .execution-error"))'), false);
  await evaluate(lookup(consoleRead) + '.focus();true');
  await key('5');
  await key('\uE007'); // Enter
  await hasText('.console-output', 'Dobro: 10', 'Enter sends the first value to leia');
  await waitFor(consoleRead);
  await field(consoleRead, '7');
  await clickText('Enviar valor');
  await hasText('.console-output', 'Total: 12', 'the second leia receives its own value and preserves the first one');
  assert.equal(await evaluate(lookup('.console-output') + '.textContent'), 'Início\nDobro: 10\nTotal: 12\n');
  await viewport(1280, 900);
  await clickText('Ver passo a passo');
  await hasText('.execution-trace-step', 'Início da execução', 'step comes from the interpreter');
  const traceRequests = () => evaluate('window.editorRequests.filter(([path]) => path === "/api/execute").length');
  const beforeTrace = await traceRequests();
  const originalSelection = await evaluate(`(() => {
    const editor = document.querySelector('.cm-content');
    editor.focus();
    const token = editor.querySelector('.cm-line > span').firstChild;
    const selection = getSelection();
    selection.setBaseAndExtent(token, 1, token, 3);
    return JSON.stringify([selection.anchorNode?.textContent, selection.anchorOffset,
      selection.focusNode?.textContent, selection.focusOffset]);
  })()`);
  await evaluate(`Array.from(document.querySelectorAll('.execution-trace .walkthrough-controls button'))
    .find(button => button.textContent === 'Próximo').click(); true`);
  await hasText('.execution-trace-progress', 'Passo 2 de', 'step controls advance real events');
  await hasText('.execution-trace-source code', 'escreva "Início"', 'the trace shows the executed line');
  await hasText('.cm-execution-line', 'escreva "Início"', 'the source line is marked without using Ir para a linha');
  await hasText('.execution-trace-output', 'Início', 'the current step includes its emitted output');
  assert.equal(await evaluate(`(() => {
    const selection = getSelection();
    return JSON.stringify([selection.anchorNode?.textContent, selection.anchorOffset,
      selection.focusNode?.textContent, selection.focusOffset]);
  })()`), originalSelection, 'stepping preserves the editor selection');
  assert.equal(await evaluate('document.activeElement === document.querySelector(".cm-content")'), true);
  await clickText('Anterior');
  await hasText('.execution-trace-progress', 'Passo 1 de', 'step controls go back');
  assert.equal(await evaluate('Boolean(document.querySelector(".execution-trace-output"))'), false);
  assert.equal(await traceRequests(), beforeTrace, 'navigating recorded steps never re-executes the source');
  await evaluate(`(() => {
    const select = document.querySelector('.execution-trace-select select');
    select.value = '1';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    return true;
  })()`);
  await hasText('.execution-trace-progress', 'Passo 2 de', 'the step selector jumps directly');
  await viewport(390, 844);
  await settledLayout();
  const traceBounds = await boundsOf('.execution-trace');
  const traceNavBounds = await boundsOf('.execution-trace .walkthrough-controls');
  assert.ok(traceNavBounds.width > 0 && traceNavBounds.left >= traceBounds.left - 1 &&
    traceNavBounds.right <= traceBounds.right + 1, 'step controls fit in the phone-width panel');
  const tabsBounds = await boundsOf('.bottom-tabs');
  const activeTabBounds = await boundsOf('.bottom-tabs [aria-selected=true]');
  assert.ok(activeTabBounds.left >= tabsBounds.left - 1 && activeTabBounds.right <= tabsBounds.right + 1,
    'the selected tab stays visible after resizing the panel');
  await viewport(1280, 900);
  await settledLayout();
  await clickText('Ir para a linha 1');
  await until(() => evaluate('document.activeElement===document.querySelector(".cm-content")'), 'step locates the line in the editor');
  await writeCode('escreva desconhecido');
  await hasText('.execution-trace .execution-stale', 'versão executada', 'editing preserves the prior trace');
  await hasText('.execution-trace-source code', 'escreva "Início"', 'the previous source line remains visible');
  assert.equal(await evaluate('Boolean(document.querySelector(".cm-execution-line"))'), false);
  assert.equal(await evaluate('Boolean(document.querySelector(".execution-trace .execution-locate"))'), false);
  await clickText('Executar');
  await click('button[aria-label="Abrir diagnóstico de execução"]');
  await waitFor('.learn-diagnostics section');
  await hasText('.learn-diagnostics section[aria-label="Valores e variáveis"]', 'desconhecido', 'the error identifies the undeclared name');
  await click('.learn-diagnostics article button');
  await until(() => evaluate('document.activeElement===document.querySelector(".cm-content")'), 'diagnostic moves focus to editor');

  await writeCode(`funcao dobro(numero: n) como numero:
    retorne n * 2
var valores[2]: numero = {3, 4}
escolha valores[1]:
    caso 4:
        escreva dobro(valores[0])`);
  await clickText('Executar');
  await hasText('.console-output', '6', 'V2 runs from the editor');
  await clickText('Ver passo a passo');
  for (const [title, message] of [
    ['Alteração de posição', 'valores[0] recebeu 3'],
    ['Consulta de posição', 'A consulta de valores[1] encontrou 4'],
    ['Escolha de caso', 'O caso 4 foi escolhido'],
    ['Chamada de função', 'Chamada de dobro(n = 3)'],
    ['Retorno da função', 'dobro devolveu 6'],
  ]) {
    await hasText('.execution-trace-select select', title, 'the V2 step is available');
    await evaluate(`(() => {
      const select = document.querySelector('.execution-trace-select select');
      select.value = Array.from(select.options).find(option => option.textContent.endsWith(${JSON.stringify(title)})).value;
      select.dispatchEvent(new Event('change', { bubbles: true }));
      return true;
    })()`);
    await hasText('.execution-trace-explanation p', message, title);
    if (title === 'Consulta de posição') {
      await waitFor('.execution-trace-board svg[aria-label="4"]');
      await hasText('.execution-trace-board', 'valores[1]', 'the diagram shows the value read from the collection');
    }
  }

  const challengeSource = 'var x: numero\nvar y: numero\nleia x\nleia y\nescreva x * y';
  const catalogResponse = await fetch(target + '/api/challenges');
  assert.equal(catalogResponse.status, 200);
  const catalog = await catalogResponse.json();
  assert.equal(catalog.total, 30);
  assert.equal(catalog.items[0].title, 'Olá, mundo!');
  const fixture = catalog.items.find((item: { title: string }) => item.title === 'Construindo um terreno');
  assert.ok(fixture, 'the startup catalog includes the area exercise');
  await writeCode(challengeSource);
  await click('button[aria-label="Desafios"]');
  await waitFor('button[aria-label^="Abrir desafio Recordes de temperatura,"]', 'medium challenges follow the easy ones');
  await clickText('Difícil', lookup('.challenge-dialog'));
  await waitFor('button[aria-label^="Abrir desafio Encontrando duplicatas,"]', 'the difficulty filter includes all hard challenges');
  assert.equal(await evaluate('document.querySelectorAll(".preview-catalog-list li").length'), 10);
  await clickText('Todos', lookup('.challenge-dialog'));
  await click('button[aria-label^="Abrir desafio Construindo um terreno,"]');
  await hasText('.learn-context h1', 'Construindo um terreno', 'real challenge loaded');
  await assertLayout(['Padrão', 'Editor em foco', 'Desafio', 'Testes', 'Personalizado'],
    ['Enunciado', 'Editor', 'Console', 'Testes', 'Diagnósticos']);
  await assertNoRoomTools();
  const illustration = '.challenge-illustration-frame svg[role="img"]';
  await waitFor(illustration, 'the area diagram has an accessible SVG');
  const exampleInputs = () => evaluate('JSON.stringify(Array.from(document.querySelectorAll(".challenge-case-inputs pre"), el => el.textContent))');
  assert.deepEqual(JSON.parse(await exampleInputs()), ['4', '3']);
  assert.equal(await evaluate(lookup('.challenge-example-field.is-output pre') + '.textContent'), '12\n');
  await hasText('.challenge-visual-step', 'Etapa 1 de', 'the diagram starts at the first step');
  await click('button[aria-label="Reproduzir visualização"]');
  await click('button[aria-label="Pausar visualização"]');
  const pausedStep = await evaluate(lookup('.challenge-visual-step') + '.textContent');
  await Bun.sleep(900);
  assert.equal(await evaluate(lookup('.challenge-visual-step') + '.textContent'), pausedStep, 'pausing cancels playback');
  await click('button[aria-label="Próxima etapa"]');
  await hasText('.challenge-visual-step', 'Etapa 2 de', 'manual steps work');
  if (await evaluate(lookup('button[aria-label="Retomar visualização"]') + '?.getAttribute("aria-disabled")') === 'false') {
    await click('button[aria-label="Retomar visualização"]');
    await hasText('.challenge-visual-step', 'Etapa 3 de', 'playback resumes from a manual step');
  }
  await click('button[aria-label="Reiniciar visualização"]');
  await click('button[aria-label="Reproduzir visualização"]');
  await clickText('Exemplo 2', lookup('.challenge-visual'));
  await Bun.sleep(900);
  await hasText('.challenge-visual-step', 'Etapa 1 de', 'changing examples cancels play and resets the diagram');
  assert.deepEqual(JSON.parse(await exampleInputs()), ['3', '2']);
  assert.equal(await evaluate(lookup('.challenge-example-field.is-output pre') + '.textContent'), '6\n');
  await click('button[aria-label="Reproduzir visualização"]');
  await click('.challenge-illustration-toggle');
  await Bun.sleep(900);
  assert.deepEqual(JSON.parse(await exampleInputs()), ['3', '2'], 'examples are present with the illustration collapsed');
  await click('.challenge-illustration-toggle');
  await hasText('.challenge-visual-step', 'Etapa 1 de', 'collapsing the illustration stops playback');
  await click('button[aria-label="Reproduzir visualização"]');
  await click('button[aria-label="Recolher enunciado"]');
  await Bun.sleep(900);
  await click('button[aria-label="Alternar enunciado"], button[aria-label="Alternar painel lateral"]');
  await hasText('.challenge-visual-step', 'Etapa 1 de', 'collapsing the statement stops playback');
  for (const width of [390, 768, 1280]) {
    await viewport(width, 900);
    await until(() => evaluate('innerWidth === ' + width), 'challenge test viewport');
    await settledLayout();
    assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true, 'the statement fits the viewport');
    assert.ok(await evaluate(lookup('.challenge-visual') + '.scrollWidth <= ' + lookup('.challenge-visual') + '.clientWidth + 1'),
      'the example fits the statement panel');
  }
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".cm-content .cm-line"),line=>line.textContent).join("\\n")'), challengeSource);
  await clickText('Abrir console', lookup('.learn-stage-footer'));
  await click('button[data-tab="Passo a passo"]');
  const guide = lookup('.challenge-step-panel');
  const guideControls = lookup('.walkthrough-controls');
  const guideProgress = '.walkthrough-progress';
  const executions = () => evaluate('window.editorRequests.filter(([path]) => path === "/api/execute").length');
  const beforeGuide = await executions();
  await hasText(guideProgress, 'Etapa 1 de 4', 'guide starts when the challenge is opened');
  assert.equal(await evaluate(lookup('.walkthrough-example select') + '.value'), '1',
    'walkthrough uses the public example selected in the statement');
  await waitFor('.walkthrough-board svg[role="img"]', 'intermediate values have accessible SVG diagrams');
  await clickText('Próxima', guideControls);
  await hasText('.walkthrough-stage h3', 'Preencha a primeira fileira', 'heading follows the intermediate state');
  await clickText('Anterior', guideControls);
  await hasText(guideProgress, 'Etapa 1 de 4', 'back restores the initial state');
  await clickText('Reproduzir', guideControls);
  await clickText('Pausar', guideControls);
  await Bun.sleep(900);
  await hasText(guideProgress, 'Etapa 1 de 4', 'a paused step stays on screen');
  await clickText('Próxima', guideControls);
  await clickText('Retomar', guideControls);
  await click('button[data-tab="Console"]');
  await Bun.sleep(900);
  await click('button[data-tab="Passo a passo"]');
  await hasText(guideProgress, 'Etapa 2 de 4', 'switching tabs pauses and preserves the current step');
  await clickText('Retomar', guideControls);
  await hasText(guideProgress, 'Etapa 4 de 4', 'resuming plays to the last step');
  await hasText('.walkthrough-board', '6', 'the final state matches the selected public output');
  await Bun.sleep(900);
  await hasText(guideProgress, 'Etapa 4 de 4', 'the final state remains visible');
  await clickText('Reiniciar', guideControls);
  await clickText('Reproduzir', guideControls);
  await evaluate(`(() => {
    const select = document.querySelector('.walkthrough-example select');
    select.value = '0';
    select.dispatchEvent(new Event('change', {bubbles: true}));
    return true;
  })()`);
  await Bun.sleep(900);
  await hasText(guideProgress, 'Etapa 1 de 4', 'switching public examples resets the guide and cancels playback');
  assert.deepEqual(JSON.parse(await exampleInputs()), ['4', '3'], 'the statement follows the example selected in the guide');
  await clickText('Próxima', guideControls);
  await clickText('Retomar', guideControls);
  await click('button[aria-label="Recolher console"]');
  await Bun.sleep(900);
  await clickText('Abrir console', lookup('.learn-stage-footer'));
  await hasText(guideProgress, 'Etapa 2 de 4', 'collapsing the console pauses and preserves the selected step');
  for (const width of [390, 768, 1280]) {
    await viewport(width, 900);
    await until(() => evaluate('innerWidth === ' + width), 'walkthrough viewport resized');
    await settledLayout();
    assert.ok(await evaluate(lookup('.walkthrough-board') + '.scrollWidth <= ' + lookup('.walkthrough-board') + '.clientWidth + 1'),
      'the walkthrough diagram fits the console');
  }
  assert.equal(await executions(), beforeGuide, 'the walkthrough uses public data without executing the source');
  await clickText('Minha execução', guide);
  await hasText('.bottom-content .execution-muted', 'Execute um programa', 'the actual run remains a separate view');
  await clickText('Raciocínio guiado', guide);
  await hasText(guideProgress, 'Etapa 2 de 4', 'switching modes also preserves the educational step');
  await click('button[aria-label="Recolher console"]');

  await settledLayout();
  const statement = await boundsOf('.learn-context');
  async function assertStatementBesideResults() {
    await settledLayout();
    const context = await boundsOf('.learn-context');
    const console = await boundsOf('.bottom-console');
    assert.ok(Math.abs(context.height - statement.height) <= 1, 'opening or expanding results preserves the statement height');
    assert.ok(context.right <= console.left + 1 && Math.abs(context.bottom - console.bottom) <= 1,
      'the result uses the editor column beside the full-height statement');
    return console.height;
  }

  await clickText('Executar');
  await hasText('.results-preview', '2 de 2 casos aprovados', 'the toolbar runs both published sets of inputs');
  assert.equal(await evaluate('document.querySelector(".bottom-tabs [aria-selected=true]").dataset.tab'), 'Resultado');
  const normalConsoleHeight = await assertStatementBesideResults();
  await click('button[aria-label="Expandir console"]');
  assert.ok(await assertStatementBesideResults() > normalConsoleHeight, 'expanding gives the console more space in the editor column');
  await click('button[aria-label="Reduzir console"]');
  assert.equal(await assertStatementBesideResults(), normalConsoleHeight, 'reducing restores the original split');

  await click('button[data-tab="Testes"]');
  await clickText('Adicionar teste personalizado', lookup('.bottom-content'));
  const customCase = '.bottom-content .custom-test';
  await clickText('Adicionar entrada', lookup(customCase));
  const inputRow = customCase + ' .test-input-row';
  assert.equal(await evaluate('document.activeElement === ' + lookup(inputRow + ' textarea')), true, 'adding a value focuses its field');
  await field(inputRow + ':nth-of-type(1) textarea', '9');
  await field(customCase + ' .test-expected-output textarea', '36');
  await clickText('Salvar teste', lookup(customCase));
  await clickText('Executar');
  await hasText('.results-preview', '2 de 3 casos aprovados', 'a test with one missing input fails by itself');
  await hasText('.case-row:nth-child(3)', 'Faltou a entrada 2 neste caso', 'the case reports the missing read');

  await click('button[data-tab="Testes"]');
  await click('.bottom-content button[aria-label="Editar caso 3"]');
  assert.equal(await evaluate(lookup(inputRow + ' textarea') + '.value'), '9');
  await clickText('Adicionar entrada', lookup(customCase));
  await clickText('Adicionar entrada', lookup(customCase));
  await field(inputRow + ':nth-of-type(2) textarea', '99');
  await field(inputRow + ':nth-of-type(3) textarea', '4');
  await click(customCase + ' button[aria-label="Remover entrada 2"]');
  await clickText('Salvar teste', lookup(customCase));
  await clickText('Executar');
  await hasText('.results-preview', '3 de 3 casos aprovados', 'two values in one case are consumed in their displayed order');

  await click('button[data-tab="Passo a passo"]');
  await hasText('.execution-trace-progress', 'Caso 1 · Passo', 'opening the trace tab replays the first available case');
  await click('button[data-tab="Resultado"]');
  await click('.case-row:nth-child(3) > button');
  await click('button[aria-label="Ver passo a passo do caso 3"]');
  await hasText('.execution-trace-progress', 'Caso 3 · Passo', 'a passed custom case offers its own trace');
  await evaluate(`(() => {
    const select = document.querySelector('.execution-trace-select select');
    select.value = Array.from(select.options).filter(option => option.textContent.endsWith('Entrada recebida'))[1].value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    return true;
  })()`);
  await hasText('.execution-trace-explanation p', 'y recebeu 4', 'the trace uses the edited second input');
  const attemptsPath = '/api/challenges/' + fixture.id + '/attempts';
  const readHistory = async () => JSON.parse(await evaluate(
    'fetch(' + JSON.stringify(attemptsPath) + ').then(async response=>JSON.stringify({status:response.status,...await response.json()}))',
  ));
  const beforeSubmit = await readHistory();
  assert.equal(beforeSubmit.status, 200);
  assert.equal(beforeSubmit.items.length, 0, 'testing does not submit an attempt');
  await clickText('Enviar solução');
  await hasText('.results-preview', 'Solução enviada e avaliada.', 'submission is confirmed by the API');
  await hasText('.results-preview', '5 de 5 casos aprovados', 'a submission checks public and hidden cases');
  assert.equal(await evaluate('document.querySelectorAll(".case-results .case-row").length'), 2, 'only public cases have visible details');
  const userId = await evaluate('fetch("/api/auth/session").then(response=>response.json()).then(result=>result.user.id)');
  const attemptPage = await readHistory();
  assert.equal(attemptPage.items[0].author.userId, userId, 'server assigns the attempt to the authenticated account');
  const attemptPath = '/api/attempts/' + attemptPage.items[0].id;
  assert.equal((await fetch(target + attemptsPath)).status, 401, 'a guest cannot list saved attempts');
  assert.equal((await fetch(target + attemptPath)).status, 401, 'a guest cannot query a saved attempt');
  const additionSource = [
    'var largura: numero', 'var altura: numero', 'leia largura', 'leia altura',
    'var quadrados = 0', 'var fileira = 0', 'enquanto fileira < altura:',
    '    quadrados = quadrados + largura', '    fileira = fileira + 1', 'escreva quadrados',
  ].join('\n');
  await writeCode(additionSource);
  await clickText('Executar');
  await hasText('.results-preview', '3 de 3 casos aprovados', 'repeated addition passes the same cases as multiplication');
  await click('button[data-tab="Passo a passo"]');
  await hasText('.execution-trace-progress', 'Caso 1 · Passo', 'the new program has its own trace');
  await hasText('.execution-trace-select select', 'Condição da repetição', 'the second solution records its loop');
  await evaluate(`(() => {
    const select = document.querySelector('.execution-trace-select select');
    select.value = select.options[select.options.length - 1].value;
    select.dispatchEvent(new Event('change', {bubbles: true}));
    return true;
  })()`);
  assert.equal(await evaluate(lookup('.execution-trace-output pre') + '.textContent'), '12\n');
  await hasText('.execution-trace-board', 'quadrados', 'the SVG uses the names in the second solution');
  await writeCode(challengeSource);
  await openProfile('profile after submission');
  await hasText('.profile-progress-value strong', '1', 'profile reads genuine solved progress');
  const displayName = 'Prof. Ana';
  const description = 'Exercícios e soluções em Caminho ♡';
  await clickText('Editar perfil', modal);
  await field('.profile-edit-form input', displayName);
  await field('.profile-edit-form textarea', description);
  assert.equal(await evaluate('Boolean(document.querySelector(".profile-edit-form select"))'), false);
  await clickText('Salvar perfil', modal);
  await hasText(profileTitle, displayName, 'updated display name');
  await hasText('.profile-description', description, 'updated bio');
  await evaluate(`(async () => {
    const canvas = document.createElement('canvas');
    canvas.width = 120;
    canvas.height = 240;
    const drawing = canvas.getContext('2d');
    drawing.fillStyle = '#789459';
    drawing.fillRect(0, 0, canvas.width, canvas.height);
    const photo = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'));
    const picker = document.querySelector('.profile-dialog input[type=file]');
    const files = new DataTransfer();
    files.items.add(new File([photo], 'perfil.png', {type: 'image/png'}));
    picker.files = files.files;
    picker.dispatchEvent(new Event('change', {bubbles: true}));
    return true;
  })()`);
  const avatar = '.profile-avatar img';
  await until(() => evaluate(lookup(avatar) + '?.naturalHeight===240'), 'account photo loaded');
  const photoPath = await evaluate(lookup(avatar) + '.getAttribute("src")');
  assert.ok(photoPath.startsWith('/api/me/profile/photo?v='));
  async function assertSavedProfile() {
    await hasText(profileTitle, displayName, 'account name restored');
    await hasText('.profile-description', description, 'account bio restored');
    await hasText('.profile-progress-value strong', '1', 'account progress restored');
    await until(() => evaluate(lookup(avatar) + '?.naturalHeight===240'), 'account photo restored');
    assert.equal(await evaluate(lookup(avatar) + '.getAttribute("src")'), photoPath);
    await until(() => evaluate('document.querySelector(".profile-trigger img")?.naturalWidth===120'), 'rail uses the saved photo');
  }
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
  await openProfile('saved profile after reload');
  await assertSavedProfile();
  await key('\uE00C');

  await click('.learn-rail nav button[aria-label="Sala"]');
  await assertLayout(roomPresets, roomPanels);
  await assertNoRoomTools();
  await click('.room-entry-actions .primary-button');
  await waitFor('dialog .room-form input[readonly]');
  assert.equal(await evaluate('document.querySelector("dialog .room-form input").value'), name);
  assert.equal(await evaluate('document.querySelector("dialog .room-form select:disabled").value'), 'professor');
  assert.equal(await evaluate('document.querySelector("dialog .room-form").textContent.includes("Nome da sala")'), false,
    'room creation keeps participant identification without a room name field');
  await click('dialog .room-form button.room-primary');
  await waitFor('.room-connection-dot[aria-label="Conectado"]');
  await waitFor('.room-code');
  const accessCode = await evaluate('document.querySelector(".room-code").textContent');
  await assertLayout(roomPresets, [...roomPanels, 'Lousa', 'Chat']);
  await clickText('Lousa');
  await waitFor('.workspace-board:not([hidden]) .local-board');
  const editorToolbar = '.learn-editor-bar';
  const boardToolbar = '.workspace-board .board-tools';
  const roomSidebarToggle = editorToolbar + ' [aria-label="Alternar informações da sala"]';
  const boardDivider = '[data-layout-divider="board-width"]';
  async function assertToolbarRow(selector: string, label: string) {
    const buttons = JSON.parse(await evaluate(`JSON.stringify(Array.from(${lookup(selector)}.querySelectorAll('button')).filter(button => button.getClientRects().length).map(button => {
      const rect = button.getBoundingClientRect();
      return { label: button.getAttribute('aria-label') || button.textContent.trim(), x: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
    }))`));
    const bar = await boundsOf(selector);
    assert.ok(buttons.length > 0 && buttons.every(button => Math.abs(button.y - buttons[0].y) < 2 &&
      button.x >= bar.left - 1 && button.right <= bar.right + 1), label + ' stays in one usable row ' + JSON.stringify(buttons));
    assert.equal(await evaluate(`(() => {
      const bar = ${lookup(selector)};
      return [bar, bar.querySelector('.file-identity')].filter(Boolean).some(element => element.scrollWidth > element.clientWidth + 1);
    })()`), false, label + ' has room for every control');
  }
  await click(roomSidebarToggle);
  await viewport(1040, 760);
  await waitFor(boardDivider + '[aria-orientation="vertical"]');
  await settledLayout();
  await evaluate(lookup(boardDivider) + '.focus();true');
  await key('\uE011');
  assert.ok(Math.abs((await boundsOf(editorToolbar)).width - 400) < 1, 'editor reached its side-by-side minimum');
  await assertToolbarRow(editorToolbar, 'editor at 400px inside the room');
  await key('\uE010');
  assert.ok(Math.abs((await boundsOf('.workspace-board')).width - 304) < 1, 'board reached its side-by-side minimum');
  await assertToolbarRow(boardToolbar, 'board at 304px inside the room');
  await click(boardToolbar + ' [aria-label="Mais formas"]');
  assert.ok(await evaluate('document.querySelector(".board-shape-menu .board-arrow-option").getClientRects().length'));
  await click('.board-shape-menu button[aria-label="Seta"]');
  await until(() => evaluate(lookup(boardToolbar + ' .board-compact-arrow[aria-pressed="true"]') + '?.getClientRects().length'),
    'arrow is available in the compact shape tools');

  for (const width of [390, 320]) {
    await viewport(width, 844);
    await until(() => evaluate(lookup(editorToolbar) + `.getBoundingClientRect().width < ${width - 50}`), 'room sized for a phone');
    await settledLayout();
    await assertToolbarRow(editorToolbar, 'room editor at viewport ' + width);
    await assertToolbarRow(boardToolbar, 'room board at viewport ' + width);
  }
  await viewport(1280, 900);
  await settledLayout();
  await evaluate('document.querySelector(".learn-layout").scrollTop=0;true');
  await click(roomSidebarToggle);
  await click('button[aria-label="Abrir chat"]');
  await waitFor('.workspace-chat:not([hidden]) .room-chat');
  await click('.learn-rail nav button[aria-label="Espaço livre"]');
  await assertLayout(freePresets, freePanels);
  await assertNoRoomTools();
  await click('.learn-rail nav button[aria-label="Sala"]');
  await assertLayout(roomPresets, [...roomPanels, 'Lousa', 'Chat']);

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
  assert.equal(await evaluate('Boolean(document.querySelector(".profile-stats"))'), false, 'guest profile has no stats');
  await key('\uE00C'); // Escape

  const visitor = context;
  await assertNoRoomTools();
  await click('.learn-rail nav button[aria-label="Sala"]');
  await assertNoRoomTools();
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

  const board = '.workspace-board .board-canvas[aria-disabled=false]';
  const remoteCursor = '.board-remote-cursor';
  const boardPointer = (actions: object[]) => send('input.performActions', { context, actions: [{
    type: 'pointer', id: 'board-pointer', parameters: { pointerType: 'mouse' }, actions,
  }] });
  await clickText('Lousa');
  await waitFor(board, 'shared board becomes editable');
  await click('.workspace-board button[data-tool=text]');
  const [x, y] = JSON.parse(await evaluate('(()=>{const r=' + lookup(board) +
    '.getBoundingClientRect();return JSON.stringify([Math.round(r.left+r.width/2),Math.round(r.top+r.height/2)]);})()'));
  await boardPointer([{ type: 'pointerMove', x, y }, { type: 'pointerDown', button: 0 }, { type: 'pointerUp', button: 0 }]);
  await field('.board-text-form input', 'Diagrama comum');
  await clickText('Inserir texto');

  context = visitor;
  await viewport(1024, 760);
  await clickText('Lousa');
  await hasText(board + ' text', 'Diagrama comum', 'another browser receives the shared drawing');

  context = primary;
  await boardPointer([{ type: 'pointerMove', x: x - 24, y: y + 15 }]);
  assert.equal(await evaluate('Boolean(' + lookup(remoteCursor) + ')'), false, 'the sender has no duplicate cursor');
  context = visitor;
  await hasText(remoteCursor, name, 'the board shows the other participant’s cursor and name');
  await until(() => evaluate('(()=>{const r=' + lookup(board) + '.getBoundingClientRect(),c=' + lookup(remoteCursor) +
    '?.getBoundingClientRect();return c&&(c.left-r.left)/r.width<.49&&(c.top-r.top)/r.height>.51;})()'),
  'the pointer moves to the same board position on a different viewport');
  context = primary;
  await boardPointer([{ type: 'pointerMove', x: 12, y: 12 }]);
  context = visitor;
  await until(() => evaluate('!' + lookup(remoteCursor)), 'leaving the board removes the remote pointer');

  const ink = board + ' .board-shape-ink';
  const pencil = ink + ' > polyline';
  const rectangle = ink + ' > rect';
  context = primary;
  await click('.workspace-board button[data-tool=pencil]');
  await boardPointer([{ type: 'pointerMove', x: x - 44, y: y - 25 }, { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', x: x - 12, y: y - 15, duration: 100 }]);
  context = visitor;
  await until(() => evaluate(lookup(pencil) + '?.points.numberOfItems>=2'), 'the pencil stroke appears on the other board while held');
  const initialTrace = await evaluate(lookup(pencil) + '.getAttribute("points")');
  context = primary;
  await boardPointer([{ type: 'pointerMove', x: x + 32, y: y - 25, duration: 100 }]);
  context = visitor;
  await until(() => evaluate(lookup(pencil) + '?.getAttribute("points").startsWith(' + JSON.stringify(initialTrace + ' ') + ')'),
    'new points extend the same pencil stroke before release');
  context = primary;
  await boardPointer([{ type: 'pointerUp', button: 0 }]);
  await waitFor(board, 'stroke is saved');

  await click('.workspace-board button[data-tool=rectangle]');
  await boardPointer([{ type: 'pointerMove', x: x + 16, y: y + 34 }, { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', x: x + 64, y: y + 61 }]);
  context = visitor;
  await until(() => evaluate(lookup(rectangle) + '?.width.baseVal.value>10'), 'the other board sees a rectangle before release');
  context = primary;
  await evaluate(lookup(board) + '.dispatchEvent(new PointerEvent("pointercancel", {bubbles:true}));true');
  await boardPointer([{ type: 'pointerUp', button: 0 }]);
  context = visitor;
  await until(() => evaluate('!' + lookup(rectangle)), 'cancelled geometry disappears without leaving a drawing');

  context = primary;
  await boardPointer([{ type: 'pointerMove', x: x + 16, y: y + 34 }, { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', x: x + 64, y: y + 61 }, { type: 'pointerUp', button: 0 }]);
  await waitFor(board, 'rectangle is saved');
  context = visitor;
  await waitFor(rectangle);
  const startX = await evaluate(lookup(rectangle) + '.x.baseVal.value');
  context = primary;
  await click('.workspace-board button[data-tool=pointer]');
  await boardPointer([{ type: 'pointerMove', x: x + 35, y: y + 47 }, { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', x: x + 68, y: y + 47 }]);
  context = visitor;
  await until(() => evaluate(lookup(rectangle) + '?.x.baseVal.value>' + (startX + 10)), 'a shape moves while the other user is dragging it');
  context = primary;
  await boardPointer([{ type: 'pointerUp', button: 0 }]);
  await waitFor(board, 'new shape position is saved');

  context = primary;
  await click('.workspace-board button[data-tool=eraser]');
  await boardPointer([{ type: 'pointerMove', x: x - 10, y: y - 40 }, { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', x: x - 10, y: y - 7 }]);
  context = visitor;
  await until(() => evaluate('Boolean(' + lookup(pencil) + '?.parentElement.hasAttribute("mask"))'), 'erasure appears before release');
  context = primary;
  await boardPointer([{ type: 'pointerUp', button: 0 }]);
  await waitFor(board, 'eraser operation is saved');
  context = visitor;
  await until(() => evaluate('Boolean(' + lookup(pencil) + '?.parentElement.hasAttribute("mask"))'), 'one erased stroke remains after saving');
  assert.equal(await evaluate('document.querySelectorAll(' + JSON.stringify(pencil) + ').length'), 1);

  await clickText('Limpar');
  context = primary;
  await until(() => evaluate('Boolean(' + lookup(board) + ') && !' + lookup(board + ' text')), 'the other browser cleared the shared board');
  await clickText('Lousa');
  context = visitor;
  await clickText('Lousa');
  context = primary;

  await send('browsingContext.activate', { context });
  await writeCode('escreva "Execução registrada"');
  await key('\uE011');
  context = visitor;
  await hasText('.cm-content', 'Execução registrada', 'room code reaches the other session');
  await until(() => evaluate('(()=>{const anchor=document.querySelector(".cm-ySelectionCaret"),label=anchor?.querySelector(".cm-ySelectionInfo");' +
    'return label?.textContent===' + JSON.stringify(name) + '&&label.dataset.placement==="line-end"&&getComputedStyle(label).visibility==="visible"' +
    '&&anchor.getBoundingClientRect().width===0&&getComputedStyle(anchor.querySelector(".cm-ySelectionCaretDot")).display==="none";})()'),
  'the editor shows just the side badge for the remote caret').catch(async error => {
    console.error(await evaluate(`JSON.stringify(Array.from(document.querySelectorAll('.cm-ySelectionCaret'), caret=>{
      const label=caret.querySelector('.cm-ySelectionInfo'),s=getComputedStyle(label);
      return {name:label.textContent,placement:label.dataset.placement,opacity:s.opacity,visibility:s.visibility,
        width:caret.getBoundingClientRect().width,dot:getComputedStyle(caret.querySelector('.cm-ySelectionCaretDot')).display};
    }))`));
    throw error;
  });
  context = primary;
  await writeCode('escreva problema');
  await key('\uE011');
  context = visitor;
  await hasText(inline, 'problema', 'the other participant sees the same source diagnostic');
  await until(() => evaluate(`(() => {
    const badge = document.querySelector('.cm-ySelectionInfo');
    const annotation = document.querySelector('.cm-caminho-diagnostic-inline');
    if (!badge || !annotation || getComputedStyle(badge).visibility !== 'visible') return false;
    const name = badge.getBoundingClientRect(), message = annotation.getBoundingClientRect();
    return name.bottom <= message.top || message.bottom <= name.top || name.left >= message.right || message.left >= name.right;
  })()`), 'the participant name and diagnostic do not overlap');
  await click(eye);
  await hasText(guidance + ' code', 'var problema = 0', 'a second participant can open a hint for the shared source');
  context = primary;
  await writeCode('escreva "Execução registrada"');
  await clickText('Executar');
  await hasText('.ws-output', 'Execução registrada', 'shared execution still works');
  await click('summary[aria-label="Menu da sala"]');
  await clickText('Histórico da sala', lookup('.room-options'));
  await click('dialog[open] .resource-items li button');
  await hasText('dialog[open] .resource-snapshot', 'Execução registrada', 'history includes the shared result and source');
  await clickText('Mensagens', modal);
  await hasText('dialog[open] .chat-messages', 'Mensagem que chegou', 'history reads chat during the room lifetime');
  await click('button[aria-label="Fechar Histórico da sala"]');

  await writeCode('var mensagem: texto\nleia mensagem\nescreva mensagem');
  context = visitor;
  await hasText('.cm-content', 'leia mensagem', 'input program is synchronized');
  context = primary;
  await clickText('Executar');
  context = visitor;
  await hasText('.room-workspace-execution .execution-status', 'Aguardando entrada', 'shared execution requests input from the room');
  await clickText('Console', lookup('.room-workspace-execution'));
  await hasText('.room-workspace-execution .execution-status', 'Aguardando entrada', 'the console highlights the pending input');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".room-workspace-execution [role=tab]")).some(tab=>tab.textContent==="Participantes")'), false);
  await waitFor('.room-workspace-execution .execution-continue textarea', 'a participant can reply in the shared console');
  await viewport(390, 844);
  await settledLayout();
  const consoleInput = '.room-workspace-execution .execution-continue textarea';
  const inputBounds = await boundsOf(consoleInput);
  const actionBounds = await boundsOf('.room-workspace-execution .execution-continue button');
  const inputPanelBounds = await boundsOf('.room-workspace-execution .execution-continue');
  assert.ok(inputBounds.width > 0 && actionBounds.top >= inputBounds.bottom &&
    actionBounds.left >= inputPanelBounds.left - 1 && actionBounds.right <= inputPanelBounds.right + 1,
    'the narrow inputs pane places the action below the input without horizontal overflow');
  await viewport(1024, 760);
  await settledLayout();
  await field(consoleInput, 'Resposta do participante');
  await evaluate('(() => { const field = ' + lookup(consoleInput) + ';field.focus();field.setSelectionRange(field.value.length, field.value.length);return true; })()');
  await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [
    { type: 'keyDown', value: '\uE008' }, { type: 'keyDown', value: '\uE007' },
    { type: 'keyUp', value: '\uE007' }, { type: 'keyUp', value: '\uE008' },
  ] }] });
  assert.equal(await evaluate(lookup(consoleInput) + '.value'), 'Resposta do participante\n', 'Shift+Enter adds a line to a text input');
  await key('!');
  await key('\uE007');
  context = primary;
  await hasText('.room-workspace-execution .ws-output', 'Resposta do participante\n!', 'Enter sends the exact multiline text to the shared leia');

  await click('summary[aria-label="Menu da sala"]');
  await clickText('Encerrar sala', lookup('.room-options'));
  await clickText('Encerrar sala', modal);
  await hasText('.room-live-context', 'Sala encerrada', 'owner closes the live room');
  context = visitor;
  await hasText('.room-live-context', 'Sala encerrada', 'room closure reaches another participant');
  await clickText('Voltar ao editor');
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
  const otherHistory = await readHistory();
  assert.equal(otherHistory.status, 200);
  assert.equal(otherHistory.items.length, 0, 'the second account has no access to the first account history');
  assert.equal(await evaluate('fetch(' + JSON.stringify(attemptPath) + ').then(response=>response.status)'), 404,
    'the attempt ID does not grant access to a different account');
  await openProfile('second account profile');
  await hasText('.profile-progress-value strong', '0', 'the second account sees its own progress');
  await hasText(profileTitle, 'Lia Firefox', 'the second account has a separate name');
  assert.equal(await evaluate('Boolean(' + lookup(avatar) + ')'), false, 'the second account has a separate photo');
  assert.equal(await evaluate('fetch(' + JSON.stringify(photoPath) + ').then(response=>response.status)'), 404,
    'the first account’s photo remains private');
  await click('.profile-account button');
  await waitFor('.access-form');
  await fill('name', name);
  await fill('password', password);
  await click(submit);
  await waitFor('.cm-content');
  await openProfile('original profile in another browser session');
  await assertSavedProfile();
  await key('\uE00C');
  await click('.rail-home');
  await waitFor('.terminal-cursor');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".actions a")).find(a=>a.textContent==="Documentação").href'), docs);

  context = primary;
  await clickText('Voltar ao editor');
  await waitFor('.room-entry-actions');
  await assertLayout(roomPresets, roomPanels);
  await assertNoRoomTools();
  assert.equal(await evaluate('document.querySelector(".room-entry-actions").textContent.includes("Minhas salas")'), false);
  await clickText('Entrar com um código');
  await field('dialog .room-form input[placeholder="Código de acesso"]', accessCode);
  await click('dialog .room-form button.room-primary');
  await hasText('dialog[open]', 'Sala inexistente ou expirada', 'last departure invalidates the room code');
  await key('\uE00C');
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

  console.log('PASS real workspace: access and logout, private profile and progress, mode-specific layouts, drag previews and resizing limits, execution and diagnostics, challenges, chat, live board, shared input, history and room removal after the last departure. Access forms fit 1280px, 768px and 390px.');
  await send('session.end', {});
} finally {
  socket?.close();
  for (const process of processes.reverse()) process.kill();
  await Promise.all(processes.map(process => process.exited));
  await rm(temporary, { recursive: true, force: true });
}
