// Firefox + Vite/preview :5174, with proxy to a temporary API for manual execution.
// Challenge reads use controlled fixtures; no database writes.
import { mkdtemp, rm, mkdir, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { strict as assert } from 'node:assert';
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
    const find = `Array.from((Array.from(document.querySelectorAll('dialog[open]')).at(-1) ?? document).querySelectorAll('button,a')).find(el => el.getAttribute('aria-label') === ${JSON.stringify(label)} || el.getAttribute('aria-label')?.startsWith(${JSON.stringify(label + ', nível ')}) || el.textContent.trim() === ${JSON.stringify(label)})`;
    await until(() => evaluate(`Boolean(${find})`), 'control ' + label);
    await evaluate(`(${find}).click(); true`);
  }
  async function escape() { await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [{ type: 'keyDown', value: '\uE00C' }, { type: 'keyUp', value: '\uE00C' }] }] }); }
  async function source(value: string) { await evaluate(`(() => { const el = document.querySelector('.cm-content'); el.focus(); window.getSelection().selectAllChildren(el); document.execCommand('insertText',false,${JSON.stringify(value)}); return true; })()`); }
  async function screenshot(name: string) { const shot = await send('browsingContext.captureScreenshot', { context, origin: 'document' }); await writeFile(`.taste-skill/challenges-${name}.png`, Buffer.from(shot.data, 'base64')); }
  await mkdir('.taste-skill', { recursive: true });
  await send('browsingContext.setViewport', { context, viewport: { width: 1440, height: 900 }, devicePixelRatio: 1 });
  await send('browsingContext.navigate', { context, url: 'http://127.0.0.1:5174/workspace', wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".cm-content"))'), 'workspace');
  // HTTP challenge responses are controlled; only manual execution uses the temporary API.
  const titles = ['Olá, mundo', 'Somando dois números', 'Variáveis e tipos', 'Troca de valores', 'Par ou ímpar', 'Maior de dois números', 'Pode participar?', 'Tabuada', 'Nota e conceito', 'Soma até N', 'Número primo', 'Fatorial', 'Sequência de Fibonacci', 'Média de notas', 'Contagem regressiva', 'Soma dos pares'];
  const levels = new Map(titles.map((title, index) => [title, index < 7 ? 'easy' : index < 10 || index >= 13 ? 'medium' : 'hard']));
  const records = ['Extra B', ...titles.toReversed(), 'Extra A'].map((title, i) => ({ id: String(i), title, difficulty: levels.get(title) ?? 'hard', status: 'active', testCaseCount: 1, description: '<img src=x onerror="window.unsafe=true">\nEnunciado', initialSource: 'escreva "NÃO APLICAR"', testCases: [{ inputs: ['5'], expectedOutput: '10\n' }], createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z' })).sort((a, b) => ['easy', 'medium', 'hard'].indexOf(a.difficulty) - ['easy', 'medium', 'hard'].indexOf(b.difficulty));
  await evaluate(`window.realFetch=window.fetch; window.records=${JSON.stringify(records)}; window.challengeFetch=(url,init)=>{const u=new URL(url,location.href);if(u.pathname==='/api/challenges') {const offset=Number(u.searchParams.get('offset')),limit=Number(u.searchParams.get('limit'));return Promise.resolve(new Response(JSON.stringify({items:window.records.slice(offset,offset+limit),limit,offset,total:window.records.length})));}if(u.pathname.startsWith('/api/challenges/'))return Promise.resolve(new Response(JSON.stringify(window.records.find(c=>c.id===u.pathname.split('/').at(-1)))));return window.realFetch(url,init);}; window.fetch=window.challengeFetch; true`);
  assert.equal((await evaluate('document.querySelector(".cm-content").innerText')).trim(), '# <3');
  for (const width of [1440,768,390]) {
    await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});
    await until(()=>evaluate(`Math.abs(document.querySelector('.ws-sidebar').getBoundingClientRect().width-${width<=600?56:64})<1`),'collapsed width');
    assert.equal(await evaluate(`(()=>{const b=document.querySelector('.ws-nav-toggle'),r=b.getBoundingClientRect(),c=document.querySelector('button[aria-label=Desafios]').getBoundingClientRect();return r.top>=0&&r.bottom<=c.top&&r.top<70&&b.title==='Expandir navegação';})()`),true);
    await evaluate('document.querySelector(".ws-nav-toggle").focus(); true');
    await send('input.performActions',{context,actions:[{type:'key',id:'key',actions:[{type:'keyDown',value:'\uE007'},{type:'keyUp',value:'\uE007'}]}]});
    await until(()=>evaluate('document.querySelector(".ws-nav-toggle").getAttribute("aria-expanded")==="true"'),'keyboard expand');
    assert.equal(await evaluate('document.activeElement.classList.contains("ws-nav-toggle")'),true);
    await click('Recolher navegação');
    await until(()=>evaluate('document.querySelector(".ws-nav-toggle").getAttribute("aria-expanded")==="false"'),'collapse');
    assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'),true);
  }
  await send('browsingContext.setViewport',{context,viewport:{width:1440,height:900},devicePixelRatio:1});
  await click('Desafios');
  await until(()=>evaluate('document.querySelectorAll(".challenge-rows li").length===18'),'ordered list');
  const labels=JSON.parse(await evaluate('JSON.stringify(Array.from(document.querySelectorAll(".challenge-row-title"),el=>el.textContent))'));
  assert.deepEqual(labels,records.map(item=>item.title));
  assert.deepEqual(JSON.parse(await evaluate('JSON.stringify(Array.from(document.querySelectorAll(".challenge-list-group-heading h3"),el=>el.textContent))')),['Fácil','Médio','Difícil']);
  await screenshot('ordered-list');
  await click('Abrir desafio Olá, mundo'); await until(()=>evaluate('!document.querySelector("dialog[open]")'),'selected');
  assert.equal((await evaluate('document.querySelector(".cm-content").innerText')).trim(),'# <3');
  assert.equal(await evaluate('document.querySelector(".challenge-description img")===null&&!window.unsafe'),true);
  const code='var valor: numero\nleia valor\nescreva "Dobro: ${valor * 2}"';
  await source(code);
  await click('Todos os desafios'); await click('Abrir desafio Somando dois números'); await until(()=>evaluate('!document.querySelector("dialog[open]")'),'second selected');
  assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),code);
  await screenshot('preserved-editor');
  if (await evaluate('document.querySelector("#execution-panel").hidden')) await click('Abrir painel de execução');
  await click('Casos de teste'); await click('Testar exemplo');
  await until(()=>evaluate('document.querySelector(".ws-output")?.textContent==="Dobro: 10\\n"'),'HTTP execution of one published case');
  const old=records.find(c=>c.title==='Olá, mundo')!;
  await evaluate(`window.fetch=(url,init)=>String(url).endsWith('/api/challenges/${old.id}')?new Promise(resolve=>{window.releaseOld=()=>resolve(new Response(JSON.stringify(window.records.find(c=>c.id===${JSON.stringify(old.id)}))))}):window.challengeFetch(url,init);true`);
  await click('Todos os desafios');await click('Abrir desafio Olá, mundo');await until(()=>evaluate('Boolean(window.releaseOld)'),'pending selection');
  await click('Abrir desafio Variáveis e tipos');await until(()=>evaluate('!document.querySelector("dialog[open]")'),'latest selection');
  await evaluate('window.releaseOld();window.fetch=window.challengeFetch;new Promise(requestAnimationFrame)');
  assert.equal(await evaluate('document.querySelector(".challenge-statement h3").textContent'),'Variáveis e tipos');
  assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),code);
  await screenshot('latest-selection');
  await click('Todos os desafios');await escape();await until(()=>evaluate('!document.querySelector("dialog[open]")'),'escape');
  console.log('PASS: top toggle/tooltip/keyboard at 1440/768/390, exact 16 titles and numbering, unknown stable order, empty and edited editor preserved across selections, initialSource ignored, manual HTTP execution, stale selection discarded.');
  await send('session.end', {});
} finally { ws?.close(); browser.kill(); await browser.exited; await rm(profile, { recursive: true, force: true }); }
