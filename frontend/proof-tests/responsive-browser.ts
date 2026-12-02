// Responsive Firefox regression against /workspace with a managed temporary API.
// Requires Bun, Go and Firefox; never opens backend/data/caminho.db. Pass --assert to fail on findings.
// Optional: --widths=320,390,768, --rooms-only or --snapshots-only for focused runs.
import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'node:net';

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const temporary = await mkdtemp(join(tmpdir(), 'caminho-responsive-'));
const processes: ReturnType<typeof Bun.spawn>[] = [];
let socket: WebSocket | undefined;
let context = '';
let evaluate: (expression: string) => Promise<any> = async () => '';
let apiLogs = '', viteLogs = '', browserLogs = '';
let api = '';
async function until(check: () => unknown | Promise<unknown>, label: string, ms = 20000) {
  const deadline = Date.now() + ms;
  while (!await check()) {
    if (Date.now() > deadline) throw Error(`Timeout: ${label}\n${await evaluate('document.body?.innerText').catch(() => '')}\n${apiLogs}\n${viteLogs}\n${browserLogs}`);
    await Bun.sleep(20);
  }
}
async function availablePort() {
  const server = createServer();
  await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve));
  const port = (server.address() as {port: number}).port;
  await new Promise<void>((resolve, reject) => server.close(error => error ? reject(error) : resolve()));
  return port;
}
async function collect(stream: ReadableStream<Uint8Array>, append: (chunk: string) => void) {
  for await (const chunk of stream) append(new TextDecoder().decode(chunk));
}
try {
  const binary = join(temporary, 'api');
  const build = Bun.spawn(['go', 'build', '-o', binary, './cmd/api'], {cwd: resolve(frontend, '../backend'), stdout: 'inherit', stderr: 'inherit'});
  assert.equal(await build.exited, 0, 'temporary API builds');
  const server = Bun.spawn([binary, '-addr', '127.0.0.1:0', '-db', join(temporary, 'api.db')], {stdout: 'pipe', stderr: 'pipe'});
  processes.push(server);
  const appendAPI = (chunk: string) => {apiLogs += chunk; api ||= apiLogs.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0] ?? '';};
  void collect(server.stdout as ReadableStream<Uint8Array>, appendAPI); void collect(server.stderr as ReadableStream<Uint8Array>, appendAPI);
  await until(() => api, 'API startup');
  const port = await availablePort(), base = `http://127.0.0.1:${port}`;
  const config = join(temporary, 'vite.config.mjs');
  await writeFile(config, `export default ${JSON.stringify({root: frontend, server: {host: '127.0.0.1', port, strictPort: true, hmr: false, proxy: {'/api': {target: api, changeOrigin: false, ws: true}}}})};\n`);
  const vite = Bun.spawn(['bun', 'run', 'dev', '--config', config], {cwd: frontend, stdout: 'pipe', stderr: 'pipe'});
  processes.push(vite);
  void collect(vite.stdout as ReadableStream<Uint8Array>, chunk => {viteLogs += chunk;}); void collect(vite.stderr as ReadableStream<Uint8Array>, chunk => {viteLogs += chunk;});
  await until(async () => {try {return (await fetch(base)).ok;} catch {return false;}}, 'Vite startup');
  const profile = join(temporary, 'firefox'); await mkdir(profile);
  const firefox = Bun.spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0'], {stdout: 'pipe', stderr: 'pipe'});
  processes.push(firefox);
  let endpoint = '';
  const appendBrowser = (chunk: string) => {browserLogs += chunk; endpoint ||= browserLogs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0] ?? '';};
  void collect(firefox.stdout as ReadableStream<Uint8Array>, appendBrowser); void collect(firefox.stderr as ReadableStream<Uint8Array>, appendBrowser);
  await until(() => endpoint, 'Firefox startup');
  socket = new WebSocket(endpoint + '/session'); await until(() => socket!.readyState === 1, 'BiDi socket');
  let sequence = 0;
  const pending = new Map<number, {resolve: (value: any) => void; reject: (error: Error) => void}>();
  socket.onmessage = event => {const message = JSON.parse(String(event.data)), task = pending.get(message.id); if (task) {pending.delete(message.id); message.type === 'error' ? task.reject(Error(JSON.stringify(message))) : task.resolve(message.result);}};
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => {
    const id = ++sequence, timer = setTimeout(() => {pending.delete(id); reject(Error(`${method} timeout`));}, 20000);
    pending.set(id, {resolve: value => {clearTimeout(timer); resolve(value);}, reject: error => {clearTimeout(timer); reject(error);}});
    socket!.send(JSON.stringify({id, method, params}));
  });
  await send('session.new', {capabilities: {}});
  evaluate = async expression => {const result = await send('script.evaluate', {expression, target: {context}, awaitPromise: true}); if (result.type === 'exception') throw Error(expression + '\n' + JSON.stringify(result)); return result.result.value;};
  async function click(label: string) {
    const controls = `Array.from((Array.from(document.querySelectorAll('dialog[open]')).at(-1)??document).querySelectorAll('button,a,summary'))`;
    const element = `(${controls}.find(el=>el.getAttribute('aria-label')===${JSON.stringify(label)})??${controls}.find(el=>el.textContent.trim()===${JSON.stringify(label)}))`;
    await until(() => evaluate(`Boolean(${element})`), 'control ' + label);
    await evaluate(`(${element}).focus();(${element}).click();true`);
  }
  async function field(label: string, value: string) {
    await evaluate(`(()=>{const label=Array.from(document.querySelectorAll('label')).find(el=>el.textContent.includes(${JSON.stringify(label)}));const el=label?.querySelector('input,select,textarea')??document.getElementById(label?.htmlFor);if(!el)throw Error('field not found');const proto=el.tagName==='SELECT'?HTMLSelectElement.prototype:el.tagName==='TEXTAREA'?HTMLTextAreaElement.prototype:HTMLInputElement.prototype;Object.getOwnPropertyDescriptor(proto,'value').set.call(el,${JSON.stringify(value)});el.dispatchEvent(new Event(el.tagName==='SELECT'?'change':'input',{bubbles:true}));return true;})()`);
  }
  async function source(value: string) {
    await evaluate(`(()=>{const el=document.querySelector('.cm-content');el.focus();window.getSelection().selectAllChildren(el);document.execCommand('insertText',false,${JSON.stringify(value)});return true;})()`);
  }
  const editorText = () => evaluate(`Array.from(document.querySelectorAll('.cm-content>.cm-line'),line=>{const copy=line.cloneNode(true);copy.querySelectorAll('.cm-placeholder,.cm-ySelectionCaret').forEach(el=>el.remove());return copy.textContent}).join('\\n')`);
  async function screenshot(name: string) {
    await until(() => evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'), 'animations settled');
    const shot = await send('browsingContext.captureScreenshot', {context, origin: 'document'});
    await writeFile(join(frontend, '.taste-skill', `responsive-${name}.png`), Buffer.from(shot.data, 'base64'));
  }
  await mkdir(join(frontend,'.taste-skill'),{recursive:true});
  const created=await fetch(api+'/api/challenges',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({title:'Somando dois números',description:'Leia dois números e escreva a soma.\nUse as entradas e compare a saída esperada.',initialSource:'',testCases:[{inputs:['2','3'],expectedOutput:'5\n'}]})});
  assert.equal(created.status,201,await created.text());
  context=(await send('browsingContext.create',{type:'tab'})).context;
  async function settled(){await until(()=>evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'),'transitions');}
  async function open(width:number,path='/workspace',height=900){await send('browsingContext.setViewport',{context,viewport:{width,height},devicePixelRatio:1});await send('browsingContext.navigate',{context,url:base+path,wait:'complete'});await until(()=>evaluate('Boolean(document.querySelector(".cm-content"))'),'editor');await settled();}
  async function escape(){await send('input.performActions',{context,actions:[{type:'key',id:'escape',actions:[{type:'keyDown',value:'\uE00C'},{type:'keyUp',value:'\uE00C'}]}]});await settled();}
  const reports:any[]=[];
  async function inspect(label:string,width:number){await settled();const measured=JSON.parse(await evaluate(`JSON.stringify((()=>{
    const visible=el=>el.getClientRects().length&&getComputedStyle(el).visibility!=='hidden'&&getComputedStyle(el).display!=='none'&&!el.closest('[hidden],[aria-hidden=true],[inert]')&&(!el.closest('details:not([open])')||Boolean(el.closest('summary')));
    const controls=Array.from(document.querySelectorAll('button,a,input,select,textarea,summary')).filter(visible),issues=[];
    for(const el of controls){const r=el.getBoundingClientRect();if(r.width<2||r.height<2)continue;let parent=el.parentElement,clipped=r.left<0||r.right>innerWidth?'viewport':null;
      while(parent&&parent!==document.body){const css=getComputedStyle(parent),p=parent.getBoundingClientRect();if(css.display!=='contents'&&['hidden','clip'].includes(css.overflowX)&&((r.left<p.left-2)||(r.right>p.right+2)))clipped=parent.className;if(css.position==='fixed')break;parent=parent.parentElement;}
      if(clipped&&!el.closest('.learn-stage-footer,.bottom-tabs,.cm-content,.cm-tooltip,.learn-rail'))issues.push({label:el.getAttribute('aria-label')||el.textContent.trim().slice(0,45),clipped,rect:{left:r.left,right:r.right,width:r.width}});}
    for(const popup of document.querySelectorAll('details[open]>.room-popover')){const bounds=popup.getBoundingClientRect(),rail=document.querySelector('.learn-rail').getBoundingClientRect();if(bounds.left<rail.right)issues.push({label:'Participantes',reason:'popup lies underneath navigation',left:bounds.left,railRight:rail.right});for(const control of popup.querySelectorAll('button')){const r=control.getBoundingClientRect(),hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);if(r.top>=0&&r.bottom<=innerHeight&&hit!==control&&!control.contains(hit))issues.push({label:control.getAttribute('aria-label')||control.textContent.trim(),reason:'popup action is covered or clipped'});}}const copy=document.querySelector('.room-copy-button');if(copy&&visible(copy)&&copy.getBoundingClientRect().height>44)issues.push({label:'Copiar código',reason:'compact action wraps into a vertical column',height:copy.getBoundingClientRect().height});return {pageOverflow:document.documentElement.scrollWidth>innerWidth+1,scrollWidth:document.documentElement.scrollWidth,issues};
  })())`));reports.push({width,state:label,...measured});console.log(JSON.stringify(reports.at(-1)));}
  async function roomAtWidth(width:number){
    await open(width);
    await click('Sala');
    await click('Criar sala');
    await field('Seu nome','Participante com nome completo para verificar alinhamento');
    await click('Criar sala');
    await until(()=>evaluate('document.querySelector(".room-code")?.textContent'),'real room');
    await until(()=>evaluate('document.querySelector(".room-connection-dot[role=status]")?.getAttribute("aria-label")==="Conectado"'),'room connected');
    await until(()=>evaluate('Boolean(document.querySelector(".room-sidebar-participants .room-participant-creator"))'),'creator is visible in the roster');
    await inspect('participants',width);
    await screenshot('participants-'+width);
    await click('Menu da sala');
    await inspect('room-menu',width);
    await screenshot('room-menu-'+width);
    await escape();
    await click('Menu da sala');
    await click('Sair da sala');
    await until(()=>evaluate('!document.querySelector(".live-room-header")'),'leave');
  }
  for(const width of (Bun.argv.includes('--snapshots-only')?[]:(Bun.argv.find(value=>value.startsWith('--widths='))?.slice(9).split(',').map(Number)??[320,390,768,820,920,1024,1280,1440]))){
    if(Bun.argv.includes('--rooms-only')){await roomAtWidth(width);continue;}
    await open(width);await inspect('free',width);const beforeRail=JSON.parse(await evaluate('JSON.stringify(document.querySelector(".learn-editor-body").getBoundingClientRect().toJSON())'));const original=await editorText();await click('Expandir navegação');await settled();if(width<=700){const afterRail=JSON.parse(await evaluate('JSON.stringify(document.querySelector(".learn-editor-body").getBoundingClientRect().toJSON())'));assert.equal(afterRail.width,beforeRail.width,'mobile navigation overlays without squeezing the editor');assert.equal(await editorText(),original,'expanding navigation preserves code');await escape();assert.equal(await evaluate('document.querySelector(".workspace-personalizable").classList.contains("rail-collapsed")'),true, 'Escape collapses mobile navigation');assert.equal(await evaluate('document.activeElement===document.querySelector("button[aria-label=\\"Expandir navegação\\"]")'),true,'Escape returns focus to navigation toggle');await click('Expandir navegação');await settled();const body=JSON.parse(await evaluate('JSON.stringify(document.querySelector(".learn-editor-body").getBoundingClientRect().toJSON())'));const x=width-15,y=Math.round(body.top+40);await send('input.performActions',{context,actions:[{type:'pointer',id:'outside-navigation',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x,y},{type:'pointerDown',button:0},{type:'pointerUp',button:0}]}]});await settled();assert.equal(await evaluate('document.querySelector(".workspace-personalizable").classList.contains("rail-collapsed")'),true,'real pointer outside mobile navigation collapses it');assert.equal(await evaluate('document.activeElement===document.querySelector(".cm-content")'),true,'click outside navigation still focuses the editor');await click('Expandir navegação');await settled();}await inspect('expanded',width);await screenshot('expanded-'+width);
    for(const preset of ['Testes','Sala ao vivo','Padrão']){await click('Layout');await evaluate(`Array.from(document.querySelectorAll('.layout-presets button')).find(el=>el.textContent.trim()===${JSON.stringify(preset)}).click();true`);await settled();await inspect('expanded-preset-'+preset,width);await screenshot('expanded-'+preset.replaceAll(' ','-')+'-'+width);}
    await click('Recolher navegação');await click('Layout');await inspect('layout-menu',width);await escape();
    await click('Desafios');await until(()=>evaluate('document.querySelectorAll(".preview-catalog-list li").length===1'),'challenge list');await inspect('catalog',width);await screenshot('catalog-'+width);await click('Abrir desafio Somando dois números');await until(()=>evaluate('document.querySelector("aside[aria-label=Enunciado]")?.getBoundingClientRect().width>50'),'statement loaded');await settled();await inspect('statement',width);
    await source('escreva 15');await click('Executar');await until(()=>evaluate('Boolean(document.querySelector(".console-output"))'),'real console result');await inspect('console',width);
    assert.equal(await evaluate(`Boolean(document.querySelector('.learn-editor-bar [aria-label="Mais ações"]'))`),false,'Run toolbar has no secondary menu');
    await click('Limpar saída');
    await until(()=>evaluate('!document.querySelector(".console-output")'),'output cleared from console');
    await source('escreva desconhecido');await click('Executar');
    await click('Abrir diagnóstico de execução');await until(()=>evaluate('document.querySelector(".learn-diagnostics")?.hidden===false'),'diagnostics');
    await inspect('diagnostics',width);await screenshot('diagnostics-'+width);await evaluate('document.querySelector(".learn-diagnostics article button").click();true');await settled();
    await open(width);await click('Sala ao vivo');await click('Criar sala');await inspect('create-dialog',width);await screenshot('create-'+width);await escape();await click('Entrar com um código');await inspect('join-dialog',width);await escape();
    await click('Lousa');await settled();await evaluate('document.querySelector(".local-board").scrollIntoView({block:"center"});true');await inspect('board',width);await click('Mais formas');await inspect('shapes',width);await screenshot('shapes-'+width);await escape();await click('Cor do desenho');await inspect('colors',width);await escape();await click('Abrir anexos da sala');await inspect('attachments',width);await screenshot('attachments-'+width);await escape();
    await click('Abrir chat');await inspect('board-chat',width);await screenshot('chat-'+width);
    await open(width);await click('Abrir console');await click('Console');await click('Adicionar entrada');await inspect('inputs',width);await screenshot('inputs-'+width);
    await roomAtWidth(width);
  }
  for(const [width,height] of ((Bun.argv.includes('--snapshots-only')||Bun.argv.includes('--rooms-only'))?[]:[[844,390],[900,360]])){await open(width,'/workspace',height);await inspect('landscape',width);await screenshot('landscape-'+width);await click('Expandir navegação');await inspect('landscape-expanded',width);await screenshot('landscape-expanded-'+width);}
  for(const width of (Bun.argv.includes('--rooms-only')?[]:[320,390,768])){
    await open(width);await source(Array.from({length:30},(_,index)=>'# Linha '+(index+1)).join('\n'));await click('Executar');await Bun.sleep(750);await click('Código e entradas desta saída');await settled();
    const snapshot=JSON.parse(await evaluate(`JSON.stringify((()=>{const pre=document.querySelector('.execution-flow-snapshot[open] pre'),panel=pre.closest('.execution-flow-result'),r=pre.getBoundingClientRect(),p=panel.getBoundingClientRect();return {left:r.left,right:r.right,panelLeft:p.left,panelRight:p.right,overflow:pre.scrollWidth>pre.clientWidth+1||r.left<p.left-1||r.right>p.right+1}})())`));
    reports.push({width,state:'snapshot',pageOverflow:snapshot.overflow,issues:snapshot.overflow?[{label:'Código executado',snapshot}]:[]});console.log(JSON.stringify(reports.at(-1)));await screenshot('snapshot-'+width);
  }
  await writeFile(join(frontend,'.taste-skill','responsive-audit.json'),JSON.stringify(reports,null,2));const problems=reports.filter(item=>item.pageOverflow||item.issues.length);console.log('AUDIT COMPLETE '+reports.length+' states; '+problems.length+' states with findings');if(Bun.argv.includes('--assert'))assert.deepEqual(problems,[],'responsive controls must remain inside their clipping panels');await send('session.end',{});
} finally {
  socket?.close();
  for (const process of processes.reverse()) {
    process.kill('SIGTERM');
    const timer = setTimeout(() => process.kill('SIGKILL'), 5000);
    try {await process.exited;} finally {clearTimeout(timer);}
  }
  await rm(temporary, {recursive: true, force: true});
}
