// Firefox + Vite/preview :5173, with proxy to a temporary API for manual execution.
// Challenge reads use controlled fixtures; no database writes.
import { mkdtemp, rm, mkdir, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { strict as assert } from 'node:assert';
const profile = await mkdtemp(join(tmpdir(), 'caminho-challenges-'));
const browser = Bun.spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0'], { stdout: 'pipe', stderr: 'pipe' });
let endpoint = '', logs = ''; let debug = async () => '';
async function read(stream: ReadableStream<Uint8Array>) { for await (const bytes of stream) { logs += new TextDecoder().decode(bytes); endpoint ||= logs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0] ?? ''; } }
void read(browser.stdout); void read(browser.stderr);
async function until(check: () => unknown | Promise<unknown>, label: string) { const end = Date.now() + 15000; while (!await check()) { if (Date.now() > end) { console.log(await debug()); throw Error('Timeout ' + label + '\n' + logs); } await Bun.sleep(20); } }
let ws: WebSocket | undefined;
try {
  await until(() => endpoint, 'Firefox'); ws = new WebSocket(endpoint + '/session'); await until(() => ws!.readyState === 1, 'BiDi');
  let sequence = 0; const pending = new Map<number, any>();
  ws.onmessage = e => { const m = JSON.parse(String(e.data)), task = pending.get(m.id); if (task) { pending.delete(m.id); m.type === 'error' ? task.reject(Error(JSON.stringify(m))) : task.resolve(m.result); } };
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => { const id = ++sequence; const timer = setTimeout(() => { pending.delete(id); reject(Error(method + ' timeout')); }, 15000); pending.set(id, { resolve: (v: any) => { clearTimeout(timer); resolve(v); }, reject: (e: Error) => { clearTimeout(timer); reject(e); } }); ws!.send(JSON.stringify({ id, method, params })); });
  await send('session.new', { capabilities: {} }); let context = (await send('browsingContext.create', { type: 'window' })).context;
  async function evaluate(expression: string) { const r = await send('script.evaluate', { expression, target: { context }, awaitPromise: true }); if (r.type === 'exception') throw Error(expression + '\n' + JSON.stringify(r)); return r.result.value; }
  async function click(label: string) {
    const find = `Array.from((Array.from(document.querySelectorAll('dialog[open]')).at(-1) ?? document).querySelectorAll('button,a,summary')).find(el => el.getAttribute('aria-label') === ${JSON.stringify(label)} || el.textContent.trim() === ${JSON.stringify(label)})`;
    await until(() => evaluate(`Boolean(${find})`), 'control ' + label);
    await evaluate(`(${find}).click(); true`);
  }
  async function escape() { await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [{ type: 'keyDown', value: '\uE00C' }, { type: 'keyUp', value: '\uE00C' }] }] }); }
  async function source(value: string) { await evaluate(`(() => { const el = document.querySelector('.cm-content'); el.focus(); window.getSelection().selectAllChildren(el); document.execCommand('insertText',false,${JSON.stringify(value)}); return true; })()`); }
  async function screenshot(name: string) { await until(()=>evaluate('document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'),'panel animations settled'); const shot = await send('browsingContext.captureScreenshot', { context, origin: 'document' }); await writeFile(`.taste-skill/challenges-${name}.png`, Buffer.from(shot.data, 'base64')); }
  await mkdir('.taste-skill', { recursive: true });
  debug = () => evaluate('document.body.innerText');
  const userA=await send('browser.createUserContext',{}),userB=await send('browser.createUserContext',{});
  const a=(await send('browsingContext.create',{type:'window',userContext:userA.userContext})).context;
  const b=(await send('browsingContext.create',{type:'window',userContext:userB.userContext})).context;
  const go=async(c:string)=>{context=c;await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});await send('browsingContext.navigate',{context,url:'http://127.0.0.1:5173/workspace',wait:'complete'});await until(()=>evaluate('Boolean(document.querySelector(".cm-content"))'),'workspace');};
  const field=async(label:string,value:string)=>evaluate(`(()=>{const el=Array.from(document.querySelectorAll('label')).find(l=>l.textContent.includes(${JSON.stringify(label)})).querySelector('input,select');const proto=el.tagName==='SELECT'?HTMLSelectElement.prototype:HTMLInputElement.prototype;Object.getOwnPropertyDescriptor(proto,'value').set.call(el,${JSON.stringify(value)});el.dispatchEvent(new Event(el.tagName==='SELECT'?'change':'input',{bubbles:true}));return true;})()`);
  await go(a);assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),'# <3');
  await evaluate('window.profileRequests=0;window.preProfileFetch=fetch;window.fetch=(...args)=>{window.profileRequests++;return window.preProfileFetch(...args)};true');
  await click('Perfil');
  await until(()=>evaluate('Boolean(document.querySelector("dialog.profile-dialog[open]"))'),'profile opened');
  assert.equal(await evaluate('Boolean(document.querySelector(".ws-sidebar .rail-profile .profile-trigger"))'),true);
  assert.equal(await evaluate('document.querySelector(".profile-trigger").getAttribute("aria-expanded")'),'true');
  await click('Fechar perfil');
  await until(()=>evaluate('!document.querySelector("dialog.profile-dialog[open]")'),'profile closed');
  assert.equal(await evaluate('window.profileRequests'),0);await evaluate('window.fetch=window.preProfileFetch;true');
  await click('Sala ao vivo');await click('Criar uma sala');await field('Seu nome','Pedro');await field('Identificação visual','professor');await click('Criar sala');
  await until(()=>evaluate('document.querySelector(".room-code")?.textContent'),'created');
  const code=await evaluate('document.querySelector(".room-code").textContent');
  await until(()=>evaluate('Array.from(document.querySelectorAll(".room-options span")).some(e=>e.textContent==="Conectado")'),'A connected');
  assert.equal(await evaluate('document.querySelector(".room-role").textContent'),'Professor');
  await go(b);await click('Sala ao vivo');await field('Seu nome','Ana');await field('Código da sala',code);await click('Entrar');
  await until(()=>evaluate('document.querySelector(".room-code")?.textContent'),'joined');
  await until(()=>evaluate('Array.from(document.querySelectorAll(".room-options span")).some(e=>e.textContent==="Conectado")'),'B connected');
  assert.equal(await evaluate('document.querySelector(".room-role").textContent'),'Aluno');
  await until(()=>evaluate('document.querySelector(".room-participants summary").textContent.includes("2 participantes")'),'two participants');
  assert.equal(await evaluate('document.querySelectorAll(".room-participants i,.room-participants .avatar").length'),0);
  await until(()=>evaluate('document.querySelector(".cm-content").innerText==="# <3"'),'one initial comment, no duplicate on join');
  const program='var valor: numero\nleia valor\nexiba "Dobro: ${valor * 2}"';
  context=a;await source(program);context=b;await until(()=>evaluate(`document.querySelector('.cm-content').innerText===${JSON.stringify(program)}`),'CRDT code synchronized');
  await click('Abrir painel de execução');await click('+ Adicionar entrada');
  await evaluate(`var el=document.querySelector('textarea');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(el,'5');el.dispatchEvent(new Event('input',{bubbles:true}));true`);
  await click('Compartilhar entradas');await until(()=>evaluate('document.querySelector(".shared-input-controls span").textContent==="Entradas compartilhadas"'),'inputs saved');
  context=a;await click('Abrir painel de execução');await until(()=>evaluate('document.querySelector("textarea")?.value==="5"'),'inputs synchronized');
  await click('▶ Executar');await until(()=>evaluate('document.querySelector(".ws-output")?.textContent==="Dobro: 10\\n"'),'A shared result');
  context=b;await click('Saída');await until(()=>evaluate('document.querySelector(".ws-output")?.textContent==="Dobro: 10\\n"'),'B shared result');
  await click('Código e entradas executados');assert((await evaluate('document.querySelector(".ws-snapshot").textContent')).includes('Dobro'));
  await evaluate('window.editorNode=document.querySelector(".cm-content"); true');
  await click('Lousa');await until(()=>evaluate('!document.querySelector(".local-board").hidden'),'board opened');assert.equal(await evaluate('document.querySelectorAll(".local-board .ws-secondary-header").length'),0);assert.equal(await evaluate('document.querySelector(".board-empty").textContent'),'A lousa está vazia');
  await evaluate('document.querySelector("[data-tool=pencil]").focus();true');
  await send('input.performActions',{context,actions:[{type:'key',id:'tools-key',actions:[{type:'keyDown',value:'\uE014'},{type:'keyUp',value:'\uE014'}]}]});
  assert.equal(await evaluate('document.querySelector("[data-tool=text]").getAttribute("aria-pressed")'),'true');
  await click('Abrir chat');
  assert.equal(await evaluate('!document.querySelector(".local-board").hidden && !document.querySelector(".room-chat").hidden'),true);
  await screenshot('board-with-chat');
  await click('Fechar chat');
  assert.equal(await evaluate('!document.querySelector(".local-board").hidden'),true);
  await click('Retângulo');
  const drawRect=JSON.parse(await evaluate('JSON.stringify((()=>{const r=document.querySelector(".board-canvas").getBoundingClientRect();return{x:Math.round(r.left+80),y:Math.round(r.top+70)};})())'));
  await send('input.performActions',{context,actions:[{type:'pointer',id:'board-mouse',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:drawRect.x,y:drawRect.y},{type:'pointerDown',button:0},{type:'pointerMove',x:drawRect.x+100,y:drawRect.y+60},{type:'pointerUp',button:0}]}]});
  await until(()=>evaluate('document.querySelectorAll(".board-canvas rect").length===1'),'rectangle');
  await click('Voltar ao editor');await until(()=>evaluate('document.querySelector(".local-board").hidden'),'board closed');
  assert.equal(await evaluate('window.editorNode===document.querySelector(".cm-content")'),true);assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),program);
  await until(()=>evaluate('document.activeElement===document.querySelector(".cm-content")'),'editor focus restored');
  await click('Lousa');assert.equal(await evaluate('document.querySelectorAll(".board-canvas rect").length'),1);
  const pointerClick=async(selector:string,offset=false)=>{const r=JSON.parse(await evaluate(`JSON.stringify((()=>{const r=document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect();return{x:Math.round(r.left+${offset?'160':'r.width/2'}),y:Math.round(r.top+${offset?'90':'r.height/2'})};})())`));await send('input.performActions',{context,actions:[{type:'pointer',id:'shape-mouse',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:r.x,y:r.y},{type:'pointerDown',button:0},{type:'pointerUp',button:0}]}]});};
  await click('Texto');await pointerClick('.board-canvas',true);await until(()=>evaluate('Boolean(document.querySelector(".board-text-form"))'),'text tool');
  await evaluate(`var boardText=document.querySelector('.board-text-form input');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(boardText,'Texto á 😀');boardText.dispatchEvent(new Event('input',{bubbles:true}));true`);await click('Inserir texto');
  assert.equal(await evaluate('document.querySelector(".board-canvas text").textContent'),'Texto á 😀');
  await click('Selecionar');await pointerClick('.board-canvas text');assert.equal(await evaluate('Boolean(document.querySelector(".board-canvas g.is-selected text"))'),true);
  const oldX=Number(await evaluate('document.querySelector(".board-canvas text").getAttribute("x")'));
  await send('input.performActions',{context,actions:[{type:'key',id:'shape-key',actions:[{type:'keyDown',value:'\uE014'},{type:'keyUp',value:'\uE014'}]}]});
  assert.equal(Number(await evaluate('document.querySelector(".board-canvas text").getAttribute("x")')),oldX+1);
  await send('input.performActions',{context,actions:[{type:'key',id:'shape-key',actions:[{type:'keyDown',value:'\uE017'},{type:'keyUp',value:'\uE017'}]}]});assert.equal(await evaluate('document.querySelectorAll(".board-canvas text").length'),0);
  await click('Borracha');await pointerClick('.board-canvas rect');assert.equal(await evaluate('document.querySelectorAll(".board-canvas rect").length'),0);await escape();
  await until(()=>evaluate('document.querySelector(".local-board").hidden'),'Escape closes board');
  await click('Abrir chat');await until(()=>evaluate('!document.querySelector(".room-chat").hidden'),'chat opened');
  await evaluate(`var draft=document.querySelector('textarea[aria-label="Mensagem"]');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(draft,'Mensagem local');draft.dispatchEvent(new Event('input',{bubbles:true}));true`);
  await click('Fechar chat');await click('Abrir chat');assert.equal(await evaluate('document.querySelector("textarea[aria-label=Mensagem]").value'),'Mensagem local');
  await until(()=>evaluate('document.activeElement===document.querySelector("textarea[aria-label=Mensagem]")'),'chat focus');
  await send('input.performActions',{context,actions:[{type:'key',id:'local-chat',actions:[{type:'keyDown',value:'\uE008'},{type:'keyDown',value:'\uE007'},{type:'keyUp',value:'\uE007'},{type:'keyUp',value:'\uE008'}]}]});
  assert.equal(await evaluate('document.querySelector("textarea[aria-label=Mensagem]").value'),'Mensagem local\n');
  await send('input.performActions',{context,actions:[{type:'key',id:'local-chat',actions:[{type:'keyDown',value:'\uE007'},{type:'keyUp',value:'\uE007'}]}]});
  await until(()=>evaluate('document.querySelector(".chat-messages").textContent.includes("Mensagem local")'),'chat sent');await screenshot('room-chat-local');await escape();
  await click('Abrir diagnósticos');await until(()=>evaluate('document.querySelector("#tab-Diagnósticos").getAttribute("aria-selected")==="true"'),'diagnostics opened');
  assert.equal(await evaluate('document.querySelector("#execution-panel").textContent.includes("Nenhum diagnóstico")'),true);await click('Fechar diagnósticos');
  await click('Abrir painel de execução');await click('Saída');assert.equal(await evaluate('document.querySelector(".ws-output").textContent'),'Dobro: 10\n');
  await click('Entradas');assert.equal(await evaluate('document.querySelector(".ws-inputs textarea").value'),'5');await click('Saída');
  await evaluate('document.querySelector(".room-options").open=true;true');await click('Desconectar');
  await until(()=>evaluate('document.querySelector(".room-connection")?.textContent.includes("Desconectado")'),'disconnect');
  // Keep the same replica; merge offline changes instead of replacing accepted code.
  await source(program+'\n# edição offline á 😀');
  await click('Reconectar');await until(()=>evaluate('Array.from(document.querySelectorAll(".room-options span")).some(e=>e.textContent==="Conectado")'),'reconnect');
  context=a;await until(()=>evaluate('document.querySelector(".cm-content").innerText.includes("edição offline á 😀")'),'offline converged');
  // Two local input drafts, then a conflict; the loser retains its text.
  await click('Entradas');await evaluate(`var el=document.querySelector('textarea');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(el,'8');el.dispatchEvent(new Event('input',{bubbles:true}));true`);
  context=b;await click('Entradas');await evaluate(`var el=document.querySelector('textarea');Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(el,'9');el.dispatchEvent(new Event('input',{bubbles:true}));true`);
  context=a;await click('Compartilhar entradas');context=b;await click('Compartilhar entradas');await until(()=>evaluate('document.querySelector(".shared-input-controls").textContent.includes("rascunho foi preservado")'),'input conflict');
  assert.equal(await evaluate('document.querySelector("textarea").value'),'9');await click('Descartar rascunho e recarregar entradas');await until(()=>evaluate('document.querySelector("textarea").value==="8"'),'reload shared inputs');
  await click('Fechar painel de execução');
  await click('Lousa');await until(()=>evaluate('Boolean(document.querySelector(".board-canvas"))'),'local board');await click('Lápis');
  const rect=JSON.parse(await evaluate('JSON.stringify((()=>{const r=document.querySelector(".board-canvas").getBoundingClientRect();return{x:Math.round(r.left+60),y:Math.round(r.top+60)};})())'));
  await send('input.performActions',{context,actions:[{type:'pointer',id:'mouse',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:rect.x,y:rect.y},{type:'pointerDown',button:0},{type:'pointerMove',x:rect.x+60,y:rect.y+30},{type:'pointerUp',button:0}]}]});
  await until(()=>evaluate('document.querySelectorAll(".board-canvas polyline").length===1'),'local drawing');
  await click('Aumentar zoom');await screenshot('room-local-board');await click('Limpar');assert.equal(await evaluate('document.querySelectorAll(".board-canvas polyline").length'),0);
  await click('Voltar ao editor');assert((await evaluate('document.querySelector(".cm-content").innerText')).includes('edição offline'));
  await click('Abrir painel de execução');
  for(const width of [1280,768,390]){context=b;await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await evaluate('new Promise(requestAnimationFrame).then(()=>new Promise(requestAnimationFrame))');assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'),true);await screenshot('room-'+width);
    await click('Fechar painel de execução');await click('Lousa');
    await until(()=>evaluate('!document.querySelector(".local-board").hidden'),'responsive board');
    assert.equal(await evaluate('(()=>{const r=document.querySelector(".local-board .board-tools").getBoundingClientRect(),b=document.querySelector(".local-board").getBoundingClientRect();return r.left>=b.left&&r.right<=b.right&&Math.abs((r.left+r.right-b.left-b.right)/2)<2;})()'),true);assert.equal(await evaluate('Array.from(document.querySelectorAll(".local-board button")).some(b=>b.textContent==="Voltar ao editor")'),false);assert.equal(await evaluate('(()=>{const r=document.querySelector(".board-canvas").getBoundingClientRect(),v=document.querySelector(".board-viewport");return r.height>=v.clientHeight;})()'),true);await screenshot('room-board-'+width);
    await click('Voltar ao editor');await click('Abrir chat');
    assert.equal(await evaluate('(()=>{const r=document.querySelector(".ws-code-container").getBoundingClientRect();return r.width>0&&r.height>120;})()'),true);await screenshot('room-chat-'+width);await click('Fechar chat');
    await click('Perfil');await until(()=>evaluate('Boolean(document.querySelector("dialog.profile-dialog[open]"))'),'responsive profile opened');assert.equal(await evaluate('(()=>{const r=document.querySelector(".profile-trigger").getBoundingClientRect(),rail=document.querySelector(".ws-sidebar").getBoundingClientRect();return r.left>=rail.left&&r.right<=rail.right&&r.bottom<=innerHeight&&r.top>=rail.bottom-80;})()'),true);await screenshot('room-profile-'+width);await click('Fechar perfil');await until(()=>evaluate('!document.querySelector("dialog.profile-dialog[open]")'),'responsive profile closed');
    await click('Abrir painel de execução');}
  context=b;await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});await click('Fechar painel de execução');
  const accepted=await evaluate('document.querySelector(".cm-content").innerText');
  await source('x'.repeat(70000));
  await until(()=>evaluate('document.querySelector(".room-recovery textarea")?.value.length>=70000'),'rejected local text preserved');
  assert.equal(await evaluate('document.querySelector(".cm-content").getAttribute("contenteditable")'),'false');
  await click('Recarregar estado aceito pelo servidor');
  await until(()=>evaluate(`document.querySelector('.cm-content').innerText===${JSON.stringify(accepted)}`),'fresh replica accepted code');
  await until(()=>evaluate('Array.from(document.querySelectorAll(".room-options span")).some(e=>e.textContent==="Conectado")'),'recovered connection');
  assert.equal(await evaluate('document.querySelector(".room-recovery textarea").value.length'),70000);
  // Hold the real diagnostic response while the user explicitly chooses the board.
  await evaluate(`window.originalFetch=fetch;window.fetch=async(url,init)=>{const response=await window.originalFetch(url,init);const parts=new URL(url,location.href).pathname.split('/');if(parts.length===4&&parts[2]==='rooms'&&response.ok)window.acceptedSource=(await response.clone().json()).source;if(parts.length===6&&parts[4]==='executions'&&(!init?.method||init.method==='GET')&&window.holdDiagnostic)return new Promise(resolve=>{window.releaseDiagnostic=()=>resolve(response);});return response;};window.holdDiagnostic=true;true`);
  await source('exiba ausente');await until(()=>evaluate('window.acceptedSource==="exiba ausente"'),'Go received error program');
  await click('▶ Executar');await click('Lousa');await until(()=>evaluate('Boolean(window.releaseDiagnostic)'),'diagnostic held');
  await evaluate('window.releaseDiagnostic();window.holdDiagnostic=false;new Promise(requestAnimationFrame)');
  assert.equal(await evaluate('document.querySelector(".local-board").hidden'),false);
  await click('Abrir diagnósticos');await until(()=>evaluate('document.querySelector(".ws-diagnostic-group")?.textContent.includes("ausente")'),'shared semantic diagnostic');
  assert.equal(await evaluate('document.querySelector(".ws-diagnostic-group button").textContent.includes("Linha 1, coluna")'),true);await screenshot('room-diagnostics');
  await evaluate('document.querySelector(".ws-diagnostic-group button").click();true');
  await until(()=>evaluate('document.activeElement===document.querySelector(".cm-content")'),'diagnostic focuses editor');
  await click('Fechar diagnósticos');await source('exiba 1');await click('Abrir diagnósticos');
  assert.equal(await evaluate('document.querySelectorAll(".ws-diagnostic-group").length'),0);
  assert.equal(await evaluate('document.querySelector("#execution-panel").textContent.includes("O código foi editado")'),true);
  await escape();await evaluate('window.fetch=window.originalFetch;true');
  context=b;await evaluate('document.querySelector(".room-options").open=true;true');await click('Sair da sala');await until(()=>evaluate('!document.querySelector(".room-code")'),'left');
  context=a;await until(()=>evaluate('document.querySelector(".room-participants summary").textContent.includes("1 participantes")'),'participant removed');
  // Navigation unmounts the session and releases its WebSocket.
  await click('Caminho, voltar à página inicial');await until(()=>evaluate('Boolean(document.querySelector(".terminal-cursor"))'),'landing');
  const observer=await (await fetch('http://127.0.0.1:5173/api/rooms/join',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:'Observador de teste',accessCode:code})})).json();
  await until(async()=>{const r=await (await fetch('http://127.0.0.1:5173/api/rooms/'+observer.roomId,{headers:{Authorization:'Bearer '+observer.resumeToken}})).json();return r.participants.find(p=>p.name==='Pedro')?.connected===false;},'WebSocket closed after unmount');
  await fetch('http://127.0.0.1:5173/api/rooms/'+observer.roomId+'/leave',{method:'POST',headers:{Authorization:'Bearer '+observer.resumeToken}});
  console.log('PASS two isolated Firefox windows: create/join, local roles, participants, Yjs edits and offline merge, shared inputs/conflict, common execution/result/snapshot, reconnect, leave, navigation cleanup, 1280/768/390.');
  await send('session.end',{});
} finally {ws?.close();browser.kill();await browser.exited;await rm(profile,{recursive:true,force:true});}
