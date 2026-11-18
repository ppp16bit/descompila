// Requires Firefox and Vite/preview at :5174 (or CAMINHO_VISUAL_BASE). Visual states do not use the API.
import { mkdtemp, rm, mkdir, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { strict as assert } from 'node:assert';
const base = Bun.env.CAMINHO_VISUAL_BASE ?? 'http://127.0.0.1:5174';
const integrated = base + '/workspace?experience=integrated';
const profile = await mkdtemp(join(tmpdir(), 'caminho-challenges-'));
const browser = Bun.spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0'], { stdout: 'pipe', stderr: 'pipe' });
let endpoint = '', logs = '';
async function read(stream: ReadableStream<Uint8Array>) { for await (const bytes of stream) { logs += new TextDecoder().decode(bytes); endpoint ||= logs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0] ?? ''; } }
void read(browser.stdout); void read(browser.stderr);
async function until(check: () => unknown | Promise<unknown>, label: string) { const end = Date.now() + 15000; while (!await check()) { if (Date.now() > end) throw Error('Timeout ' + label + '\n' + logs); await Bun.sleep(20); } }
let ws: WebSocket | undefined;
try {
  await until(() => endpoint, 'Firefox'); ws = new WebSocket(endpoint + '/session'); await until(() => ws!.readyState === 1, 'BiDi');
  let sequence = 0; const pending = new Map<number, any>();
  ws.onmessage = e => { const m = JSON.parse(String(e.data)), task = pending.get(m.id); if (task) { pending.delete(m.id); m.type === 'error' ? task.reject(Error(JSON.stringify(m))) : task.resolve(m.result); } };
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => { const id = ++sequence; const timer = setTimeout(() => { pending.delete(id); reject(Error(method + ' timeout')); }, 15000); pending.set(id, { resolve: (v: any) => { clearTimeout(timer); resolve(v); }, reject: (e: Error) => { clearTimeout(timer); reject(e); } }); ws!.send(JSON.stringify({ id, method, params })); });
  await send('session.new', { capabilities: {} }); const { context } = await send('browsingContext.create', { type: 'tab' });
  async function evaluate(expression: string) { const r = await send('script.evaluate', { expression, target: { context }, awaitPromise: true }); if (r.type === 'exception') throw Error(expression + '\n' + JSON.stringify(r)); return r.result.value; }
  async function click(label: string) {
    const find = `Array.from((Array.from(document.querySelectorAll('dialog[open]')).at(-1) ?? document).querySelectorAll('button,a')).find(el => el.getAttribute('aria-label') === ${JSON.stringify(label)} || el.textContent.trim() === ${JSON.stringify(label)})`;
    await until(() => evaluate(`Boolean(${find})`), 'control ' + label);
    await evaluate(`(${find}).click(); true`);
  }
  async function escape() { await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [{ type: 'keyDown', value: '\uE00C' }, { type: 'keyUp', value: '\uE00C' }] }] }); }
  async function source(value: string) { await evaluate(`(() => { const el = document.querySelector('.cm-content'); el.focus(); window.getSelection().selectAllChildren(el); document.execCommand('insertText',false,${JSON.stringify(value)}); return true; })()`); }
  async function screenshot(name: string) { await until(()=>evaluate('document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'),'animations settled'); const shot = await send('browsingContext.captureScreenshot', { context, origin: 'document' }); await writeFile(`.taste-skill/challenges-${name}.png`, Buffer.from(shot.data, 'base64')); }
  await mkdir('.taste-skill', { recursive: true });
  await send('browsingContext.setViewport', { context, viewport: { width: 1440, height: 900 }, devicePixelRatio: 1 });
  await send('browsingContext.navigate', { context, url: integrated, wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".cm-content"))'), 'workspace');
  for(const state of ['', 'join','create','invalid','create-error','chat','board','upload','media','offline','readonly','closed']) {
    await send('browsingContext.navigate',{context,url:integrated+(state?'&visual='+state:''),wait:'complete'});
    await until(()=>evaluate('Boolean(document.querySelector(".cm-content"))'),'editor '+state);
    await evaluate('new Promise(requestAnimationFrame).then(()=>new Promise(requestAnimationFrame))');
    assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'),true);
    if(!state) { assert.equal(await evaluate('document.querySelector(".ws-sidebar").classList.contains("is-collapsed")'),true); assert.equal(await evaluate('document.querySelector("#execution-panel").hidden'),true); }
    assert.equal(await evaluate("performance.getEntriesByType('resource').filter(r=>new URL(r.name).pathname.startsWith('/api/')).length"),0);
    await screenshot('visual-'+(state||'editor'));
    if(state==='chat') {
      assert.equal(await evaluate('document.querySelector(".room-chat").textContent.includes("Nenhuma mensagem")'),true);
      await evaluate(`var draft=document.querySelector('textarea[aria-label="Mensagem"]');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(draft,'Rascunho do chat');draft.dispatchEvent(new Event('input',{bubbles:true}));true`);
      await click('Fechar chat');await click('Abrir chat');
      assert.equal(await evaluate('document.querySelector("textarea[aria-label=Mensagem]").value'),'Rascunho do chat');
      await until(()=>evaluate('document.activeElement===document.querySelector("textarea[aria-label=Mensagem]")'),'chat focus');
      await send('input.performActions',{context,actions:[{type:'key',id:'chat-key',actions:[{type:'keyDown',value:'\uE007'},{type:'keyUp',value:'\uE007'}]}]});
      await until(()=>evaluate('document.querySelector(".chat-messages").textContent.includes("Rascunho do chat")'),'local message sent');await screenshot('chat-message');
      assert.equal(await evaluate('document.querySelector("textarea[aria-label=Mensagem]").value'),'');
      assert.equal(await evaluate(`Array.from(document.querySelectorAll('button')).filter(b=>b.getAttribute('aria-label')==='Abrir diagnósticos').length`),1);
    }
    if(state==='board') { await click('Voltar ao editor'); assert.equal(await evaluate('document.querySelector(".cm-content").innerText === "# <3"'),true); }
  }
  for (const [width,height] of [[1280,900],[768,900],[390,844],[320,568],[768,390]]) {
    await send('browsingContext.setViewport',{context,viewport:{width,height},devicePixelRatio:1});
    await send('browsingContext.navigate',{context,url:integrated+'&visual=board',wait:'complete'});
    await until(()=>evaluate('Boolean(document.querySelector(".local-board"))'),'responsive board');
    assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'),true);
    assert.equal(await evaluate('document.querySelector(".workspace-app").getBoundingClientRect().bottom<=innerHeight+.5'),true,'integrated shell fits short viewport');
    assert.equal(await evaluate('document.querySelector(".ws-mobile-switch").getBoundingClientRect().bottom<=innerHeight+.5'),true,'return control stays inside viewport');
    await screenshot('visual-board-'+width+'x'+height);
    await send('browsingContext.navigate',{context,url:integrated+'&visual=chat',wait:'complete'});
    await until(()=>evaluate('Boolean(document.querySelector(".room-chat"))'),'responsive chat');
    assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'),true);
    assert.equal(await evaluate('document.querySelector(".workspace-app").getBoundingClientRect().bottom<=innerHeight+.5'),true,'chat does not grow the shell past the viewport');
    await screenshot('visual-chat-'+width+'x'+height);
  }
  console.log('PASS all visual previews, editor closed initial panel, board toggle preserves code, 1280/768/390/320 and landscape, shell and return controls fit viewport');
  await send('session.end', {});
} finally { ws?.close(); browser.kill(); await browser.exited; await rm(profile, {recursive:true,force:true}); }
