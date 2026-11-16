// Two isolated Firefox user contexts against the main /workspace and a managed,
// temporary API. Requires Bun, Go and Firefox; never opens backend/data/caminho.db.
import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'node:net';

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const temporary = await mkdtemp(join(tmpdir(), 'caminho-room-workspace-'));
const processes: ReturnType<typeof Bun.spawn>[] = [];
let socket: WebSocket | undefined;
let context = '';
let evaluate: (expression: string) => Promise<any> = async () => '';
let apiLogs = '', viteLogs = '', browserLogs = '';
const memberships: {roomId: string; resumeToken: string}[] = [];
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
  await writeFile(config, `export default ${JSON.stringify({root: frontend, server: {host: '127.0.0.1', port, strictPort: true, proxy: {'/api': {target: api, changeOrigin: false, ws: true}}}})};\n`);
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
  // Retain genuine WebSockets only to simulate a replaced connection below.
  // This does not provide room data or replace HTTP/WebSocket transport.
  await send('script.addPreloadScript', {functionDeclaration: `()=>{const Native=window.WebSocket;window.roomTestSockets=[];window.WebSocket=class extends Native{constructor(...args){super(...args);if(String(args[0]).includes('/api/rooms-sync/'))window.roomTestSockets.push(this);}};}`});
  evaluate = async expression => {const result = await send('script.evaluate', {expression, target: {context}, awaitPromise: true}); if (result.type === 'exception') throw Error(expression + '\n' + JSON.stringify(result)); return result.result.value;};
  async function click(label: string) {
    const controls = `Array.from((Array.from(document.querySelectorAll('dialog[open]')).at(-1)??document).querySelectorAll('button,a,summary'))`;
    const element = `(${controls}.find(el=>el.getAttribute('aria-label')===${JSON.stringify(label)})??${controls}.find(el=>el.textContent.trim()===${JSON.stringify(label)}))`;
    await until(() => evaluate(`Boolean(${element})`), 'control ' + label);
    await evaluate(`(${element}).click();true`);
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
    await writeFile(join(frontend, '.taste-skill', `room-workspace-${name}.png`), Buffer.from(shot.data, 'base64'));
  }
  async function openWorkspace(userContext: string) {
    context = (await send('browsingContext.create', {type: 'window', userContext})).context;
    await send('browsingContext.setViewport', {context, viewport: {width: 1280, height: 900}, devicePixelRatio: 1});
    await send('browsingContext.navigate', {context, url: base + '/workspace', wait: 'complete'});
    await until(() => evaluate('Boolean(document.querySelector(".cm-content"))'), 'main workspace editor');
    return context;
  }
  await mkdir(join(frontend, '.taste-skill'), {recursive: true});
  const userA = await send('browser.createUserContext', {}), userB = await send('browser.createUserContext', {});
  const a = await openWorkspace(userA.userContext);
  await click('Sala ao vivo'); await click('Criar sala');
  await field('Seu nome', 'Pedro'); await field('Identificação visual', 'professor'); await click('Criar sala');
  await until(() => evaluate('document.querySelector(".room-code")?.textContent'), 'created real room');
  const code = await evaluate('document.querySelector(".room-code").textContent');
  await until(() => evaluate('document.querySelector(".room-connection-dot[role=status]")?.getAttribute("aria-label")==="Conectado"'), 'creator connected');
  assert.notEqual(code, 'CAM-24', 'room code comes from the backend');
  const observerResponse = await fetch(api + '/api/rooms/join', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({name: 'Verificação HTTP', accessCode: code})});
  assert.equal(observerResponse.status, 200); const observer = await observerResponse.json(); memberships.push(observer);
  async function acceptedSource() {const response = await fetch(`${api}/api/rooms/${observer.roomId}`, {headers: {Authorization: `Bearer ${observer.resumeToken}`}}); assert.equal(response.status, 200); return (await response.json()).source;}
  const b = await openWorkspace(userB.userContext);
  await click('Sala ao vivo'); await click('Entrar com um código'); await field('Seu nome', 'Ana'); await field('Código da sala', code); await click('Entrar');
  await until(() => evaluate('document.querySelector(".room-connection-dot[role=status]")?.getAttribute("aria-label")==="Conectado"'), 'second participant connected');
  await click('Participantes'); await until(() => evaluate('document.querySelector(".room-participants")?.textContent.includes("Pedro")'), 'real participant list');
  assert((await evaluate('document.querySelector(".room-participants").textContent')).includes('Você'));
  assert.equal(await evaluate('document.querySelectorAll(".room-participants .avatar,.room-participants .participant-avatar").length'), 0);
  await click('Participantes');
  const program = 'var valor: numero\nleia valor\nexiba "Dobro: ${valor * 2}"\n# acentuação e combinação é 😀';
  context = a; await source(program);
  context = b; await until(async () => await editorText() === program && await acceptedSource() === program, 'Yjs/CodeMirror and Go converge');
  context = a;
  await until(() => evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(animation=>animation.effect?.getTiming().iterations===Infinity||animation.playState!=="running")'), 'layout settles before measuring remote presence');
  const lineGeometry = () => evaluate('JSON.stringify(Array.from(document.querySelectorAll(".cm-content>.cm-line"),line=>{const r=line.getBoundingClientRect();return {left:r.left,top:r.top,height:r.height,padding:getComputedStyle(line).paddingLeft};}))');
  async function remoteMetrics(name: string) {
    return JSON.parse(await evaluate(`JSON.stringify((()=>{
      const label=Array.from(document.querySelectorAll('.cm-ySelectionInfo')).find(el=>el.textContent===${JSON.stringify(name)});
      if(!label)return null;
      const caret=label.closest('.cm-ySelectionCaret'),line=caret.closest('.cm-line');
      const walker=document.createTreeWalker(line,NodeFilter.SHOW_TEXT,{acceptNode(node){return node.parentElement?.closest('.cm-ySelectionCaret,.cm-placeholder')?NodeFilter.FILTER_REJECT:NodeFilter.FILTER_ACCEPT;}});
      let node,codeRight=-Infinity;const range=document.createRange();
      while(node=walker.nextNode()){range.selectNodeContents(node);for(const r of range.getClientRects())codeRight=Math.max(codeRight,r.right);}
      const box=el=>{const r=el.getBoundingClientRect();return {left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height};};
      const css=getComputedStyle(label);
      return {label:box(label),caret:box(caret),viewport:box(document.querySelector('.cm-scroller')),codeRight,placement:label.dataset.placement,opacity:css.opacity,visibility:css.visibility};
    })())`));
  }
  async function moveCursorToFirstLine() {
    await evaluate('document.querySelector(".cm-content").focus();true');
    await send('input.performActions',{context,actions:[{type:'key',id:'presence-first-line',actions:[{type:'keyDown',value:'\uE009'},{type:'keyDown',value:'\uE011'},{type:'keyUp',value:'\uE011'},{type:'keyUp',value:'\uE009'}]}]});
  }
  const linesBeforePresence = await lineGeometry();
  context = b;
  // B advertises a genuine y-codemirror selection; A resolves its server-associated
  // participant cursor through the shared Y.Doc rather than trusting a display name.
  await evaluate('document.querySelector(".cm-content").focus();true');
  await send('input.performActions', {context, actions: [{type: 'key', id: 'remote-cursor', actions: [{type: 'keyDown', value: '\uE009'}, {type: 'keyDown', value: '\uE010'}, {type: 'keyUp', value: '\uE010'}, {type: 'keyUp', value: '\uE009'}]}]});
  context = a; await evaluate('document.querySelector(".cm-content").focus();true');
  await send('input.performActions', {context, actions: [{type: 'key', id: 'local-cursor', actions: [{type: 'keyDown', value: '\uE009'}, {type: 'keyDown', value: '\uE011'}, {type: 'keyUp', value: '\uE011'}, {type: 'keyUp', value: '\uE009'}]}]});
  await click('Participantes');
  await until(() => evaluate('document.querySelector("button[aria-label=\\"Ir para o cursor de Ana\\"]")?.disabled===false'), 'remote canonical cursor available');
  await click('Ir para o cursor de Ana');
  await until(() => evaluate('document.activeElement===document.querySelector(".cm-content")'), 'participant jump focuses editor');
  assert((await evaluate('window.getSelection().anchorNode?.textContent??""')).includes('acentuação'), 'participant cursor targets the correct source line');
  await until(() => evaluate('Boolean(Array.from(document.querySelectorAll(".cm-ySelectionInfo")).find(label=>label.textContent==="Ana"))'), 'remote participant label');
  assert.equal(await lineGeometry(), linesBeforePresence, 'remote caret and label never change line height or indentation');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".cm-ySelectionCaret")).every(caret=>caret.getBoundingClientRect().width<=2.1)'), true, 'remote caret is a thin marker');
  await until(async()=>{const value=await remoteMetrics('Ana');return value?.placement==='line-end'&&value.opacity==='1'&&value.visibility==='visible'&&value.label.left>=value.codeRight+8;}, 'participant badge occupies free space after the code');
  // A selection across several lines must not introduce the binding default's
  // margins. Keeping its head on the first line also exercises label placement.
  context = b; await evaluate('document.querySelector(".cm-content").focus();true');
  await send('input.performActions', {context, actions:[{type:'key',id:'remote-range',actions:[
    {type:'keyDown',value:'\uE009'},{type:'keyDown',value:'\uE008'},{type:'keyDown',value:'\uE011'},
    {type:'keyUp',value:'\uE011'},{type:'keyUp',value:'\uE008'},{type:'keyUp',value:'\uE009'},
  ]}]});
  context = a;
  await until(() => evaluate('document.querySelectorAll(".cm-yLineSelection").length>=2'), 'remote multi-line selection');
  assert.equal(await lineGeometry(), linesBeforePresence, 'remote selection preserves all code line positions');
  await until(() => evaluate('(()=>{const label=Array.from(document.querySelectorAll(".cm-ySelectionInfo")).find(el=>el.textContent==="Ana"),viewport=document.querySelector(".cm-scroller").getBoundingClientRect();if(!label)return false;const r=label.getBoundingClientRect();return r.left>=viewport.left+5&&r.right<=viewport.right-5&&r.top>=viewport.top+5&&r.bottom<=viewport.bottom-5;})()'), 'remote name remains inside editor on first line');
  assert.equal(await editorText(), program, 'presence labels are never part of the shared code');
  await send('input.performActions', {context,actions:[{type:'pointer',id:'presence-hover',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:10,y:10}]}]});
  const firstLineName=await remoteMetrics('Ana');
  assert.equal(firstLineName.placement,'line-end');assert.equal(firstLineName.opacity,'1','name is visible in free space without hovering');
  assert.ok(firstLineName.label.left>=firstLineName.codeRight+8,'name never covers first-line code');
  await screenshot('remote-cursor');

  // A third genuine provider advertises another cursor on the same first line.
  // Badges must consume distinct free-space slots rather than covering each other.
  const userC=await send('browser.createUserContext',{}),c=await openWorkspace(userC.userContext);
  await click('Sala ao vivo');await click('Entrar com um código');await field('Seu nome','Bia');await field('Código da sala',code);await click('Entrar');
  await until(()=>evaluate('document.querySelector(".room-connection-dot[role=status]")?.getAttribute("aria-label")==="Conectado"'),'third participant connected');
  await until(async()=>await editorText()===program,'third provider receives existing source');await moveCursorToFirstLine();
  context=a;
  await until(async()=>{const ana=await remoteMetrics('Ana'),bia=await remoteMetrics('Bia');return ana?.placement==='line-end'&&bia?.placement==='line-end'&&ana.opacity==='1'&&bia.opacity==='1'&&(ana.label.right+4<=bia.label.left||bia.label.right+4<=ana.label.left);},'same-line badges do not overlap');
  for(const name of ['Ana','Bia']){const value=await remoteMetrics(name);assert.ok(value.label.left>=value.codeRight+8);assert.ok(value.label.right<=value.viewport.right-5);}
  assert.equal(await lineGeometry(),linesBeforePresence,'two remote badges preserve code geometry');await screenshot('remote-cursor-two-participants');
  context=c;await click('Menu da sala');await click('Sair da sala');await until(()=>evaluate('!document.querySelector(".live-room-header")'),'third participant leaves');
  await send('browsingContext.close',{context:c});context=a;
  await until(async()=>!(await remoteMetrics('Bia')),'departed participant badge is removed');

  // On a narrow editor the third source line has no free space after its text.
  // Keep the caret visible and reveal its bounded tooltip only on direct hover.
  await send('browsingContext.setViewport',{context,viewport:{width:390,height:900},devicePixelRatio:1});
  await until(()=>evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(animation=>animation.effect?.getTiming().iterations===Infinity||animation.playState!=="running")'),'narrow editor settles');
  context=b;await moveCursorToFirstLine();
  await send('input.performActions',{context,actions:[{type:'key',id:'presence-third-line',actions:[{type:'keyDown',value:'\uE015'},{type:'keyUp',value:'\uE015'},{type:'keyDown',value:'\uE015'},{type:'keyUp',value:'\uE015'},{type:'keyDown',value:'\uE011'},{type:'keyUp',value:'\uE011'}]}]});
  context=a;await send('input.performActions',{context,actions:[{type:'pointer',id:'presence-hover',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:10,y:10}]}]});
  await until(async()=>{const value=await remoteMetrics('Ana');return value?.placement==='cursor'&&value.visibility==='visible'&&value.opacity==='0';},'tight line uses hover fallback');
  const fallback=await remoteMetrics('Ana');assert.ok(fallback.caret.width<=2.1);assert.ok(fallback.caret.left>=fallback.viewport.left&&fallback.caret.right<=fallback.viewport.right);
  const hover={x:Math.round(fallback.caret.left+fallback.caret.width/2),y:Math.round(fallback.caret.top+fallback.caret.height/2)};
  await send('input.performActions',{context,actions:[{type:'pointer',id:'presence-hover',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',...hover}]}]});
  await until(async()=>(await remoteMetrics('Ana'))?.opacity==='1','direct caret hover reveals fallback name');
  const revealed=await remoteMetrics('Ana');assert.ok(revealed.label.left>=revealed.viewport.left+5&&revealed.label.right<=revealed.viewport.right-5&&revealed.label.top>=revealed.viewport.top+5&&revealed.label.bottom<=revealed.viewport.bottom-5);
  assert.equal(await editorText(),program,'fallback presence never edits source');await screenshot('remote-cursor-fallback-390');
  await send('input.performActions',{context,actions:[{type:'pointer',id:'presence-hover',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:10,y:10}]}]});
  await until(async()=>(await remoteMetrics('Ana'))?.opacity==='0','fallback label hides after leaving the caret');
  await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});
  await until(()=>evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(animation=>animation.effect?.getTiming().iterations===Infinity||animation.playState!=="running")'),'desktop editor restored');
  context = b;
  await send('input.performActions', {context, actions:[{type:'key',id:'collapse-range',actions:[{type:'keyDown',value:'\uE009'},{type:'keyDown',value:'\uE010'},{type:'keyUp',value:'\uE010'},{type:'keyUp',value:'\uE009'}]}]});
  console.log('PASS real main workspace: create, join, canonical participants, Unicode CRDT convergence and cursor jump');

  // A physical pointer click gives the Clipboard API a genuine user activation.
  const copy = JSON.parse(await evaluate('JSON.stringify((()=>{const r=document.querySelector("button[aria-label=\\"Copiar código\\"]").getBoundingClientRect();return{x:Math.round(r.left+r.width/2),y:Math.round(r.top+r.height/2)};})())'));
  await send('input.performActions', {context, actions: [{type: 'pointer', id: 'copy-pointer', parameters: {pointerType: 'mouse'}, actions: [{type: 'pointerMove', ...copy}, {type: 'pointerDown', button: 0}, {type: 'pointerUp', button: 0}]}]});
  await until(() => evaluate('document.querySelector(".live-room-header")?.textContent.includes("Código copiado")'), 'copy confirmation');
  assert.equal(await evaluate('document.querySelectorAll("dialog[open]").length'), 0, 'copy feedback never opens a dialog');

  // Share the input through the existing API and execute the same immutable snapshot.
  await click('Abrir console'); await click('Entradas'); await click('+ Adicionar entrada'); await field('Entrada 1', '5');
  await click('Compartilhar entradas'); await until(() => evaluate('document.querySelector(".shared-input-controls")?.textContent.includes("Entradas compartilhadas")'), 'shared input saved');
  context = a; await click('Abrir console'); await click('Entradas');
  await until(() => evaluate('document.querySelector(".ws-inputs textarea")?.value==="5"'), 'other participant receives inputs');
  await until(() => evaluate('!Array.from(document.querySelectorAll("button")).find(el=>el.textContent.trim()==="Executar")?.disabled'), 'execute is enabled');
  await click('Executar'); await click('Saída');
  await until(() => evaluate('document.querySelector(".ws-output")?.textContent==="Dobro: 10\\n"'), 'shared output on A');
  context = b; await click('Saída'); await until(() => evaluate('document.querySelector(".ws-output")?.textContent==="Dobro: 10\\n"'), 'same shared output on B');
  await click('Código e entradas executados'); assert((await evaluate('document.querySelector(".ws-snapshot").textContent')).includes(program));
  const after = program + '\n# código alterado depois da execução';
  context = a; await source(after);
  context = b; await until(() => evaluate('document.body.innerText.includes("O código mudou após esta execução")'), 'stale execution banner from remote edit');
  assert.equal(await evaluate('document.querySelector(".ws-output").textContent'), 'Dobro: 10\n', 'editing preserves completed output');
  assert.equal(await evaluate('document.querySelector(".ws-snapshot pre").textContent'), program, 'snapshot remains the executed code');
  console.log('PASS shared inputs, common execution, immutable snapshot and stale-result notice');

  // The chat remains local: exercise real keyboard submission without fabricating
  // remote messages or calling a chat endpoint that does not exist.
  await click('Abrir chat');
  assert.equal(await evaluate('document.querySelector(".room-chat .ws-empty").textContent'), 'Nenhuma mensagem.');
  await evaluate(`(()=>{const el=document.querySelector('textarea[aria-label="Mensagem"]');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(el,'Mensagem nesta aba');el.dispatchEvent(new Event('input',{bubbles:true}));return true;})()`);
  await click('Fechar chat'); await click('Abrir chat');
  assert.equal(await evaluate('document.querySelector("textarea[aria-label=Mensagem]").value'), 'Mensagem nesta aba', 'chat draft survives closing');
  await evaluate('document.querySelector("textarea[aria-label=Mensagem]").focus();true');
  await send('input.performActions', {context, actions: [{type: 'key', id: 'chat-key', actions: [{type: 'keyDown', value: '\uE008'}, {type: 'keyDown', value: '\uE007'}, {type: 'keyUp', value: '\uE007'}, {type: 'keyUp', value: '\uE008'}]}]});
  assert.equal(await evaluate('document.querySelector("textarea[aria-label=Mensagem]").value'), 'Mensagem nesta aba\n', 'Shift+Enter adds a line break');
  await send('input.performActions', {context, actions: [{type: 'key', id: 'chat-key', actions: [{type: 'keyDown', value: '\uE007'}, {type: 'keyUp', value: '\uE007'}]}]});
  await until(() => evaluate('document.querySelector(".chat-messages").textContent.includes("Mensagem nesta aba")'), 'Enter submits local chat');
  await click('Fechar chat'); await click('Abrir chat');
  assert((await evaluate('document.querySelector(".chat-messages").textContent')).includes('Mensagem nesta aba'), 'local messages survive closing');
  await click('Fechar chat');
  context = a; await click('Abrir chat');
  assert.equal(await evaluate('document.querySelector(".chat-messages").children.length'), 0, 'local chat is not presented as synchronized');
  await click('Fechar chat'); context = b;
  console.log('PASS local chat empty state, draft preservation, Shift+Enter, Enter and message preservation');

  // Force a genuine WebSocket disconnection, edit offline and resume the same replica.
  await evaluate('window.roomTestSockets.at(-1).close(4001,"teste de reconexão");true');
  await until(() => evaluate('document.querySelector(".room-connection-dot[role=status]")?.getAttribute("aria-label")==="Desconectado"'), 'connection state changes');
  const offline = after + '\n# edição offline preservada'; await source(offline);
  await click('Menu da sala'); await click('Reconectar');
  await until(() => evaluate('document.querySelector(".room-connection-dot[role=status]")?.getAttribute("aria-label")==="Conectado"'), 'manual reconnect');
  context = a; await until(async () => await editorText() === offline && await acceptedSource() === offline, 'offline edits converge after reconnect');
  console.log('PASS connection indicator and real reconnection without losing offline edits');

  context = b;
  for (const width of [1280, 768, 390]) {
    await send('browsingContext.setViewport', {context, viewport: {width, height: 900}, devicePixelRatio: 1});
    await until(() => evaluate('document.documentElement.scrollWidth<=innerWidth'), 'no horizontal page overflow at ' + width);
    if (!await evaluate('document.querySelector("aside[aria-label=\\"Sala ao vivo\\"]")?.classList.contains("is-open")')) await click('Alternar painel lateral');
    await screenshot(String(width));
    await click('Participantes');
    await until(() => evaluate('document.querySelector(".room-participants")?.open'), 'participants opens at ' + width);
    await screenshot(`participants-${width}`);
    assert.equal(await evaluate('(()=>{const p=document.querySelector(".room-participants .room-popover").getBoundingClientRect(),b=document.querySelector("button[aria-label=\\"Ir para o cursor de Pedro\\"]"),r=b.getBoundingClientRect(),hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);return p.left>=0&&p.right<=innerWidth&&p.top>=0&&p.bottom<=innerHeight&&(b===hit||b.contains(hit))&&Array.from(document.querySelectorAll(".room-participants li")).every(row=>{const r=row.getBoundingClientRect(),hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);return row===hit||row.contains(hit);});})()'), true, 'participant controls are visible and not clipped at ' + width);
    await evaluate('document.querySelector(".room-participants summary").focus();true');
    await send('input.performActions', {context, actions: [{type: 'key', id: 'close-participants', actions: [{type: 'keyDown', value: '\uE00C'}, {type: 'keyUp', value: '\uE00C'}]}]});
    assert.equal(await evaluate('document.querySelector(".room-participants").open'), false, 'Escape closes participants at ' + width);
    assert.equal(await evaluate('document.querySelector(".room-code").textContent'), code, 'Escape preserves room at ' + width);
    await click('Menu da sala');
    await until(() => evaluate('document.querySelector(".room-options")?.open'), 'room menu opens at ' + width);
    await screenshot(`menu-${width}`);
    assert.equal(await evaluate('(()=>{const p=document.querySelector(".room-options .room-popover").getBoundingClientRect(),b=Array.from(document.querySelectorAll(".room-options button")).find(el=>el.textContent.trim()==="Reconectar"),r=b.getBoundingClientRect(),hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);return p.left>=0&&p.right<=innerWidth&&p.top>=0&&p.bottom<=innerHeight&&(b===hit||b.contains(hit))&&Array.from(document.querySelectorAll(".room-options button")).every(button=>{const r=button.getBoundingClientRect(),hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);return button===hit||button.contains(hit);});})()'), true, 'room menu controls are visible and not clipped at ' + width);
    await evaluate('document.querySelector(".room-options summary").focus();true');
    await send('input.performActions', {context, actions: [{type: 'key', id: 'close-room-menu', actions: [{type: 'keyDown', value: '\uE00C'}, {type: 'keyUp', value: '\uE00C'}]}]});
    assert.equal(await evaluate('document.querySelector(".room-options").open'), false, 'Escape closes room menu at ' + width);
    assert.equal(await evaluate('document.querySelector(".room-code").textContent'), code, 'Escape preserves room after closing menu at ' + width);
  }
  await send('browsingContext.setViewport', {context, viewport: {width: 1280, height: 900}, devicePixelRatio: 1});
  await click('Menu da sala'); await click('Sair da sala');
  await until(() => evaluate('!document.querySelector(".live-room-header")'), 'leave removes participation');
  context = a; await click('Participantes');
  await until(() => evaluate('!document.querySelector(".room-participants")?.textContent.includes("Ana")'), 'other client sees leave');
  console.log('PASS leave and responsive 1280/768/390; screenshots in .taste-skill/room-workspace-*.png');
  await send('session.end', {});
} finally {
  for (const membership of memberships) await fetch(`${api}/api/rooms/${membership.roomId}/leave`, {method: 'POST', headers: {Authorization: `Bearer ${membership.resumeToken}`}}).catch(() => undefined);
  socket?.close();
  for (const process of processes.reverse()) {
    process.kill('SIGTERM');
    const timer = setTimeout(() => process.kill('SIGKILL'), 5000);
    try {await process.exited;} finally {clearTimeout(timer);}
  }
  await rm(temporary, {recursive: true, force: true});
}
