// Firefox/BiDi + Vite at :5190. Uses only local preview forms, without an API.
import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const base = process.env.CAMINHO_BROWSER_BASE ?? 'http://127.0.0.1:5190';
const profile = await mkdtemp(join(tmpdir(), 'caminho-access-'));
const browser = Bun.spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0'], { stdout: 'pipe', stderr: 'pipe' });
let endpoint = '', logs = '';
async function read(stream: ReadableStream<Uint8Array>) {
  for await (const bytes of stream) {
    logs += new TextDecoder().decode(bytes);
    endpoint ||= logs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0] ?? '';
  }
}
void read(browser.stdout); void read(browser.stderr);
async function until(check: () => unknown | Promise<unknown>, label: string) {
  const deadline = Date.now() + 15000;
  while (!await check()) {
    if (Date.now() > deadline) throw Error(`Timeout: ${label}\n${logs}`);
    await Bun.sleep(20);
  }
}

let socket: WebSocket | undefined;
try {
  await until(() => endpoint, 'Firefox');
  socket = new WebSocket(endpoint + '/session');
  await until(() => socket!.readyState === WebSocket.OPEN, 'BiDi');
  let sequence = 0;
  const pending = new Map<number, { resolve(value: any): void; reject(reason: Error): void }>();
  socket.onmessage = event => {
    const message = JSON.parse(String(event.data)), task = pending.get(message.id);
    if (!task) return;
    pending.delete(message.id);
    message.type === 'error' ? task.reject(Error(JSON.stringify(message))) : task.resolve(message.result);
  };
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => {
    const id = ++sequence;
    const timer = setTimeout(() => { pending.delete(id); reject(Error(`${method} timeout`)); }, 15000);
    pending.set(id, { resolve(value) { clearTimeout(timer); resolve(value); }, reject(reason) { clearTimeout(timer); reject(reason); } });
    socket!.send(JSON.stringify({ id, method, params }));
  });
  await send('session.new', { capabilities: {} });
  await send('script.addPreloadScript', { functionDeclaration: `()=>{
    window.accessAudit={fetches:0,sockets:0,storageWrites:0};
    window.fetch=()=>{window.accessAudit.fetches++;return Promise.reject(Error('The access preview must not query an API'))};
    const OriginalSocket=window.WebSocket;
    window.WebSocket=class extends OriginalSocket{constructor(...args){if(args[1]!=='vite-hmr'){window.accessAudit.sockets++;throw Error('The access preview must not open an application socket')}super(...args)}};
    const save=Storage.prototype.setItem;
    Storage.prototype.setItem=function(...args){window.accessAudit.storageWrites++;return save.apply(this,args)};
  }` });
  const { context } = await send('browsingContext.create', { type: 'tab' });
  async function evaluate(expression: string) {
    const result = await send('script.evaluate', { expression, target: { context }, awaitPromise: true });
    if (result.type === 'exception') throw Error(`${expression}\n${JSON.stringify(result)}`);
    return result.result.value;
  }
  async function json(expression: string) { return JSON.parse(await evaluate(`JSON.stringify(${expression})`)); }
  async function click(selector: string) {
    await until(() => evaluate(`Boolean(document.querySelector(${JSON.stringify(selector)}))`), `control ${selector}`);
    await evaluate(`document.querySelector(${JSON.stringify(selector)}).click();true`);
  }
  async function fill(name: string, value: string) {
    await evaluate(`(()=>{const input=document.querySelector('form').elements.namedItem(${JSON.stringify(name)});Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,${JSON.stringify(value)});input.dispatchEvent(new Event('input',{bubbles:true}));return true})()`);
  }
  const fieldValue = (name: string) => evaluate(`document.querySelector('form').elements.namedItem(${JSON.stringify(name)}).value`);
  async function key(value: string) {
    await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [{ type: 'keyDown', value }, { type: 'keyUp', value }] }] });
  }
  async function settle() {
    await until(() => evaluate('document.getAnimations().every(animation=>animation.effect?.getTiming().iterations===Infinity||animation.playState!=="running")'), 'animations settled');
  }
  async function cleanPreview(label: string) {
    assert.deepEqual(await json('window.accessAudit'), { fetches: 0, sockets: 0, storageWrites: 0 }, `${label}: credentials never reach an API, WebSocket or browser storage`);
    assert.equal(await evaluate('location.search'), '', `${label}: no credentials in query parameters`);
    assert.equal(await evaluate('location.hash'), '', `${label}: no credentials in URL fragment`);
  }
  async function screenshot(name: string) {
    await settle();
    const shot = await send('browsingContext.captureScreenshot', { context, origin: 'document' });
    await writeFile(`.taste-skill/access-${name}.png`, Buffer.from(shot.data, 'base64'));
  }

  await mkdir('.taste-skill', { recursive: true });
  await send('browsingContext.setViewport', { context, viewport: { width: 1440, height: 900 }, devicePixelRatio: 1 });
  await send('browsingContext.navigate', { context, url: base + '/', wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".terminal-cursor"))'), 'landing');
  const documentation = await evaluate('Array.from(document.querySelectorAll(".actions a")).find(link=>link.textContent==="Documentação").href');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".actions a")).find(link=>link.textContent==="Abrir plataforma").getAttribute("href")'), '/acesso');
  await cleanPreview('landing');
  await click('.actions a[href="/acesso"]');
  await until(() => evaluate('location.pathname==="/acesso"&&Boolean(document.querySelector(".access-form"))'), 'landing opens access screen');
  assert.equal(await evaluate('document.querySelectorAll("input[type=radio]").length'), 0, 'roles are not requested on login');
  assert.equal(await fieldValue('password'), '');
  await screenshot('login-1440');

  await click('form button[type=submit]');
  await until(() => evaluate('document.querySelectorAll("[aria-invalid=true]").length===2'), 'empty form validation');
  assert.equal(await evaluate('document.activeElement.name'), 'name', 'invalid submission focuses the first field');
  const name = '  Ana á 😀  ';
  await fill('name', name); await fill('password', 'senha-apenas-de-teste');
  assert.equal(await evaluate('document.querySelectorAll("[aria-invalid=true]").length'), 0, 'editing clears field errors');
  await click('button[aria-label="Mostrar senha"]');
  assert.equal(await evaluate('document.querySelector("input[name=password]").type'), 'text');
  await click('button[aria-label="Ocultar senha"]');
  assert.equal(await evaluate('document.querySelector("input[name=password]").type'), 'password');
  await evaluate('document.querySelectorAll("[role=tab]")[0].focus();true');
  await key('\uE014');
  await until(() => evaluate('document.querySelectorAll("input[type=radio]").length===2'), 'ArrowRight opens registration');
  assert.equal(await evaluate('document.activeElement.getAttribute("role")'), 'tab');
  assert.equal(await evaluate('document.activeElement.getAttribute("aria-selected")'), 'true');
  assert.equal(await fieldValue('name'), name, 'switching forms preserves the name');
  assert.equal(await fieldValue('password'), '', 'switching forms clears the password');
  assert.equal(await evaluate('document.querySelector("input[name=password]").type'), 'password');
  await click('input[type=radio][value=professor]');
  assert.equal(await evaluate('document.querySelector("input[type=radio][value=professor]").checked'), true);
  assert.equal(await evaluate('document.querySelector("input[type=radio][value=aluno]").checked'), false);
  await fill('password', 'outra-senha-de-teste');
  await click('form button[type=submit]');
  await until(() => evaluate('Boolean(document.querySelector(".access-feedback[role=status]"))'), 'honest registration preview feedback');
  assert.equal(await evaluate('location.pathname'), '/acesso', 'registration does not pretend to authenticate or create an account');
  assert.equal(await fieldValue('password'), '', 'successful preview validation clears the password');
  assert.equal(await evaluate('document.querySelector("input[name=password]").type'), 'password');
  assert.ok((await evaluate('document.querySelector(".access-feedback[role=status]").textContent')).includes('ainda não está disponível'));
  await cleanPreview('registration');
  await screenshot('registration-feedback');

  await evaluate('document.querySelectorAll("[role=tab]")[1].focus();true');
  await key('\uE012');
  await until(() => evaluate('document.querySelectorAll("input[type=radio]").length===0'), 'ArrowLeft returns to login');
  assert.equal(await evaluate('document.querySelectorAll(".access-feedback[role=status]").length'), 0, 'changing form clears old status');
  await fill('password', 'senha-para-validar-login'); await click('form button[type=submit]');
  await until(() => evaluate('Boolean(document.querySelector(".access-feedback[role=status]"))'), 'login preview feedback');
  assert.equal(await fieldValue('password'), '');
  assert.equal(await evaluate('location.pathname'), '/acesso');
  await cleanPreview('login');

  await fill('name', '😀'.repeat(101)); await fill('password', 'somente-para-o-teste');
  await click('form button[type=submit]');
  await until(() => evaluate('document.querySelector("input[name=name]").getAttribute("aria-invalid")==="true"'), 'Unicode name limit');
  assert.equal(await evaluate('document.activeElement.name'), 'name');
  await fill('name', '😀'.repeat(100)); await click('form button[type=submit]');
  await until(() => evaluate('Boolean(document.querySelector(".access-feedback[role=status]"))'), 'exact Unicode name limit accepted');
  assert.equal(await fieldValue('password'), '');
  await cleanPreview('Unicode name validation');
  await click('.access-back');
  await until(() => evaluate('location.pathname==="/"&&Boolean(document.querySelector(".terminal-cursor"))'), 'access header returns to landing');
  await click('.actions a[href="/acesso"]');
  await until(() => evaluate('Boolean(document.querySelector(".access-form"))'), 'access can be reopened');

  for (const viewport of [{width:1440,height:900},{width:1280,height:900},{width:1024,height:900},{width:768,height:900},{width:390,height:844},{width:320,height:640},{width:768,height:390},{width:390,height:420}]) {
    const {width,height}=viewport;
    await send('browsingContext.setViewport', { context, viewport, devicePixelRatio: 1 });
    for (const [index, mode] of [[0, 'login'], [1, 'registration']] as const) {
      await click(`[role=tab]:nth-child(${index + 1})`);
      await settle();
      assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'), true, `no horizontal page overflow: ${mode} at ${width}px`);
      assert.equal(await evaluate(`Array.from(document.querySelectorAll('form input:not([type=radio]),form button[type=submit]')).every(input=>{const rect=input.getBoundingClientRect();return rect.left>=0&&rect.right<=innerWidth})`), true, `fields remain within ${width}px viewport`);
      assert.equal(await evaluate('document.querySelector("form button[type=submit]").getBoundingClientRect().height>=40'), true, 'submit target remains usable');
      assert.equal(await evaluate(`Array.from(document.querySelectorAll('.access-role-option')).every(label=>{const rect=label.getBoundingClientRect();return rect.left>=0&&rect.right<=innerWidth})`),true,'role choices fit the viewport');
      await evaluate('document.querySelector("form button[type=submit]").scrollIntoView({block:"center"});true');
      assert.equal(await evaluate('(()=>{const r=document.querySelector("form button[type=submit]").getBoundingClientRect();return r.top>=0&&r.bottom<=innerHeight})()'),true,`${mode}: submit remains reachable in ${width}×${height}`);
      await screenshot(`${mode}-${width}x${height}`);
    }
  }
  await fill('name', 'não persistir'); await fill('password', 'senha-descartada-no-reload');
  await cleanPreview('before reload');
  await send('browsingContext.navigate', { context, url: base + '/acesso', wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".access-form"))'), 'reloaded access');
  assert.equal(await fieldValue('name'), ''); assert.equal(await fieldValue('password'), '', 'reload does not restore credentials');
  await cleanPreview('after reload');
  await click('a[href="/workspace"]');
  await until(() => evaluate('location.pathname==="/workspace"&&Boolean(document.querySelector(".cm-content"))'), 'continue without account reaches current workspace');
  assert.equal(await evaluate('document.querySelector(".learn-rail nav [aria-current=page]").getAttribute("aria-label")'), 'Espaço livre', 'the access screen leads to the free editor, not challenges');
  assert.equal(await evaluate('document.querySelector(".learn-context").classList.contains("is-open")'), false, 'the guest entry does not open a challenge statement');
  assert.equal(await evaluate('window.accessAudit.fetches'), 0, 'the workspace does not execute a program or query challenges automatically');
  await click('.rail-home');
  await until(() => evaluate('location.pathname==="/"&&Boolean(document.querySelector(".terminal-cursor"))'), 'Home returns to the landing page');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".actions a")).find(link=>link.textContent==="Documentação").href'), documentation, 'documentation destination is preserved');
  assert.equal(await evaluate('document.querySelector(".terminal-cursor").getAttribute("aria-hidden")'), 'true');
  await cleanPreview('return to landing');
  console.log('PASS access preview: landing → login/registration → guest workspace → landing; fields, roles, keyboard tabs, password visibility/clearing, validation/focus, honest feedback, responsive 1440/1280/1024/768/390/320 and short viewports 768×390/390×420; submit reachable by scrolling; no API, application WebSocket or credential storage.');
  await send('session.end', {});
} finally {
  socket?.close(); browser.kill(); await browser.exited;
  await rm(profile, { recursive: true, force: true });
}
