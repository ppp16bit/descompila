// Firefox/BiDi + Vite at :5190. Encodes real raster files in the browser;
// exercises the file input, FileReader and both actual image elements, without an API.
import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const fixtures = [
  { name:'tiny', width:16, height:16, type:'image/png' },
  { name:'square', width:512, height:512, type:'image/png' },
  { name:'large', width:4096, height:4096, type:'image/png' },
  { name:'landscape', width:1920, height:1080, type:'image/jpeg' },
  { name:'portrait', width:1080, height:1920, type:'image/jpeg' },
  { name:'panorama', width:4096, height:32, type:'image/png' },
  { name:'narrow', width:32, height:4096, type:'image/png' },
  { name:'transparent', width:800, height:800, type:'image/png', transparent:true },
  { name:'webp', width:800, height:1200, type:'image/webp' },
] as const;
const profile = await mkdtemp(join(tmpdir(), 'caminho-profile-photos-'));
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
  await send('script.addPreloadScript',{functionDeclaration:`()=>{
    window.photoNetwork={requests:0,sockets:0};
    window.fetch=()=>{window.photoNetwork.requests++;throw Error('Profile photos must not call the API')};
    const Original=window.WebSocket;window.WebSocket=class extends Original{constructor(...args){if(args[1]!=='vite-hmr'){window.photoNetwork.sockets++;throw Error('Profile photos must not open an application WebSocket')}super(...args)}};
  }`});
  const {context}=await send('browsingContext.create',{type:'tab'});
  async function evaluate(expression:string) {
    const result=await send('script.evaluate',{expression,target:{context},awaitPromise:true});
    if(result.type==='exception')throw Error(`${expression}\n${JSON.stringify(result)}`);return result.result.value;
  }
  async function json(expression:string){return JSON.parse(await evaluate(`(async()=>JSON.stringify(await (${expression})))()`));}
  async function settled(){await until(()=>evaluate('document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'),'animations');}
  async function click(selector:string){await evaluate(`document.querySelector(${JSON.stringify(selector)}).click();true`);await settled();}
  async function screenshot(name:string){const shot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});await writeFile(`.taste-skill/profile-photo-${name}.png`,Buffer.from(shot.data,'base64'));}
  async function geometry(){return json(`(()=>{
    const bounds=el=>{const r=el.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height,right:r.right,bottom:r.bottom}};
    const frame=selector=>{const el=document.querySelector(selector),img=el.querySelector('img'),css=getComputedStyle(el);return {box:bounds(el),inner:{x:el.getBoundingClientRect().x+el.clientLeft,y:el.getBoundingClientRect().y+el.clientTop,width:el.clientWidth,height:el.clientHeight},radius:css.borderRadius,overflow:css.overflow,image:img&&{box:bounds(img),width:img.naturalWidth,height:img.naturalHeight,fit:getComputedStyle(img).objectFit,position:getComputedStyle(img).objectPosition,radius:getComputedStyle(img).borderRadius}}};
    const dialog=document.querySelector('.profile-dialog');
    return {dialog:{...bounds(dialog),clientWidth:dialog.clientWidth,scrollWidth:dialog.scrollWidth},avatar:frame('.profile-avatar'),thumbnail:frame('.profile-trigger-avatar'),name:bounds(document.querySelector('.profile-identity h2')),stats:bounds(document.querySelector('.profile-stats')),samePhoto:document.querySelector('.profile-avatar img')?.src===document.querySelector('.profile-trigger-avatar img')?.src,pageFits:document.documentElement.scrollWidth<=innerWidth};
  })()`);}
  async function loadPhoto(fixture:typeof fixtures[number]) {
    const encoded=await json(`(async()=>{
      const fixture=${JSON.stringify(fixture)},canvas=document.createElement('canvas');canvas.width=fixture.width;canvas.height=fixture.height;
      const ctx=canvas.getContext('2d');
      // Asymmetric corners and a central cross make cover/centering visible.
      const inset=fixture.transparent?Math.min(canvas.width,canvas.height)/6:0;
      ctx.fillStyle='#c9a554';ctx.fillRect(inset,inset,canvas.width/2-inset,canvas.height/2-inset);
      ctx.fillStyle='#78824b';ctx.fillRect(canvas.width/2,inset,canvas.width/2-inset,canvas.height/2-inset);
      ctx.fillStyle='#c2c2b0';ctx.fillRect(inset,canvas.height/2,canvas.width/2-inset,canvas.height/2-inset);
      ctx.fillStyle='#66605c';ctx.fillRect(canvas.width/2,canvas.height/2,canvas.width/2-inset,canvas.height/2-inset);
      ctx.fillStyle='#222222';const line=Math.max(1,Math.min(canvas.width,canvas.height)/12);ctx.fillRect(canvas.width/2-line/2,inset,line,canvas.height-2*inset);ctx.fillRect(inset,canvas.height/2-line/2,canvas.width-2*inset,line);
      const blob=await new Promise(resolve=>canvas.toBlob(resolve,fixture.type,.9));canvas.width=canvas.height=1;
      if(!blob)throw Error('Image encoding failed');
      const file=new File([blob],fixture.name,{type:blob.type}),transfer=new DataTransfer(),input=document.querySelector('.profile-identity input[type=file]');transfer.items.add(file);input.files=transfer.files;input.dispatchEvent(new Event('change',{bubbles:true}));
      return {type:blob.type,bytes:blob.size};
    })()`);
    assert.equal(encoded.type,fixture.type,`${fixture.name}: encoder uses requested format`);
    assert.ok(encoded.bytes>0&&encoded.bytes<=2*1024*1024,`${fixture.name}: actual file fits the existing quota`);
    await until(()=>evaluate(`(()=>{const images=[document.querySelector('.profile-avatar img'),document.querySelector('.profile-trigger-avatar img')];return images.every(img=>img?.complete&&img.naturalWidth===${fixture.width}&&img.naturalHeight===${fixture.height})})()`),`${fixture.name}: both real images decoded`);
    await settled();return encoded;
  }
  await mkdir('.taste-skill',{recursive:true});
  await send('browsingContext.navigate',{context,url:(process.env.CAMINHO_BROWSER_BASE??'http://127.0.0.1:5190')+'/workspace',wait:'complete'});
  await until(()=>evaluate('Boolean(document.querySelector(".profile-trigger"))'),'workspace');
  await evaluate(`(()=>{const editor=document.querySelector('.cm-content');editor.focus();window.getSelection().selectAllChildren(editor);document.execCommand('insertText',false,'# Foto preserva o editor\\nescreva "rascunho"');return true})()`);
  const source=await evaluate('document.querySelector(".cm-content").innerText');
  await click('.profile-trigger');
  const failures:string[]=[],report:object[]=[];
  for(const width of [1280,768,390]) {
    await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await settled();
    const baseline=await geometry();
    for(const fixture of fixtures) {
      const encoded=await loadPhoto(fixture),state=await geometry(),label=`${fixture.name} ${fixture.width}×${fixture.height} at ${width}px`;
      try {
        assert.ok(state.pageFits&&state.dialog.scrollWidth<=state.dialog.clientWidth,`${label}: no horizontal overflow`);
        assert.ok(state.dialog.x>=0&&state.dialog.right<=width&&state.dialog.y>=0&&state.dialog.bottom<=900,`${label}: dialog stays in viewport`);
        for(const [key,size] of [['avatar',96],['thumbnail',40]] as const) {
          const frame=state[key];
          assert.equal(frame.box.width,size,`${label}: ${key} frame width`);assert.equal(frame.box.height,size,`${label}: ${key} frame height`);
          assert.equal(frame.radius,'50%',`${label}: circular frame`);assert.equal(frame.image.fit,'cover',`${label}: cover without stretching`);assert.equal(frame.image.position,'50% 50%',`${label}: centered crop`);
          for(const dimension of ['x','y','width','height'])assert.ok(Math.abs(frame.image.box[dimension]-frame.inner[dimension])<=1,`${label}: ${key} image ${dimension} fits its circular frame (${JSON.stringify(frame)})`);
        }
        assert.equal(state.avatar.image.radius,'50%',`${label}: dialog image clipped to a circle`);
        assert.equal(state.thumbnail.overflow,'hidden',`${label}: thumbnail clips outside the circle`);
        assert.ok(state.samePhoto,`${label}: same image in dialog and navigation`);
        for(const region of ['dialog','name','stats'])for(const dimension of ['x','y','width','height'])assert.ok(Math.abs(state[region][dimension]-baseline[region][dimension])<=1,`${label}: ${region} ${dimension} unchanged after image load`);
        assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),source,`${label}: editor untouched`);
        assert.equal(await evaluate('Boolean(document.querySelector(".profile-photo-error"))'),false,`${label}: valid file accepted`);
        report.push({viewport:width,fixture:fixture.name,width:fixture.width,height:fixture.height,...encoded,result:'pass'});
      } catch(error) {
        failures.push(String(error));report.push({viewport:width,fixture:fixture.name,...encoded,result:'fail'});
        await screenshot(`failure-${fixture.name}-${width}`);
      }
      if(['large','panorama','narrow','transparent'].includes(fixture.name))await screenshot(`${fixture.name}-${width}`);
    }
    await click('.profile-close');await click('.rail-toggle');
    assert.equal(await evaluate('Boolean(document.querySelector(".profile-dialog"))'),false,'profile is closed while expanding the navigation');
    await click('.profile-trigger');
    const reopened=await geometry();
    assert.equal(reopened.avatar.image.width,800,'photo survives close, expansion and reopen');
    assert.equal(reopened.avatar.image.height,1200);
    assert.equal(reopened.thumbnail.box.width,40,'expanded navigation preserves avatar size');
    assert.equal(reopened.thumbnail.box.height,40);
    await screenshot(`expanded-${width}`);
    await click('.profile-close');await click('.rail-toggle');await click('.profile-trigger');
  }
  for(const viewport of [{width:320,height:640},{width:390,height:420},{width:768,height:390}]) {
    await send('browsingContext.setViewport',{context,viewport,devicePixelRatio:1});await settled();
    await click('.profile-edit');
    const form=await json(`(()=>{const d=document.querySelector('.profile-dialog'),r=d.getBoundingClientRect(),name=d.querySelector('input[autocomplete=nickname]').getBoundingClientRect(),role=d.querySelector('select').getBoundingClientRect();return {left:r.left,right:r.right,top:r.top,bottom:r.bottom,client:d.clientWidth,scroll:d.scrollWidth,name:{width:name.width,bottom:name.bottom},role:{top:role.top}}})()`);
    assert.ok(form.left>=0&&form.right<=viewport.width&&form.top>=0&&form.bottom<=viewport.height,'profile fits a narrow or short viewport');
    assert.equal(form.client,form.scroll,'editing has no horizontal overflow');
    if(viewport.width===320) {
      assert.ok(form.name.width>=230,'name remains readable at 320px');
      assert.ok(form.role.top>form.name.bottom,'identification moves below the name on a narrow phone');
    }
    await evaluate(`(()=>{const fields=[['input[autocomplete=nickname]','${'W'.repeat(100)}'],['textarea','${'D'.repeat(280)}']];for(const [selector,value] of fields){const field=document.querySelector('.profile-dialog '+selector);Object.getOwnPropertyDescriptor(field.tagName==='TEXTAREA'?HTMLTextAreaElement.prototype:HTMLInputElement.prototype,'value').set.call(field,value);field.dispatchEvent(new Event('input',{bubbles:true}));}return true})()`);
    await evaluate('document.querySelector(".profile-form-actions button[type=submit]").scrollIntoView({block:"center"});true');
    assert.equal(await evaluate('(()=>{const r=document.querySelector(".profile-form-actions button[type=submit]").getBoundingClientRect();return r.top>=0&&r.bottom<=innerHeight})()'),true,'save remains reachable with a short viewport');
    await click('.profile-form-actions button[type=submit]');
    await until(()=>evaluate('!document.querySelector(".profile-edit-form")'),'profile saved');
    const saved=await geometry();assert.ok(saved.dialog.scrollWidth<=saved.dialog.clientWidth,'long name and description wrap inside profile');
    assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),source,'responsive profile editing preserves source');
    await screenshot(`responsive-${viewport.width}x${viewport.height}`);
  }
  assert.deepEqual(await json('window.photoNetwork'),{requests:0,sockets:0},'photos are never sent to API or WebSocket');
  await writeFile('.taste-skill/profile-photo-results.json',JSON.stringify({report,failures},null,2)+'\n');
  assert.deepEqual(failures,[],'all resolutions preserve image frames and profile geometry');
  console.log(`PASS profile photos: ${report.length} uploads, PNG/JPEG/WebP, transparent, 16px–4096px, square/portrait/landscape/extreme ratios, 1280/768/390px, navigation collapsed/expanded, close/reopen; editing at 320×640/390×420/768×390, long names/descriptions and reachable save; no API or application WebSocket.`);
  await send('session.end',{});
} finally {
  socket?.close();browser.kill();await browser.exited;await rm(profile,{recursive:true,force:true});
}
