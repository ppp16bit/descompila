// Firefox/BiDi against Vite connected to a running Caminho API.
import {strict as assert} from 'node:assert';
import {mkdtemp,rm,writeFile,mkdir} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
const profile = await mkdtemp(join(tmpdir(), 'caminho-board-tools-'));
const baseURL=process.env.CAMINHO_BOARD_URL??'http://127.0.0.1:5190/workspace';
const browser = Bun.spawn(['firefox','--headless','--no-remote','--profile',profile,'--remote-debugging-port','0'], {stdout:'pipe',stderr:'pipe'});
let endpoint = '', logs = '', socket:WebSocket|undefined;
async function read(stream:ReadableStream<Uint8Array>) {
  for await (const bytes of stream) { logs += new TextDecoder().decode(bytes); endpoint ||= logs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0] ?? ''; }
}
void read(browser.stdout); void read(browser.stderr);
async function until(check:()=>unknown|Promise<unknown>, label:string) {
  const deadline=Date.now()+15000;
  while(!await check()) { if(Date.now()>deadline) throw Error(`Timeout: ${label}\n${logs}`); await Bun.sleep(20); }
}
try {
  await until(()=>endpoint,'Firefox'); socket=new WebSocket(endpoint+'/session');
  await until(()=>socket!.readyState===WebSocket.OPEN,'BiDi');
  let sequence=0;
  const pending=new Map<number,{resolve(value:any):void;reject(error:Error):void}>();
  socket.onmessage=event=>{
    const message=JSON.parse(String(event.data)),task=pending.get(message.id);if(!task)return;pending.delete(message.id);
    message.type==='error'?task.reject(Error(JSON.stringify(message))):task.resolve(message.result);
  };
  const send=(method:string,params:object):Promise<any>=>new Promise((resolve,reject)=>{
    const id=++sequence,timer=setTimeout(()=>{pending.delete(id);reject(Error(`${method} timeout`));},15000);
    pending.set(id,{resolve(value){clearTimeout(timer);resolve(value);},reject(error){clearTimeout(timer);reject(error);}});
    socket!.send(JSON.stringify({id,method,params}));
  });
  await send('session.new',{capabilities:{}});

 const {context}=await send('browsingContext.create',{type:'tab'});
 async function evaluate(expression:string){const r=await send('script.evaluate',{expression,target:{context},awaitPromise:true});if(r.type==='exception')throw Error(expression+"\n"+JSON.stringify(r));return r.result.value;}
 async function json(expression:string){return JSON.parse(await evaluate(`(async()=>JSON.stringify(await (${expression})))()`));}
 async function settled(){await until(()=>evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'),'animations');}
 async function click(label:string){await evaluate(`(()=>{const buttons=Array.from(document.querySelectorAll('button')).filter(el=>el.getClientRects().length);const b=buttons.find(el=>el.getAttribute('aria-label')===${JSON.stringify(label)})??buttons.find(el=>el.textContent.trim()===${JSON.stringify(label)});if(!b)throw Error('missing '+${JSON.stringify(label)});b.click();return true})()`);await settled();}
 async function stroke(x:number,y:number,dx:number,dy:number){await send('input.performActions',{context,actions:[{type:'pointer',id:'drawing',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:Math.round(x),y:Math.round(y)},{type:'pointerDown',button:0},{type:'pointerMove',x:Math.round(x+dx),y:Math.round(y+dy)},{type:'pointerUp',button:0}]}]});}
 await send('browsingContext.navigate',{context,url:baseURL,wait:'complete'});await until(()=>evaluate('Boolean(document.querySelector(".cm-content"))'),'main');await settled();
 await click('Sala');await click('Criar sala');
 await until(()=>evaluate('Boolean(document.querySelector("dialog[open] input[autocomplete=nickname]"))'),'room form');
 await evaluate(`(()=>{
  const dialog=document.querySelector('dialog[open]'),input=dialog.querySelector('input[autocomplete=nickname]');
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,'Teste da lousa');
  input.dispatchEvent(new Event('input',{bubbles:true}));return true;
 })()`);
 await evaluate('document.querySelector("dialog[open] button.room-primary").click();true');
 await until(()=>evaluate('Boolean(document.querySelector(".room-connection-dot[aria-label=Conectado]"))'),'room connected');
 await click('Lousa');
 await until(()=>evaluate('document.querySelector(".workspace-board .local-board")?.getBoundingClientRect().width>100'),'board');await settled();
 await mkdir('.taste-skill',{recursive:true});
 const report=[];
 for(const width of [1280,768,390]){
  await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await settled();await evaluate(`document.querySelector('.local-board').scrollIntoView({block:'center'});true`);await settled();
  const fit=await json(`(()=>{const b=document.querySelector('.local-board').getBoundingClientRect(),t=document.querySelector('.board-tools').getBoundingClientRect();return {x:b.x,y:b.y,width:b.width,height:b.height,toolbarFits:t.x>=b.x&&t.right<=b.right,pageFits:document.documentElement.scrollWidth<=innerWidth}})()`);
  assert.ok(fit.toolbarFits&&fit.pageFits,JSON.stringify({width,fit}));
  await click('Mais formas');
  assert.equal(await evaluate('Array.from(document.querySelectorAll(".board-shape-menu button")).filter(el=>el.getClientRects().length).length'),
    await evaluate('document.querySelector(".board-direct-arrow").getClientRects().length') ? 5 : 6);
  await click('Elipse / círculo');
  const surface=await json(`(()=>{const r=document.querySelector('.board-canvas').getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height}})()`);
  await stroke(surface.x+surface.width*.5,surface.y+surface.height*.45,60,45);await until(()=>evaluate('Boolean(document.querySelector(".board-canvas ellipse"))'),'ellipse renders');
  await click('Mais formas');await click('Triângulo');await stroke(surface.x+surface.width*.5,surface.y+surface.height*.6,70,50);await until(()=>evaluate('Boolean(document.querySelector(".board-canvas polygon"))'),'triangle renders');
  await click('Adicionar à lousa');assert.ok(await evaluate('Boolean(document.querySelector(".board-upload"))'));
  const pop=await json(`(()=>{const r=document.querySelector('.board-upload').getBoundingClientRect(),toolbar=document.querySelector('.board-tools').getBoundingClientRect();return {x:r.x,right:r.right,y:r.y,bottom:r.bottom,toolbarBottom:toolbar.bottom,position:getComputedStyle(document.querySelector('.board-upload')).position}})()`);assert.equal(pop.position,'absolute');assert.ok(pop.y>=pop.toolbarBottom,'attachment menu stays below the toolbar');assert.ok(pop.x>=0&&pop.right<=width&&pop.bottom<=900,JSON.stringify({width,pop}));
  const menuShot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});await writeFile(`.taste-skill/board-attachments-${width}.png`,Buffer.from(menuShot.data,'base64'));
  await evaluate(`(()=>{const input=document.querySelector('.board-link-form input');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,'https://example.org/atividade.pdf');input.dispatchEvent(new Event('input',{bubbles:true}));input.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
  await click('Adicionar link');assert.equal(await evaluate('document.querySelector(".board-attachment-card.is-link a")?.href'),'https://example.org/atividade.pdf');
  await click('Remover example.org');await click('Limpar lousa');report.push({viewportWidth:width,...fit,shapesAndLinks:true});
 }
 await click('Adicionar à lousa');
 await evaluate(`(()=>{window.boardRevoked=[];const revoke=URL.revokeObjectURL.bind(URL);URL.revokeObjectURL=url=>{window.boardRevoked.push(url);return revoke(url)};const transfer=new DataTransfer();transfer.items.add(new File(['%PDF-1.4'], 'aula.pdf',{type:'application/pdf'}));const input=document.querySelector('.board-file-input');input.files=transfer.files;input.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
 await until(()=>evaluate('Boolean(document.querySelector(".board-attachment-card.is-pdf"))'),'pdf');assert.ok(await evaluate('document.querySelector(".board-attachment-card a").href.startsWith("blob:")'));
 await click('Remover aula.pdf');assert.equal(await evaluate('window.boardRevoked.length'),1);
 await click('Adicionar à lousa');
 await evaluate(`(()=>{const transfer=new DataTransfer();transfer.items.add(new File(['%PDF-1.4'],'outro.pdf',{type:'application/pdf'}));const input=document.querySelector('.board-file-input');input.files=transfer.files;input.dispatchEvent(new Event('change',{bubbles:true}));return true})()`);
 await until(()=>evaluate('Boolean(document.querySelector(".board-attachment-card.is-pdf"))'),'second pdf');await click('Limpar lousa');await until(()=>evaluate('document.querySelectorAll(".board-attachment-card").length===0'),'clear attachments');assert.equal(await evaluate('window.boardRevoked.length'),2);
 await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});await settled();
 await click('Mais formas');await click('Linha');await click('Cor do desenho');await click('Cor Dourado');
 const surface=await json(`(()=>{const r=document.querySelector('.board-canvas').getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height}})()`);
 const y=surface.y+surface.height*.55;
 await stroke(surface.x+30,y,220,0);
 assert.equal(await evaluate('document.querySelector("[data-shape]").getAttribute("data-color")'),'#c9a554');
 if (!await evaluate('document.querySelector(".board-direct-arrow").getClientRects().length')) await click('Mais formas');
 await click('Seta');await click('Cor do desenho');await click('Cor Azul');await stroke(surface.x+40,y+45,150,0);
 assert.equal(await evaluate('document.querySelectorAll("[data-shape]")[0].getAttribute("data-color")'),'#c9a554','new color does not recolor previous objects');
 assert.equal(await evaluate('document.querySelectorAll("[data-shape]")[1].getAttribute("data-color")'),'#8ca5a3');
 assert.equal(await evaluate('document.querySelector("[data-shape] marker path").style.fill'),'rgb(140, 165, 163)');
 await click('Borracha');await stroke(surface.x+140,y-18,0,36);
 assert.equal(await evaluate('document.querySelectorAll(".board-canvas g[data-shape]").length'),2,'partial erasure retains the object and other drawing');
 assert.equal(await evaluate('Boolean(document.querySelector("[data-shape] mask"))'),true);
 // Rasterize the actual SVG mask: the middle is transparent while both ends remain drawn.
 const pixels=await json(`(async()=>{
  const source=document.querySelector('.board-canvas'),svg=source.cloneNode(true),box=source.viewBox.baseVal;
  const line=source.querySelector('.board-shape-ink > path');
  const length=line.getTotalLength();
  svg.querySelectorAll('.board-eraser-cursor,.board-selection-box').forEach(node=>node.remove());
  svg.setAttribute('xmlns','http://www.w3.org/2000/svg');
  svg.setAttribute('width',box.width);svg.setAttribute('height',box.height);
  svg.style.width=box.width+'px';svg.style.height=box.height+'px';
  const url=URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(svg)],{type:'image/svg+xml'}));
  try {
   const img=new Image();
   await new Promise((resolve,reject)=>{img.onload=resolve;img.onerror=reject;img.src=url});
   const canvas=document.createElement('canvas');
   canvas.width=Math.ceil(box.width);canvas.height=Math.ceil(box.height);
   const ctx=canvas.getContext('2d');ctx.drawImage(img,0,0,canvas.width,canvas.height);
   const sample=ratio=>{
    const point=line.getPointAtLength(length*ratio);
    const x=Math.round(point.x*canvas.width/box.width),y=Math.round(point.y*canvas.height/box.height);
    return ctx.getImageData(x,y-1,1,3).data.filter((_,i)=>i%4===3).some(a=>a>0);
   };
   return {left:sample(.15),middle:sample(.5),right:sample(.85)};
  } finally {URL.revokeObjectURL(url)}
 })()`);
 assert.deepEqual(pixels,{left:true,middle:false,right:true},'eraser removes only the crossed segment');
 await click('Selecionar');await send('input.performActions',{context,actions:[{type:'pointer',id:'select-shape',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:Math.round(surface.x+60),y:Math.round(y)},{type:'pointerDown',button:0},{type:'pointerUp',button:0}]}]});
 await click('Cor do desenho');await click('Cor Terracota');assert.equal(await evaluate('document.querySelector("[data-shape]").getAttribute("data-color")'),'#d38a7c','selected shape can be recolored');
 assert.equal(await evaluate('document.querySelectorAll("[data-shape]")[1].getAttribute("data-color")'),'#8ca5a3','unselected arrow retains its own color');
 await click('Texto');await click('Cor do desenho');await click('Cor Claro');const textSurface=await json(`(()=>{const r=document.querySelector('.board-canvas').getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height}})()`);await stroke(textSurface.x+60,textSurface.y+textSurface.height*.4,0,0);await until(()=>evaluate('Boolean(document.querySelector(".board-text-form input"))'),'text insertion form');
 await evaluate(`(()=>{const input=document.querySelector('.board-text-form input');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,'Texto colorido');input.dispatchEvent(new Event('input',{bubbles:true}));return true})()`);await click('Inserir texto');
 assert.equal(await evaluate('document.querySelector(".board-shape-ink text").style.fill'),'rgb(194, 194, 176)');
 await mkdir('.taste-skill',{recursive:true});const shot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});await writeFile('.taste-skill/board-tools.png',Buffer.from(shot.data,'base64'));
 console.log(JSON.stringify({passed:true,report,pdfURLRevoked:true,partialEraser:pixels,perObjectColors:true,toolbar:await json(`(()=>{const el=document.querySelector('.board-tools'),s=getComputedStyle(el);return {width:el.getBoundingClientRect().width,max:s.maxWidth,padding:s.padding,gap:s.gap,inner:el.clientWidth}})()`),tools:await json(`Array.from(document.querySelectorAll('.board-tools button'),el=>({label:el.ariaLabel,cls:el.className,w:el.getBoundingClientRect().width,min:getComputedStyle(el).minWidth,pad:getComputedStyle(el).padding}))`)}));
}finally{socket?.close();browser.kill();await browser.exited;await rm(profile,{recursive:true,force:true});}
