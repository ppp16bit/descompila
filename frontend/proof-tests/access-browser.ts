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

  const challengeSource = 'var x: numero\nvar y: numero\nleia x\nleia y\nexiba x + y';
  const catalogResponse = await fetch(target + '/api/challenges');
  assert.equal(catalogResponse.status, 200);
  const catalog = await catalogResponse.json();
  assert.equal(catalog.total, 17);
  const fixture = catalog.items.find((item: { title: string }) => item.title === 'Somando dois números');
  assert.ok(fixture, 'the startup catalog includes the sum exercise');
  await writeCode(challengeSource);
  await click('button[aria-label="Desafios"]');
  await click('button[aria-label="Abrir desafio Somando dois números"]');
  await hasText('.learn-context h1', 'Somando dois números', 'real challenge loaded');
  await assertLayout(['Padrão', 'Editor em foco', 'Desafio', 'Testes', 'Personalizado'],
    ['Enunciado', 'Editor', 'Console', 'Testes', 'Diagnósticos']);
  await assertNoRoomTools();
  await hasText('.challenge-explanation', 'Junte os dois valores', 'catalog illustration from the API');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".cm-content .cm-line"),line=>line.textContent).join("\\n")'), challengeSource);
  await clickText('Testar solução');
  await hasText('.results-preview', '2 de 2 casos aprovados', 'test uses the real output');
  const attemptsPath = '/api/challenges/' + fixture.id + '/attempts';
  const readHistory = async () => JSON.parse(await evaluate(
    'fetch(' + JSON.stringify(attemptsPath) + ').then(async response=>JSON.stringify({status:response.status,...await response.json()}))',
  ));
  const beforeSubmit = await readHistory();
  assert.equal(beforeSubmit.status, 200);
  assert.equal(beforeSubmit.items.length, 0, 'testing does not submit an attempt');
  await clickText('Enviar solução');
  await hasText('.results-preview', 'Solução enviada e avaliada.', 'submission is confirmed by the API');
  const userId = await evaluate('fetch("/api/auth/session").then(response=>response.json()).then(result=>result.user.id)');
  const attemptPage = await readHistory();
  assert.equal(attemptPage.items[0].author.userId, userId, 'server assigns the attempt to the authenticated account');
  const attemptPath = '/api/attempts/' + attemptPage.items[0].id;
  assert.equal((await fetch(target + attemptsPath)).status, 401, 'a guest cannot list saved attempts');
  assert.equal((await fetch(target + attemptPath)).status, 401, 'a guest cannot query a saved attempt');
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
  const roomSidebarToggle = editorToolbar + ' [aria-label="Alternar painel lateral"]';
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
  await navigate('/workspace?experience=integrated&visual=chat');
  await waitFor('.ws-sidebar');
  await assertNoRoomTools();
  await navigate('/workspace?experience=integrated&visual=board');
  await waitFor('.ws-sidebar');
  await assertNoRoomTools();
  await click('.ws-sidebar button[aria-label="Sala"]');
  await field('dialog .room-form input[autocomplete=nickname]', 'Lia no editor integrado');
  await field('dialog .room-form input[placeholder="Código de acesso"]', accessCode);
  await click('dialog .room-form button.room-primary');
  await waitFor('.room-connection-dot[aria-label="Conectado"]');
  await clickText('Lousa');
  await waitFor('.local-board:not([hidden])');
  await click('.ws-sidebar a[title="Editor"]');
  await assertNoRoomTools();
  await click('.ws-sidebar button[aria-label="Sala"]');
  await click('summary[aria-label="Menu da sala"]');
  await clickText('Sair da sala');
  await until(() => evaluate('!document.querySelector(".live-room-header")'), 'left the integrated room');
  await assertNoRoomTools();
  await navigate('/workspace');
  await click('.learn-rail nav button[aria-label="Sala"]');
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
  await writeCode('exiba "Execução registrada"');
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
  await clickText('Executar');
  await hasText('.ws-output', 'Execução registrada', 'shared execution still works');
  await click('summary[aria-label="Menu da sala"]');
  await clickText('Histórico da sala');
  await click('dialog[open] .resource-items li button');
  await hasText('dialog[open] .resource-snapshot', 'Execução registrada', 'history includes the shared result and source');
  await clickText('Mensagens', modal);
  await hasText('dialog[open] .chat-messages', 'Mensagem que chegou', 'history reads chat during the room lifetime');
  await click('button[aria-label="Fechar Histórico da sala"]');

  await writeCode('var mensagem: texto\nleia mensagem\nexiba mensagem');
  context = visitor;
  await hasText('.cm-content', 'leia mensagem', 'input program is synchronized');
  context = primary;
  await clickText('Executar');
  context = visitor;
  await hasText('.room-workspace-execution', 'Faltaram entradas', 'shared execution requests input from the room');
  await clickText('Console', lookup('.room-workspace-execution'));
  await hasText('.room-execution-console .console-status', 'Entrada necessária para leia', 'the console highlights the pending input');
  await viewport(390, 844);
  await settledLayout();
  const consoleInput = '.room-execution-console #console-input';
  const inputBounds = await boundsOf(consoleInput);
  const actionBounds = await boundsOf('.room-execution-console .console-entry-action');
  const transcriptBounds = await boundsOf('.room-execution-console .console-transcript');
  assert.ok(inputBounds.width > 0 && actionBounds.top >= inputBounds.bottom &&
    actionBounds.left >= transcriptBounds.left - 1 && actionBounds.right <= transcriptBounds.right + 1,
    'the narrow console places the action below the input without horizontal overflow');
  await viewport(1024, 760);
  await settledLayout();
  await field(consoleInput, 'Resposta do participante');
  await clickText('Enviar entrada e executar novamente');
  context = primary;
  await hasText('.room-workspace-execution .ws-output', 'Resposta do participante', 'the API accepted the reply and shared the new result');

  await click('summary[aria-label="Menu da sala"]');
  await clickText('Encerrar sala');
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
