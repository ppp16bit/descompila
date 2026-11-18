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

  await click('.learn-rail nav button[aria-label="Sala ao vivo"]');
  await click('.room-entry-actions .primary-button');
  await waitFor('dialog .room-form input[readonly]');
  assert.equal(await evaluate('document.querySelector("dialog .room-form input").value'), name);
  assert.equal(await evaluate('document.querySelector("dialog .room-form select:disabled").value'), 'professor');
  await click('dialog .room-form button.room-primary');
  await waitFor('.room-connection-dot[aria-label="Conectado"]');
  await waitFor('.room-code');

  const { userContext } = await send('browser.createUserContext', {});
  context = (await send('browsingContext.create', { type: 'tab', userContext })).context;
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
  await click('.rail-home');
  await waitFor('.terminal-cursor');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".actions a")).find(a=>a.textContent==="Documentação").href'), docs);

  context = primary;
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

  console.log('PASS real access: signup, duplicate name, login errors, HttpOnly cookie, reload, isolated guest, authenticated room and WebSocket, logout, expiration and offline guest. Access forms fit 1280px, 768px and 390px.');
  await send('session.end', {});
} finally {
  socket?.close();
  for (const process of processes.reverse()) process.kill();
  await Promise.all(processes.map(process => process.exited));
  await rm(temporary, { recursive: true, force: true });
}
