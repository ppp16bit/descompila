// Firefox/BiDi layout regression. Start Vite at :5190; API fixtures keep this proof independent of a backend.
import { strict as assert } from 'node:assert';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { challengeFixturePreload, challengeFixtureTitles, challengeFixtures } from './challenge-fixtures';
import { initialSource } from '../src/features/experience-preview/model';

const profile = await mkdtemp(join(tmpdir(), 'caminho-workspace-layout-'));
const reducedMotion = Bun.argv.includes('--reduced-motion');
if (reducedMotion) await writeFile(join(profile, 'user.js'), 'user_pref("ui.prefersReducedMotion", 1);\n');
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
  const end = Date.now() + 15000;
  while (!await check()) {
    if (Date.now() > end) throw Error(`Timeout: ${label}\n${logs}`);
    await Bun.sleep(20);
  }
}

let socket: WebSocket | undefined;
try {
  await until(() => endpoint, 'Firefox');
  socket = new WebSocket(endpoint + '/session');
  await until(() => socket!.readyState === WebSocket.OPEN, 'BiDi');
  let sequence = 0;
  const pending = new Map<number, { resolve(value: any): void; reject(error: Error): void }>();
  socket.onmessage = event => {
    const message = JSON.parse(String(event.data)), task = pending.get(message.id);
    if (!task) return;
    pending.delete(message.id);
    if (message.type === 'error') task.reject(Error(JSON.stringify(message))); else task.resolve(message.result);
  };
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => {
    const id = ++sequence;
    const timer = setTimeout(() => { pending.delete(id); reject(Error(`${method} timeout`)); }, 15000);
    pending.set(id, { resolve(value) { clearTimeout(timer); resolve(value); }, reject(error) { clearTimeout(timer); reject(error); } });
    socket!.send(JSON.stringify({ id, method, params }));
  });
  await send('session.new', { capabilities: {} });
  await send('script.addPreloadScript', { functionDeclaration: `()=>{
    window.previewNetwork={fetches:0,unexpectedFetches:0,sockets:0};
    window.layoutInteracted=false;window.initialLayoutMotion=false;
    new MutationObserver(records=>{
      if(!window.layoutInteracted&&records.some(record=>record.target.dataset?.layoutAnimating==='true'))window.initialLayoutMotion=true;
    }).observe(document,{subtree:true,attributes:true,attributeFilter:['data-layout-animating']});
    // Hold frames only in the explicit interruption regression, so it does not depend on machine speed.
    const raf=window.requestAnimationFrame.bind(window),cancel=window.cancelAnimationFrame.bind(window),held=new Map();let frameId=0;
    window.requestAnimationFrame=callback=>{if(!window.holdLayoutFrames)return raf(callback);const id=--frameId;held.set(id,callback);return id};
    window.cancelAnimationFrame=id=>{if(id<0)held.delete(id);else cancel(id)};
    window.releaseLayoutFrames=()=>{window.holdLayoutFrames=false;const callbacks=Array.from(held.values());held.clear();callbacks.forEach(callback=>raf(callback))};
    window.workspaceMotion=[];
    document.addEventListener('transitionrun',event=>{
      if(event.target.closest?.('.workspace-personalizable') && ['left','top','width','height','flex-basis','margin-left'].includes(event.propertyName))
        window.workspaceMotion.push({target:event.target.className,property:event.propertyName});
    });
    ${challengeFixturePreload()}
    const OriginalSocket=window.WebSocket;window.WebSocket=class extends OriginalSocket{constructor(...args){super(...args);if(args[1]!=='vite-hmr')window.previewNetwork.sockets++}};
  }` });
  const { context } = await send('browsingContext.create', { type: 'tab' });
  async function evaluate(expression: string) {
    const result = await send('script.evaluate', { expression, target: { context }, awaitPromise: true });
    if (result.type === 'exception') throw Error(`${expression}\n${JSON.stringify(result)}`);
    return result.result.value;
  }
  async function json(expression: string) { return JSON.parse(await evaluate(`JSON.stringify(${expression})`)); }
  async function settled() {
    await until(() => evaluate('document.querySelector(".learn-layout")?.dataset.layoutAnimating!=="true"&&document.getAnimations().every(a=>a.effect?.getTiming().iterations===Infinity||a.playState!=="running")'), 'layout transitions');
  }
  async function click(label: string, selector = 'document') {
    const controls = `Array.from((${selector})?.querySelectorAll('button,a')??[])`;
    const find = `(${controls}.find(el=>el.getAttribute('aria-label')===${JSON.stringify(label)}||el.getAttribute('aria-label')?.startsWith(${JSON.stringify(label + ', nível ')}))??${controls}.find(el=>el.textContent.trim()===${JSON.stringify(label)}))`;
    await until(() => evaluate(`Boolean(${find})`), `control ${label}`);
    await evaluate(`(${find}).click();true`);
    await settled();
  }
  async function key(value: string) {
    await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [{ type: 'keyDown', value }, { type: 'keyUp', value }] }] });
    await settled();
  }
  async function preset(label: string) {
    if (!await evaluate('Boolean(document.querySelector(".workspace-layout-options"))')) await click('Layout');
    await click(label, 'document.querySelector(".workspace-layout-options")');
  }
  async function rect(selector: string) {
    return json(`(()=>{const r=document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height,right:r.right,bottom:r.bottom}})()`);
  }
  async function dragDivider(label: string, dx: number, dy: number) {
    const selector = `[role="separator"][aria-label="${label}"]`, bounds = await rect(selector);
    const x = Math.round(bounds.x + bounds.width / 2), y = Math.round(bounds.y + bounds.height / 2);
    await send('input.performActions', { context, actions: [{ type: 'pointer', id: 'mouse', parameters: { pointerType: 'mouse' }, actions: [
      { type: 'pointerMove', x, y }, { type: 'pointerDown', button: 0 }, { type: 'pointerMove', x: x + dx, y: y + dy }, { type: 'pointerUp', button: 0 },
    ] }] });
    await settled();
  }
  async function profileNavigationLabel() {
    const profile=await json(`(()=>{const rail=document.querySelector('.learn-rail').getBoundingClientRect(),button=document.querySelector('.profile-trigger'),label=button.querySelector('.profile-trigger-label'),r=label.getBoundingClientRect(),css=getComputedStyle(label);return {same:button===window.originalProfileTrigger,text:label.textContent.trim(),collapsed:document.querySelector('.workspace-personalizable').classList.contains('rail-collapsed'),opacity:css.opacity,visibility:css.visibility,inside:r.left>=rail.left&&r.right<=rail.right}})()`);
    assert.equal(profile.same,true,'expanding navigation keeps the same profile button');
    assert.equal(profile.text,'Perfil');
    if(profile.collapsed)assert.ok(profile.opacity==='0'||profile.visibility==='hidden','collapsed profile label does not remain visually exposed');
    else { assert.equal(profile.opacity,'1','expanded profile label is visible');assert.equal(profile.visibility,'visible');assert.equal(profile.inside,true,'expanded profile label stays inside navigation'); }
  }
  async function animateRail(label: string) {
    const samples = JSON.parse(await evaluate(`new Promise(resolve=>{
      const rail=document.querySelector('.learn-rail'),main=document.querySelector('.learn-main');
      const divider=rail.querySelector('[role=separator]'),button=rail.querySelector('.rail-toggle');
      const started=performance.now(),samples=[];
      // ResizeObserver runs after layout and before paint. Sampling inside rAF instead
      // would read the new CSS rail width before observers can update the panes.
      function sample(){
        const r=rail.getBoundingClientRect(),d=divider.getBoundingClientRect();
        const canvas=document.querySelector('.learn-layout'),c=canvas.getBoundingClientRect(),editor=document.querySelector('.learn-editor-bar').getBoundingClientRect();
        const extent=Math.max(...Array.from(document.querySelectorAll('.learn-editor-bar,.learn-context.is-open,.bottom-console.is-open,.workspace-tests:not([hidden]),.workspace-board:not([hidden]),.workspace-chat:not([hidden])')).map(el=>el.getBoundingClientRect().right));
        const running=rail.getAnimations().some(a=>a.playState==='running'&&a.transitionProperty==='width');
        samples.push({width:r.width,editorWidth:editor.width,header:editor.height,canvasHeight:canvas.clientHeight,extentError:Math.abs(extent-(c.left+canvas.clientLeft+canvas.clientWidth)),
          misaligned:Math.abs((d.left+d.right)/2-r.right),margin:parseFloat(getComputedStyle(main).marginLeft),running,layoutAnimating:canvas.dataset.layoutAnimating});
      }
      const observer=new ResizeObserver(sample);observer.observe(document.querySelector('.learn-layout'));
      let stable=0;
      button.click();
      function frame(){
        const target=parseFloat(document.querySelector('.workspace-personalizable').style.getPropertyValue('--workspace-rail-width'));
        const running=rail.getAnimations().some(a=>a.playState==='running'&&a.transitionProperty==='width');
        stable=!running&&Math.abs(rail.getBoundingClientRect().width-target)<1?stable+1:0;
        if(stable>=2&&samples.length){observer.disconnect();resolve(JSON.stringify({samples,timeout:false}));}
        else if(performance.now()-started>2000){observer.disconnect();resolve(JSON.stringify({samples,timeout:true}));}
        else requestAnimationFrame(frame);
      }
      requestAnimationFrame(frame);
    })`));
    assert.equal(samples.timeout, false, `${label}: rail reaches its target`);
    assert.equal(samples.samples.some((sample: any) => sample.running), !reducedMotion, `${label}: rail respects motion preference`);
    assert.ok(samples.samples.every((sample: any) => sample.layoutAnimating!=='true'), `${label}: measurement does not start another layout animation`);
    const compactNavigation = await evaluate('innerWidth<=700');
    assert.ok(samples.samples.every((sample: any) => sample.misaligned <= 1.1 && sample.margin === (compactNavigation ? 56 : 0)), `${label}: separator follows the rail and the editor reserves only the compact navigation width`);
    if (compactNavigation) assert.ok(samples.samples.every((sample: any) => Math.abs(sample.editorWidth - samples.samples[0].editorWidth)<=1.1), `${label}: compact navigation overlays the editor without resizing it`);
    assert.ok(samples.samples.every((sample: any) => sample.extentError <= 1.1), `${label}: pane edges follow the canvas on every frame; errors=${samples.samples.map((sample: any)=>sample.extentError.toFixed(1)).join(',')}`);
    for(let index=1;index<samples.samples.length;index++) {
      const before=samples.samples[index-1],current=samples.samples[index];
      if(current.width>before.width+.1) assert.ok(current.editorWidth<=before.editorWidth+1.1, `${label}: expanding navigation must not suddenly widen the editor`);
      if(current.width<before.width-.1) assert.ok(current.editorWidth>=before.editorWidth-1.1, `${label}: collapsing navigation must not suddenly narrow the editor`);
      assert.equal(current.canvasHeight,before.canvasHeight, `${label}: no transient scrollbar changes the canvas height`);
      assert.ok(Math.abs(current.header-before.header)<=2*Math.abs(current.width-before.width)+1.1, `${label}: editor header does not jump at a width breakpoint`);
    }
    await settled();
    await profileNavigationLabel();
  }
  async function dividerKey(label: string, value: string) {
    await evaluate(`document.querySelector(${JSON.stringify(`[role="separator"][aria-label="${label}"]`)}).focus();true`);
    await key(value);
  }
  async function fill(selector: string, value: string) {
    await evaluate(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(e,${JSON.stringify(value)});e.dispatchEvent(new Event('input',{bubbles:true}));return true})()`);
  }
  async function source(value: string) {
    await evaluate(`(()=>{const e=document.querySelector('.cm-content');e.focus();window.getSelection().selectAllChildren(e);document.execCommand('insertText',false,${JSON.stringify(value)});return true})()`);
  }
  async function editorText() {
    return evaluate(`Array.from(document.querySelectorAll('.cm-content > .cm-line'),line=>{const copy=line.cloneNode(true);copy.querySelectorAll('.cm-placeholder').forEach(node=>node.remove());return copy.textContent}).join('\\n')`);
  }
  async function movePanel(panel: string, edge: string, target: string) {
    await click('Layout');
    await evaluate(`(()=>{const fields=document.querySelectorAll('.workspace-layout-options select');${[panel, edge, target].map((value, index) => `Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set.call(fields[${index}],${JSON.stringify(value)});fields[${index}].dispatchEvent(new Event('change',{bubbles:true}));`).join('')}return true})()`);
    await click('Mover painel', 'document.querySelector(".workspace-layout-options")');
  }
  async function setPane(label: string, open: boolean) {
    await click('Layout');
    await evaluate(`(()=>{const label=Array.from(document.querySelectorAll('.workspace-layout-options fieldset label')).find(el=>el.textContent.trim()===${JSON.stringify(label)});const field=label?.querySelector('input[type=checkbox]');if(!field)throw Error('Missing panel checkbox');if(field.checked!==${open})field.click();return true})()`);
    await settled(); await key('\uE00C');
  }
  async function checkDockedBounds(label: string) {
    const bounds = await json(`(()=>{
      const canvas=document.querySelector('.learn-layout'),c=canvas.getBoundingClientRect(),header=document.querySelector('.learn-editor-bar').getBoundingClientRect(),footer=document.querySelector('.learn-stage-footer').getBoundingClientRect();
      const origin={x:c.left+canvas.clientLeft-canvas.scrollLeft,y:c.top+canvas.clientTop-canvas.scrollTop};
      const panes=[{name:'editor',x:header.x,y:header.y,width:header.width,height:footer.bottom-header.top}];
      for(const selector of ['.workspace-board','.workspace-chat','.bottom-console','.learn-context','.workspace-tests','.learn-diagnostics']){
        const el=document.querySelector(selector),r=el?.getBoundingClientRect();if(r&&r.width>0&&r.height>0&&getComputedStyle(el).visibility!=='hidden')panes.push({name:selector,x:r.x,y:r.y,width:r.width,height:r.height});
      }
      return {outside:panes.filter(r=>r.x<origin.x-1.1||r.x+r.width>origin.x+canvas.clientWidth+1.1||r.y<origin.y-1.1||r.y+r.height>origin.y+canvas.scrollHeight+1.1).map(r=>r.name),
        overlaps:panes.flatMap((a,i)=>panes.slice(i+1).filter(b=>Math.min(a.x+a.width,b.x+b.width)-Math.max(a.x,b.x)>1.1&&Math.min(a.y+a.height,b.y+b.height)-Math.max(a.y,b.y)>1.1).map(b=>[a.name,b.name]))};
    })()`);
    assert.deepEqual(bounds.outside, [], `${label}: docked panes stay inside the canvas, including its scrollable height`);
    assert.deepEqual(bounds.overlaps, [], `${label}: pane rectangles do not overlap`);
  }
  async function preserved(code: string, draft: string) {
    assert.equal(await evaluate('document.querySelector(".cm-content")===window.originalWorkspaceEditor'), true, 'layout must retain the CodeMirror DOM');
    assert.equal(await evaluate('document.querySelector(".cm-content").innerText'), code);
    assert.equal(await evaluate('document.querySelector(".workspace-tests .custom-test textarea").value'), draft);
    assert.equal(await evaluate('document.querySelector(".console-output").textContent'), '15\n');
  }

  await send('browsingContext.setViewport', { context, viewport: { width: 1280, height: 900 }, devicePixelRatio: 1 });
  await send('browsingContext.navigate', { context, url: 'http://127.0.0.1:5190/workspace', wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".workspace-personalizable .cm-content"))'), 'customizable editor');
  await settled();
  assert.equal(await evaluate('matchMedia("(prefers-reduced-motion: reduce)").matches'), reducedMotion);
  assert.equal(await evaluate('document.querySelector(".learn-rail nav [aria-current=page]").getAttribute("aria-label")'), 'Espaço livre', 'the workspace starts in the free editor instead of challenges');
  assert.equal(await evaluate('document.querySelector(".learn-context")?.classList.contains("is-open") ?? false'), false, 'no statement panel occupies the initial workspace');
  assert.equal(await evaluate('(()=>{const canvas=document.querySelector(".learn-layout"),editor=document.querySelector(".learn-editor-bar").getBoundingClientRect();return Math.abs(editor.width-canvas.clientWidth)<=1.1})()'), true, 'the initial editor occupies the available canvas width');
  assert.equal(await editorText(), initialSource, 'the first editor document is empty; the welcome is a separate visual hint');
  assert.equal(await evaluate('document.querySelector(".cm-placeholder").textContent'), '# Bem-vindo! <3');
  assert.equal(await evaluate('document.querySelector(".cm-placeholder").getAttribute("aria-hidden")'), 'true', 'decorative welcome is ignored by assistive technology');
  assert.equal(await evaluate('document.querySelector(".cm-placeholder").contentEditable'), 'false', 'the welcome widget is not editable code');
  assert.notEqual(await evaluate('getComputedStyle(document.querySelector(".cm-placeholder")).display'), 'none', 'welcome is visible before the editor receives focus');
  await mkdir('.taste-skill', { recursive: true });
  const emptyHintShot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
  await writeFile('.taste-skill/workspace-empty-hint.png',Buffer.from(emptyHintShot.data,'base64'));
  assert.equal(await evaluate('Boolean(document.querySelector(".learn-rail .workspace-layout-menu > button[aria-label=Layout]"))'), true, 'Layout belongs to the navigation');
  assert.equal(await evaluate('Boolean(document.querySelector(".learn-editor-bar .workspace-layout-menu"))'), false, 'Layout no longer takes space from the editor header');
  assert.equal(await evaluate('document.querySelector(".rail-home").getAttribute("href")'), '/', 'Home returns to the existing landing page');
  assert.equal(await evaluate(`(()=>{const home=document.querySelector('.rail-home'),layout=document.querySelector('.rail-layout-trigger'),profile=document.querySelector('.profile-trigger');return home.getBoundingClientRect().bottom<=layout.getBoundingClientRect().top&&layout.getBoundingClientRect().bottom<=profile.getBoundingClientRect().top&&Boolean(layout.querySelector('svg'));})()`), true, 'Home, Layout icon and Profile follow that order at the bottom of the rail');
  const transparent = ['transparent', 'rgba(0, 0, 0, 0)'];
  assert.ok(transparent.includes(await evaluate('getComputedStyle(document.querySelector(".cm-activeLine")).backgroundColor')), 'the unfocused editor has no active-line background');
  assert.ok(transparent.includes(await evaluate('getComputedStyle(document.querySelector(".cm-activeLineGutter")).backgroundColor')), 'the unfocused line number has no active background');
  await evaluate('document.querySelector(".cm-content").focus();true');
  await until(() => evaluate('document.querySelector(".cm-editor").classList.contains("cm-focused")'), 'editor focus');
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".cm-placeholder")).display'), 'none', 'focusing the empty editor clears its visual welcome');
  assert.equal(await editorText(), '', 'clicking to write does not insert or delete welcome text in the document');
  const focusedEmptyShot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
  await writeFile('.taste-skill/workspace-empty-focused.png',Buffer.from(focusedEmptyShot.data,'base64'));
  await key('\uE017');
  assert.equal(await editorText(), '', 'Delete cannot delete the decorative welcome into the code');
  await source('escreva 15');
  await until(() => evaluate('!document.querySelector(".cm-placeholder")'), 'writing replaces only the visual hint');
  assert.equal(await editorText(), 'escreva 15', 'typing starts with a genuinely empty document');
  await send('input.performActions', { context, actions: [{ type: 'key', id: 'keyboard', actions: [
    { type: 'keyDown', value: '\uE009' }, { type: 'keyDown', value: 'z' }, { type: 'keyUp', value: 'z' }, { type: 'keyUp', value: '\uE009' },
  ] }] });
  await until(() => evaluate('Boolean(document.querySelector(".cm-placeholder"))'), 'undo returns to the empty document');
  assert.equal(await editorText(), '', 'undo does not restore decorative text as editable content');
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".cm-placeholder")).display'), 'none', 'empty editor remains blank while focused after undo');
  await evaluate('document.querySelector(".rail-layout-trigger").focus();true');
  await until(() => evaluate('getComputedStyle(document.querySelector(".cm-placeholder")).display!=="none"'), 'empty-editor welcome returns on blur');
  const activeLineSource='escreva 1\nescreva 2';
  await source(activeLineSource); await key('\uE013');
  await until(() => evaluate('document.querySelector(".cm-activeLineGutter").textContent==="1"'), 'first explicit code line becomes active');
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".cm-activeLine")).backgroundColor'), 'rgb(28, 28, 28)', 'the focused active line has the dark stripe shown in the reference');
  assert.ok(transparent.includes(await evaluate('getComputedStyle(document.querySelector(".cm-activeLineGutter")).backgroundColor')), 'the gutter keeps its neutral background instead of extending an olive stripe');
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".cm-activeLineGutter")).color'), 'rgb(156, 168, 110)', 'the current line number remains the discrete olive accent');
  await key('\uE015');
  await until(() => evaluate('document.querySelector(".cm-activeLineGutter").textContent==="2"'), 'second line becomes active');
  assert.equal(await evaluate('document.querySelectorAll(".cm-line.cm-activeLine").length'), 1, 'moving the caret does not leave active-line details behind');
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".cm-activeLine")).backgroundColor'), 'rgb(28, 28, 28)', 'the dark stripe follows the caret to the second line');
  assert.ok(transparent.includes(await evaluate('getComputedStyle(document.querySelector(".cm-line")).backgroundColor')), 'the previous line is no longer highlighted');
  assert.equal(await editorText(), activeLineSource, 'moving focus and the caret does not change the written code');
  await source('');
  await evaluate('document.querySelector(".rail-layout-trigger").focus();true');
  await until(() => evaluate('!document.querySelector(".cm-editor").classList.contains("cm-focused")'), 'editor blur');
  assert.ok(transparent.includes(await evaluate('getComputedStyle(document.querySelector(".cm-activeLine")).backgroundColor')), 'opening other controls removes editor-only active-line details');
  await evaluate('window.originalWorkspaceEditor=document.querySelector(".cm-content");true');
  assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.layout'), 'default');
  assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'), 'true');
  assert.equal(await evaluate('document.querySelectorAll(".profile-trigger").length'), 1);
  assert.equal(await evaluate('Boolean(document.querySelector(".learn-rail .rail-profile .profile-trigger"))'), true, 'profile entry belongs to navigation');
  await evaluate('window.originalProfileTrigger=document.querySelector(".profile-trigger");true');
  await profileNavigationLabel();
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".profile-trigger-avatar")).borderRadius'), '50%');
  const workspaceText=await evaluate('document.querySelector(".workspace-personalizable").textContent');
  assert.equal(await evaluate('Boolean(document.querySelector(".editor-bottomline"))'),false,'idle editor has no decorative status bar');
  for(const removed of ['Código em português','Antes de escrever','Escreva. Execute. Entenda.'])assert.equal(workspaceText.includes(removed),false,`${removed} is absent from the workspace`);
  assert.equal(await evaluate('window.previewNetwork.fetches'),0,'workspace does not request challenges until the catalog opens');
  assert.equal(await evaluate('document.querySelectorAll(".learn-context h1").length'),0,'no fixture challenge is initially selected');
  await click('Perfil');
  assert.equal(await evaluate('document.querySelector(".profile-dialog").open'), true, 'profile opens as a modal outside navigation geometry');
  assert.equal(await evaluate('document.querySelector(".profile-trigger").getAttribute("aria-expanded")'), 'true');
  await click('Fechar perfil');
  assert.equal(await evaluate('document.activeElement===document.querySelector(".profile-trigger")'), true, 'closing profile restores its trigger focus');
  assert.equal(await evaluate('window.initialLayoutMotion'), false, 'initial measurement does not animate from zero');
  await evaluate('window.layoutInteracted=true;true');
  // CSS must not interpolate pieces independently; deliberate motion is coordinated by one frame.
  const motionFailures: string[] = [];
  const check = (condition: boolean, message: string) => { if (!condition) motionFailures.push(message); };
  check(await evaluate(`Array.from(document.querySelectorAll('.learn-editor-bar,.learn-editor-body,.learn-stage-footer,.bottom-console,.learn-context')).every(el=>{
    const css=getComputedStyle(el); return css.transitionDuration.split(',').every(value=>parseFloat(value)===0);
  })`), 'panel pieces must not have competing CSS geometry transitions');
  check(await evaluate('document.querySelector(".learn-brand").textContent.trim()===".cam"'), 'expanded brand should contain only .cam');
  await preset('Editor em foco');
  await animateRail('expansion');
  check(await evaluate('document.querySelector(".learn-layout").dataset.focus==="true"'), 'rail expansion exited editor focus');
  const expandedRail = (await rect('.learn-rail')).width;
  await preset('Testes');
  check(Math.abs((await rect('.learn-rail')).width - expandedRail) < 1, 'preset changed navigation width');
  await preset('Padrão');
  check(Math.abs((await rect('.learn-rail')).width - expandedRail) < 1, 'default preset unexpectedly collapsed navigation');
  await click('Layout'); await click('Restaurar layout padrão', 'document.querySelector(".workspace-layout-options")');
  check(Math.round((await rect('.learn-rail')).width) === 56, 'explicit reset should collapse navigation');
  assert.deepEqual(motionFailures, [], 'workspace motion and rail regressions');
  // Record a complete opening, including every intermediate divider and editor edge.
  const opening = JSON.parse(await evaluate(`new Promise(resolve=>{
    const canvas=document.querySelector('.learn-layout');
    const button=Array.from(document.querySelectorAll('.learn-stage-footer button')).find(el=>el.textContent.includes('Abrir console'));
    const samples=[],started=performance.now();button.click();
    function frame(){
      const panel=document.querySelector('.bottom-console').getBoundingClientRect();
      const header=document.querySelector('.learn-editor-bar').getBoundingClientRect();
      const body=document.querySelector('.learn-editor-body').getBoundingClientRect();
      const footer=document.querySelector('.learn-stage-footer').getBoundingClientRect();
      const divider=document.querySelector('[data-layout-divider="editor-height"]')?.getBoundingClientRect();
      const active=canvas.dataset.layoutAnimating==='true';
      samples.push({active,height:panel.height,opacity:parseFloat(getComputedStyle(document.querySelector('.bottom-console')).opacity),
        joins:Math.max(Math.abs(header.bottom-body.top),Math.abs(body.bottom-footer.top)),
        gap:panel.height>0&&divider?Math.max(Math.abs(divider.top-footer.bottom),Math.abs(divider.bottom-panel.top)):0});
      if(samples.length>=3&&!active)resolve(JSON.stringify({samples,timeout:false}));
      else if(performance.now()-started>2000)resolve(JSON.stringify({samples,timeout:true}));
      else requestAnimationFrame(frame);
    }requestAnimationFrame(frame);
  })`));
  assert.equal(opening.timeout, false, 'console animation finishes');
  assert.equal(opening.samples.some((sample: any) => sample.active), !reducedMotion, 'console opens with coordinated motion unless reduced');
  assert.ok(opening.samples.every((sample: any) => sample.joins < 1.1 && sample.gap < 1.1), 'editor pieces and divider remain joined on every frame');
  if (!reducedMotion) assert.ok(opening.samples.some((sample: any) => sample.active && sample.height > 0 && sample.height < opening.samples.at(-1).height && sample.opacity < 1), 'console grows and fades in from its shared boundary');
  await click('Recolher console');
  // Reverse a running animation, then replace it with a preset. Stale frames may not win.
  if (!reducedMotion) {
    await evaluate('window.holdLayoutFrames=true;true');
    await evaluate(`Array.from(document.querySelectorAll('.learn-stage-footer button')).find(el=>el.textContent.includes('Abrir console')).click();true`);
    await until(() => evaluate('document.querySelector(".learn-layout").dataset.layoutAnimating==="true"'), 'opening in progress');
    await evaluate(`document.querySelector('.console-window-actions [aria-label="Recolher console"]').click();true`);
    await until(() => evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")==="true"'), 'close while frames held');
    await evaluate('window.releaseLayoutFrames();true');
    await settled();
    assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'), 'true', 'rapid close defeats the previous opening');
    await evaluate('window.holdLayoutFrames=true;true');
    await evaluate(`Array.from(document.querySelectorAll('.learn-stage-footer button')).find(el=>el.textContent.includes('Abrir console')).click();true`);
    await until(() => evaluate('document.querySelector(".learn-layout").dataset.layoutAnimating==="true"'), 'second opening in progress');
    await evaluate('document.querySelector(".workspace-layout-menu > button").click();true');
    await until(() => evaluate('Boolean(document.querySelector(".workspace-layout-options"))'), 'layout menu during animation');
    assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.layoutAnimating'), 'true', 'old animation is still held');
    await evaluate(`Array.from(document.querySelectorAll('.layout-presets button')).find(el=>el.textContent==='Testes').click();true`);
    await until(() => evaluate('document.querySelector(".learn-layout").dataset.layout==="tests"'), 'preset before releasing old frames');
    await evaluate('window.releaseLayoutFrames();true');
    await settled();
    assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.layout'), 'tests', 'preset replaces in-flight frames');
    await preset('Padrão');
  }
  const initialRail = await rect('.learn-rail');
  await dragDivider('Largura da navegação', 112, 0);
  assert.ok((await rect('.learn-rail')).width > initialRail.width + 80, 'rail responds to pointer resizing');
  const railWidth = (await rect('.learn-rail')).width;
  await dividerKey('Largura da navegação', '\uE014');
  assert.ok((await rect('.learn-rail')).width > railWidth, 'rail responds to keyboard resizing');
  await click('Recolher navegação');
  assert.equal(Math.round((await rect('.learn-rail')).width), 56);
  await click('Expandir navegação'); await click('Recolher navegação');
  await preset('Padrão');

  // Resizing a statement panel is an explicit choice; the free editor starts without one.
  await setPane('Enunciado / Sala', true);
  const contextWidth = (await rect('.learn-context.is-open')).width;
  await dragDivider('Divisória context-width', 60, 0);
  assert.ok((await rect('.learn-context.is-open')).width > contextWidth + 40, 'context width responds to pointer');
  const widerContext = (await rect('.learn-context.is-open')).width;
  await dividerKey('Divisória context-width', '\uE012');
  assert.ok((await rect('.learn-context.is-open')).width < widerContext, 'context width responds to keyboard');

  // The catalog is independent from the statement and never replaces the editor.
  await click('Desafios');
  await until(()=>evaluate('document.querySelectorAll(".preview-catalog-list li").length===17'),'ordered API challenge list');
  assert.deepEqual(await json('Array.from(document.querySelectorAll(".preview-catalog-description strong"),item=>item.textContent)'),challengeFixtureTitles,'known product titles precede unknown titles independently of API order');
  assert.deepEqual(await json('Array.from(document.querySelectorAll(".preview-catalog-list .challenge-number"),item=>item.textContent)'),challengeFixtureTitles.map((_,index)=>String(index+1).padStart(2,'0')),'numbering matches the displayed order');
  assert.equal(await evaluate(`document.querySelector('.preview-catalog-pagination')===null`),true,'17 records do not need pagination controls');
  await click('Abrir desafio Triplo de um número');await until(()=>evaluate('!document.querySelector("dialog.challenge-dialog[open]")'),'baseline API selection');
  const catalogSource='# Catálogo preserva o rascunho á 😀\nescreva 15';
  await source(catalogSource);
  await click('Abrir console');
  await click('Testes', 'document.querySelector(".bottom-tabs")');
  await click('Testar caso 1', 'document.querySelector(".bottom-content")');
  await until(()=>evaluate('document.querySelector(".console-output")?.textContent==="15\\n"'),'catalog baseline result');
  await click('Recolher enunciado');
  async function catalogState() {
    return json(`(()=>{const layout=document.querySelector('.learn-layout');return {source:document.querySelector('.cm-content').innerText,snapshot:document.querySelector('.execution-flow-snapshot-content pre')?.textContent,output:document.querySelector('.console-output')?.textContent,layout:layout.dataset.layout,focus:layout.dataset.focus,context:document.querySelector('.learn-context').classList.contains('is-open'),console:document.querySelector('.bottom-console').getAttribute('aria-hidden'),mode:document.querySelector('.learn-rail nav [aria-current=page]')?.getAttribute('aria-label')}})()`);
  }
  const catalogBaseline=await catalogState();
  await evaluate(`document.querySelector('.learn-rail nav [aria-label="Desafios"]').focus();true`);
  await click('Desafios');
  await until(()=>evaluate('Boolean(document.querySelector("dialog.challenge-dialog[open] .preview-challenge-catalog"))'),'independent challenge catalog');
  assert.deepEqual(await catalogState(),catalogBaseline,'opening catalog preserves hidden statement, code, result, snapshot and layout');
  assert.equal(await evaluate('document.querySelector("dialog.challenge-dialog[open]").contains(document.activeElement)'),true,'catalog receives keyboard focus');
  await key('\uE00C');
  await until(()=>evaluate('!document.querySelector("dialog.challenge-dialog[open]")'),'catalog closes through Escape');
  assert.equal(await evaluate(`document.activeElement===document.querySelector('.learn-rail nav [aria-label="Desafios"]')`),true,'Escape restores the navigation opener');
  assert.deepEqual(await catalogState(),catalogBaseline,'closing catalog does not alter the running workspace state');
  await click('Desafios');await click('Fechar Desafios');
  assert.deepEqual(await catalogState(),catalogBaseline,'catalog close button does not apply a selection');
  await click('Desafios');await click('Abrir desafio Triplo de um número');
  await until(()=>evaluate('!document.querySelector("dialog.challenge-dialog[open]")'),'current challenge selected');
  assert.equal(await evaluate('document.querySelector(".learn-context").classList.contains("is-open")'),true,'selection opens the separate statement');
  assert.equal(await evaluate('document.querySelector(".console-output")?.textContent'),'15\n','selecting the current challenge preserves its result');
  assert.equal(await evaluate('document.querySelector(".execution-flow-snapshot-content pre")?.textContent'),catalogSource,'selecting the current challenge preserves the execution snapshot');
  await evaluate(`document.querySelector('.learn-context [aria-label="Lista de desafios"]').focus();true`);
  await click('Lista de desafios');await key('\uE00C');
  assert.equal(await evaluate(`document.activeElement===document.querySelector('.learn-context [aria-label="Lista de desafios"]')`),true,'catalog restores the statement opener');
  await mkdir('.taste-skill',{recursive:true});
  for(const width of [1280,768,390]) {
    await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await settled();
    await click('Desafios');await settled();
    const catalog=await rect('dialog.challenge-dialog[open]');
    assert.ok(catalog.x>=0&&catalog.right<=width&&catalog.y>=0&&catalog.bottom<=900,`catalog stays inside ${width}px viewport`);
    assert.equal(await evaluate('document.querySelector("dialog.challenge-dialog[open]").scrollWidth<=document.querySelector("dialog.challenge-dialog[open]").clientWidth'),true,`catalog has no horizontal overflow at ${width}px`);
    const shot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
    await writeFile(`.taste-skill/workspace-challenge-catalog-${width}.png`,Buffer.from(shot.data,'base64'));
    await click('Fechar Desafios');
    assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),catalogSource);
    assert.equal(await evaluate('document.querySelector(".console-output")?.textContent'),'15\n');
  }
  await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});await settled();
  for(const [title,shotName] of [['Olá, mundo','message'],['Pode participar?','decision'],['Somando dois números','sum'],['Tabuada','table'],['Triplo de um número','triple']]) {
    const fixture=challengeFixtures.find(record=>record.title===title)!;
    await click('Lista de desafios');await click(`Abrir desafio ${title}`);
    await until(()=>evaluate('!document.querySelector("dialog.challenge-dialog[open]")'),'new challenge selected');
    assert.equal(await evaluate('document.querySelector(".learn-context h1").textContent'),title);
    assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),catalogSource,'selection never applies initial code');
    assert.equal(await evaluate('document.querySelector(".cm-content")===window.originalWorkspaceEditor'),true,'selection does not remount the editor');
    assert.equal(await evaluate('document.querySelectorAll(".console-output").length'),0,'a different challenge clears the previous result');
    assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'),'true','a different challenge closes its previous console');
    assert.equal(await evaluate('document.querySelector(".challenge-visual").tagName'),'FIGURE');
    assert.ok(await evaluate('document.querySelector(".challenge-visual").getAttribute("aria-label")'),'illustration has an accessible name');
    assert.equal(await evaluate(`Array.from(document.querySelectorAll('.learn-context h2')).some(heading=>heading.textContent==='Exemplo ilustrado')`),true);
    assert.deepEqual(await json('Array.from(document.querySelectorAll(".challenge-visual .challenge-case-inputs pre"),field=>field.textContent)'),fixture.testCases[0].inputs,'illustration uses published inputs without conversion');
    assert.equal(await evaluate('document.querySelector(".challenge-visual .is-output pre").textContent'),fixture.testCases[0].expectedOutput,'illustration preserves published expected output including newline');
    assert.equal(await evaluate('document.querySelector(".challenge-api-description").textContent'),fixture.description);
    if(title==='Somando dois números') assert.deepEqual(await json('Array.from(document.querySelectorAll(".challenge-expression > span"),token=>token.textContent)'),['2','+','3','=','5'],'illustration relates the actual inputs to the published sum');
    if(title==='Tabuada') assert.equal(await evaluate('document.querySelector(".challenge-visual .is-output pre").textContent.split("\\n").length'),11,'multiline output includes every line and its trailing newline');
    if(fixture.testCases.length>1) {
      const beforeExample=await catalogState(),second=fixture.testCases[1];
      await click('Exemplo 2');
      assert.equal(await evaluate('document.querySelector(".challenge-example-tabs [aria-selected=true]").textContent'),'Exemplo 2');
      assert.deepEqual(await json('Array.from(document.querySelectorAll(".challenge-visual .challenge-case-inputs pre"),field=>field.textContent)'),second.inputs);
      assert.equal(await evaluate('document.querySelector(".challenge-visual .is-output pre").textContent'),second.expectedOutput);
      if(title==='Somando dois números') assert.deepEqual(await json('Array.from(document.querySelectorAll(".challenge-expression > span"),token=>token.textContent)'),['10','+','7','=','17'],'changing examples recalculates only the illustration');
      assert.deepEqual(await catalogState(),beforeExample,'example selection preserves code, result, snapshot, mode and layout');
      await evaluate('document.querySelector(".challenge-example-tabs [aria-selected=true]").focus();true');await key('\uE012');
      assert.equal(await evaluate('document.querySelector(".challenge-example-tabs [aria-selected=true]").textContent'),'Exemplo 1','examples support arrow-key navigation');
      assert.equal(await evaluate('document.activeElement.getAttribute("aria-selected")'),'true','keyboard focus follows the selected example');
      assert.equal(await evaluate('document.querySelector(".challenge-visual .is-output pre").textContent'),fixture.testCases[0].expectedOutput);
    }
    const shot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
    await writeFile(`.taste-skill/workspace-challenge-visual-${shotName}.png`,Buffer.from(shot.data,'base64'));
  }
  await click('Exemplo 2');
  for(const width of [1280,768,390]) {
    await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await settled();
    const exampleBounds=await json('(()=>{const panel=document.querySelector(".learn-context .context-scroll"),figure=panel.querySelector(".challenge-visual");return {panel:panel.scrollWidth<=panel.clientWidth+1,figure:figure.scrollWidth<=figure.clientWidth+1,page:document.documentElement.scrollWidth<=innerWidth}})()');
    assert.deepEqual(exampleBounds,{panel:true,figure:true,page:true},`illustrated examples fit their panel at ${width}px`);
    assert.equal(await evaluate('document.querySelector(".challenge-example-tabs [aria-selected=true]").textContent'),'Exemplo 2','resizing preserves the selected example');
    assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),catalogSource,'illustration resizing leaves the editor intact');
    await evaluate('document.querySelector(".challenge-visual").scrollIntoView({block:"start"});true');
    assert.equal(await evaluate('(()=>{const scroller=document.querySelector(".learn-context .context-scroll").getBoundingClientRect(),figure=document.querySelector(".challenge-visual").getBoundingClientRect();return figure.top>=scroller.top-1&&figure.top<scroller.bottom;})()'),true,'examples remain reachable through the statement’s independent scrollbar');
    const shot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
    await writeFile(`.taste-skill/workspace-challenge-example-${width}.png`,Buffer.from(shot.data,'base64'));
  }
  await evaluate('document.querySelector(".learn-context .context-scroll").scrollTop=0;true');
  await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});await settled();

  // Failure, empty and delayed HTTP responses are controlled only by this harness.
  await evaluate(`window.challengeHarness.mode='empty';true`);await click('Desafios');
  await until(()=>evaluate('document.querySelector(".preview-challenge-catalog")?.textContent.includes("Nenhum desafio ativo disponível.")'),'empty API catalog');
  assert.equal(await evaluate('document.querySelectorAll(".preview-catalog-list li").length'),0);await click('Fechar Desafios');
  await evaluate(`window.challengeHarness.mode='error';true`);await click('Desafios');
  await until(()=>evaluate('Boolean(document.querySelector(".preview-challenge-catalog [role=alert]"))'),'failed API catalog');
  await evaluate(`window.challengeHarness.mode='ready';true`);await click('Tentar novamente');
  await until(()=>evaluate('document.querySelectorAll(".preview-catalog-list li").length===17'),'catalog retry');
  const missing=challengeFixtures.find(record=>record.title==='Olá, mundo')!;
  const newest=challengeFixtures.find(record=>record.title==='Pode participar?')!;
  await evaluate(`window.challengeHarness.missingIds=[${JSON.stringify(missing.id)}];true`);await click('Abrir desafio Olá, mundo');
  await until(()=>evaluate('document.querySelector(".preview-challenge-catalog [role=alert]")?.textContent.includes("Este desafio não existe mais")'),'missing API record');
  assert.equal(await evaluate('document.querySelector(".learn-context h1").textContent'),'Triplo de um número','404 leaves the previous challenge selected');
  assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),catalogSource);
  await click('Fechar Desafios');
  await evaluate(`window.challengeHarness.missingIds=[];window.challengeHarness.holdIds=[${JSON.stringify(missing.id)}];true`);
  await click('Desafios');await click('Abrir desafio Olá, mundo');
  await until(()=>evaluate('window.challengeHarness.pending.length===1'),'held old challenge request');
  assert.equal(await evaluate('document.querySelector(".preview-challenge-catalog")?.textContent.includes("Consultando enunciado…")'),true,'selection exposes loading state without disabling other rows');
  await click('Abrir desafio Pode participar?');await until(()=>evaluate('!document.querySelector("dialog.challenge-dialog[open]")'),'newer challenge selection wins');
  assert.equal(await evaluate('document.querySelector(".learn-context h1").textContent'),newest.title);
  assert.equal(await evaluate('document.querySelector(".challenge-example-tabs [aria-selected=true]").textContent'),'Exemplo 1','a different challenge resets example selection');
  assert.equal(await evaluate(`window.challengeHarness.release(${JSON.stringify(missing.id)})`),1);
  await evaluate('new Promise(requestAnimationFrame).then(()=>new Promise(requestAnimationFrame))');await settled();
  assert.equal(await evaluate('document.querySelector(".learn-context h1").textContent'),newest.title,'late detail response cannot overwrite the latest selection');
  assert.equal(await evaluate('document.querySelector(".cm-content").innerText'),catalogSource);
  await evaluate('window.challengeHarness.holdIds=[];true');await click('Lista de desafios');await click('Abrir desafio Triplo de um número');
  await until(()=>evaluate('!document.querySelector("dialog.challenge-dialog[open]")'),'restore challenge after HTTP edge cases');

  const code = '# Rascunho preservado á 😀\nescreva 15';
  const draft = ' entrada multilinha\n á 😀 ';
  await source(code);
  await preset('Desafio');
  await click('Adicionar teste personalizado', 'document.querySelector(".workspace-tests")');
  await fill('.workspace-tests .custom-test textarea', draft);
  await click('Testar caso 1', 'document.querySelector(".workspace-tests")');
  await until(() => evaluate('document.querySelector(".console-output")?.textContent==="15\\n"'), 'completed mock execution');
  await preserved(code, draft);
  await click('Recolher testes');
  await preset('Testes');
  await preserved(code, draft);
  assert.equal(await evaluate('document.querySelector(".workspace-tests").hidden'), false);
  const consoleY = (await rect('.bottom-console')).y;
  await dragDivider('Divisória editor-height', 0, 50);
  assert.ok((await rect('.bottom-console')).y > consoleY + 30, 'editor/console heights respond to pointer');
  const consoleHeight = (await rect('.bottom-console')).height;
  await dividerKey('Divisória editor-height', '\uE013');
  assert.ok((await rect('.bottom-console')).height > consoleHeight, 'editor/console heights respond to keyboard');
  const testsWidth = (await rect('.workspace-tests')).width;
  await dividerKey('Divisória tests-width', '\uE012');
  assert.ok((await rect('.workspace-tests')).width > testsWidth, 'tests width responds to keyboard');

  await preset('Editor em foco');
  assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.focus'), 'true');
  assert.equal(await evaluate('document.querySelectorAll(".learn-layout > [role=separator]").length'), 0);
  assert.equal(await evaluate('document.querySelector(".workspace-tests").hidden'), true);
  await preserved(code, draft);
  await preset('Personalizado');
  assert.equal(await evaluate('document.querySelector(".workspace-tests").hidden'), false);
  await preserved(code, draft);
  await movePanel('console', 'right', 'editor');
  const editorRight = (await rect('.learn-editor-bar')).right;
  assert.ok((await rect('.bottom-console')).x >= editorRight - 1, 'menu docks console beside editor');
  await movePanel('console', 'top', 'editor');
  assert.ok((await rect('.bottom-console')).bottom <= (await rect('.learn-editor-bar')).y + 1, 'menu docks console above editor');
  await preserved(code, draft);

  const consoleGrip = await rect('[aria-label="Arrastar painel Console"]');
  const editorBody = await rect('.learn-editor-body');
  const dockPointer = (actions: object[]) => send('input.performActions', { context, actions: [{
    type: 'pointer', id: 'dock-console', parameters: { pointerType: 'mouse' }, actions,
  }] });
  await dockPointer([
    { type: 'pointerMove', x: Math.round(consoleGrip.x + consoleGrip.width / 2), y: Math.round(consoleGrip.y + consoleGrip.height / 2) },
    { type: 'pointerDown', button: 0 },
    { type: 'pointerMove', x: Math.round(editorBody.x + editorBody.width / 2), y: Math.round(editorBody.y + editorBody.height * .9) },
  ]);
  await until(() => evaluate(`Boolean(document.querySelector('.workspace-dock-preview[data-target=editor][data-edge=bottom]'))`), 'console placement preview');
  await dockPointer([{ type: 'pointerUp', button: 0 }]);
  await settled();
  assert.ok((await rect('.bottom-console')).y > (await rect('.learn-editor-bar')).y, 'drag/drop docks console below editor');
  assert.equal(await evaluate('document.querySelectorAll(".workspace-drop-layer").length'), 0);
  await preserved(code, draft);
  await movePanel('tests', 'bottom', 'console');
  assert.ok((await rect('.workspace-tests')).y >= (await rect('.bottom-console')).bottom - 1, 'tests can be docked below console');
  const testsHeight = (await rect('.workspace-tests')).height;
  await dragDivider('Divisória dock-tests-console', 0, 24);
  assert.ok((await rect('.workspace-tests')).height < testsHeight - 12, 'docked tests height responds to pointer');
  const reducedTestsHeight = (await rect('.workspace-tests')).height;
  await dividerKey('Divisória dock-tests-console', '\uE013');
  assert.ok((await rect('.workspace-tests')).height > reducedTestsHeight, 'docked tests height responds to keyboard');
  const customPosition = {
    editor: await rect('.learn-editor-bar'), console: await rect('.bottom-console'), tests: await rect('.workspace-tests'),
  };
  await preset('Padrão');
  assert.equal(await evaluate('document.querySelector(".workspace-tests").hidden'), true);
  await preset('Personalizado');
  assert.equal(await evaluate('document.querySelector(".workspace-tests").hidden'), false);
  assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'), 'false');
  assert.equal(await evaluate('document.querySelector(".learn-context").classList.contains("is-open")'), false);
  assert.deepEqual(await rect('.learn-editor-bar'), customPosition.editor, 'custom preset restores editor position');
  assert.deepEqual(await rect('.bottom-console'), customPosition.console, 'custom preset restores console position');
  assert.deepEqual(await rect('.workspace-tests'), customPosition.tests, 'custom preset restores resized tests position');
  await preserved(code, draft);
  await click('Arrastar painel Editor');
  assert.equal(await evaluate('Boolean(document.querySelector(".workspace-layout-options"))'), true, 'dock handle also opens keyboard-accessible menu');
  await key('\uE00C');
  await click('Layout'); await key('\uE00C');
  assert.equal(await evaluate('document.activeElement===document.querySelector(".rail-layout-trigger")'), true, 'Escape restores the navigation Layout trigger focus');
  await preset('Sala ao vivo');
  assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.layout'), 'room');
  assert.ok((await rect('.learn-context.is-open')).x > (await rect('.learn-editor-bar')).x, 'room preset places context at right');
  await preserved(code, draft);
  await click('Layout'); await click('Restaurar layout padrão', 'document.querySelector(".workspace-layout-options")');
  assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.layout'), 'default');
  assert.equal(Math.round((await rect('.learn-rail')).width), 56);
  assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'), 'true');
  await preserved(code, draft);

  await mkdir('.taste-skill', { recursive: true });
  for (const width of [1280, 1100, 820, 768, 390]) {
    await send('browsingContext.setViewport', { context, viewport: { width, height: 900 }, devicePixelRatio: 1 });
    await settled();
    assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'), true, `no page overflow at ${width}`);
    assert.equal(await evaluate('document.querySelector(".cm-content")===window.originalWorkspaceEditor'), true);
    const profileButton=await rect('.profile-trigger'),railBounds=await rect('.learn-rail');
    assert.ok(profileButton.y>=railBounds.bottom-60&&profileButton.bottom<=railBounds.bottom&&profileButton.x>=railBounds.x&&profileButton.right<=railBounds.right,`profile stays at navigation bottom at ${width}`);
    await click('Layout');
    const menu = await rect('.workspace-layout-options');
    assert.ok(menu.x >= -1 && menu.right <= width + 1 && menu.y>=0 && menu.bottom<=900, `Layout menu remains reachable at ${width}`);
    await key('\uE00C');
    await preset('Editor em foco');
    await animateRail(`expand ${width}`);
    assert.equal(await evaluate('getComputedStyle(document.querySelector(".rail-home span")).opacity'), '1', `expanded Home label is visible at ${width}`);
    assert.equal(await evaluate('getComputedStyle(document.querySelector(".rail-layout-trigger span")).opacity'), '1', `expanded Layout label is visible at ${width}`);
    assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.focus'), 'true', `navigation preserves focus at ${width}`);
    const stableRailWidth = (await rect('.learn-rail')).width;
    await preset('Testes');
    assert.ok(Math.abs((await rect('.learn-rail')).width - stableRailWidth) < 1, `preset preserves expanded rail at ${width}`);
    assert.equal(await evaluate(`(()=>{
      const header=document.querySelector('.learn-editor-bar'),bounds=header.getBoundingClientRect();
      return Array.from(header.querySelectorAll('button')).every(el=>{const r=el.getBoundingClientRect();return r.top>=bounds.top-1&&r.bottom<=bounds.bottom+1&&r.left>=bounds.left-1&&r.right<=bounds.right+1});
    })()`), true, `expanded navigation keeps all editor controls inside its header at ${width}`);
    assert.equal(await evaluate(`(()=>{
      const buttons=Array.from(document.querySelectorAll('.learn-editor-bar .learn-execute-actions > button')).map(el=>el.getBoundingClientRect());
      return buttons.every((a,i)=>buttons.slice(i+1).every(b=>Math.min(a.right,b.right)-Math.max(a.left,b.left)<=1||Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top)<=1));
    })()`), true, `expanded navigation does not overlap editor controls at ${width}`);
    const expandedScreenshot = await send('browsingContext.captureScreenshot', { context, origin: 'viewport' });
    await writeFile(`.taste-skill/workspace-layout-navigation-${width}.png`, Buffer.from(expandedScreenshot.data, 'base64'));
    await preset('Desafio');
    assert.ok(Math.abs((await rect('.learn-rail')).width - stableRailWidth) < 1, `second preset preserves rail at ${width}`);
    await preset('Editor em foco');
    await animateRail(`collapse ${width}`);
    assert.equal(await evaluate('document.querySelector(".learn-layout").dataset.focus'), 'true', `collapse preserves focus at ${width}`);
    const editor = await rect('.learn-editor-bar');
    assert.ok(editor.width >= width - 100, `focus editor uses available width at ${width}`);
    const screenshot = await send('browsingContext.captureScreenshot', { context, origin: 'viewport' });
    await writeFile(`.taste-skill/workspace-layout-focus-${width}.png`, Buffer.from(screenshot.data, 'base64'));
    await preset('Testes');
    await preserved(code, draft);
    assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'), true, `tests preset stays bounded at ${width}`);
    const testsEditor = await rect('.learn-editor-bar');
    assert.ok(testsEditor.x >= 0 && testsEditor.right <= width + 1, `tests editor stays within viewport at ${width}`);
    await click('Layout');
    const testsMenu = await rect('.workspace-layout-options');
    assert.ok(testsMenu.x >= -1 && testsMenu.right <= width + 1, `tests Layout menu stays within viewport at ${width}: ${JSON.stringify(testsMenu)}`);
    await key('\uE00C');
    const testsScreenshot = await send('browsingContext.captureScreenshot', { context, origin: 'viewport' });
    await writeFile(`.taste-skill/workspace-layout-tests-${width}.png`, Buffer.from(testsScreenshot.data, 'base64'));
    await animateRail(`tests expansion ${width}`);
    await preserved(code, draft);
    await preset('Desafio');
    await animateRail(`challenge collapse ${width}`);
    await preserved(code, draft);
    await preset('Padrão');
  }
  // Profile interactions are local and must leave all workspace snapshots and geometry intact.
  await send('browsingContext.setViewport', { context, viewport: { width:1280, height:900 }, devicePixelRatio:1 });
  await settled();
  await click('Perfil');
  assert.equal(await evaluate('document.querySelector(".profile-dialog").contains(document.activeElement)'), true, 'native modal receives keyboard focus');
  assert.equal(await evaluate(`Array.from(document.querySelectorAll('.profile-stats-metrics dd')).filter(element=>element.getAttribute('aria-label')==='Não disponível').length`), 3);
  assert.equal(await evaluate('document.querySelectorAll(".profile-activity,.profile-activity-chart,.profile-activity-cell").length'), 0, 'profile does not render an activity graph');
  const emptyProfileShot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
  await writeFile('.taste-skill/profile-empty-1280.png',Buffer.from(emptyProfileShot.data,'base64'));
  await click('Editar perfil');
  await until(()=>evaluate('document.activeElement===document.querySelector(".profile-edit-form input")'),'profile name receives focus');
  await evaluate(`(()=>{
    const name=document.querySelector('.profile-edit-form input'),role=document.querySelector('.profile-edit-form select'),description=document.querySelector('.profile-edit-form textarea');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(name,'Ana');name.dispatchEvent(new Event('input',{bubbles:true}));
    Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set.call(role,'professor');role.dispatchEvent(new Event('change',{bubbles:true}));
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(description,${JSON.stringify('Aprendendo um caminho de cada vez.\nCódigo, ideias e café ☕')});description.dispatchEvent(new Event('input',{bubbles:true}));
    return true;
  })()`);
  await click('Salvar perfil');
  assert.equal(await evaluate('document.activeElement===document.querySelector(".profile-edit")'), true, 'saving local identity keeps keyboard focus in the profile');
  assert.equal(await evaluate('document.querySelector(".profile-identity h2").textContent'), 'Ana');
  assert.equal(await evaluate('document.querySelector(".profile-badge").textContent'), 'Professor');
  assert.equal(await evaluate('document.querySelector(".profile-description").textContent'), 'Aprendendo um caminho de cada vez.\nCódigo, ideias e café ☕');
  // Escape closes only the modal; it does not discard console content underneath.
  const consoleBefore=await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")');
  await key('\uE00C');
  assert.equal(await evaluate('Boolean(document.querySelector(".profile-dialog"))'), false);
  assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'), consoleBefore);
  assert.equal(await evaluate('document.activeElement===document.querySelector(".profile-trigger")'), true);
  await click('Perfil');
  assert.equal(await evaluate('document.querySelector(".profile-identity h2").textContent'), 'Ana', 'profile survives close and reopen');
  await click('Editar perfil');
  await evaluate(`(()=>{const field=document.querySelector('.profile-edit-form input');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(field,'Não salvo');field.dispatchEvent(new Event('input',{bubbles:true}));return true})()`);
  await click('Cancelar','document.querySelector(".profile-edit-form")');
  assert.equal(await evaluate('document.querySelector(".profile-identity h2").textContent'), 'Ana', 'cancelling edit retains confirmed local data');
  await evaluate(`(()=>{
    const input=document.querySelector('.profile-identity input[type=file]'),transfer=new DataTransfer();
    transfer.items.add(new File(['<svg/>'],'unsafe.svg',{type:'image/svg+xml'}));input.files=transfer.files;input.dispatchEvent(new Event('change',{bubbles:true}));return true;
  })()`);
  assert.equal(await evaluate('document.querySelector(".profile-photo-error").textContent'), 'Escolha uma imagem PNG, JPG ou WebP.');
  assert.equal(await evaluate('Boolean(document.querySelector(".profile-avatar img"))'), false);
  await evaluate(`(()=>{
    const input=document.querySelector('.profile-identity input[type=file]'),transfer=new DataTransfer();
    const bytes=Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGOoaPL+DwAFAAJFJNBw5wAAAABJRU5ErkJggg=='),value=>value.charCodeAt(0));
    transfer.items.add(new File([bytes],'foto.png',{type:'image/png'}));input.files=transfer.files;input.dispatchEvent(new Event('change',{bubbles:true}));return true;
  })()`);
  await until(()=>evaluate('document.querySelector(".profile-avatar img")?.naturalWidth===1'),'local photo decoded');
  assert.equal(await evaluate('document.querySelector(".profile-trigger img").src===document.querySelector(".profile-avatar img").src'), true, 'photo also appears in circular navigation trigger');
  for(const width of [1280,768,390]){
    await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await settled();
    assert.equal(await evaluate(`(()=>{const d=document.querySelector('.profile-dialog'),r=d.getBoundingClientRect();return r.left>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight&&d.scrollWidth<=d.clientWidth})()`),true,`profile stays inside ${width}px viewport without horizontal scroll`);
    assert.equal(await evaluate('getComputedStyle(document.querySelector(".profile-trigger-avatar")).borderRadius'), '50%');
    const screenshot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
    await writeFile(`.taste-skill/profile-${width}.png`,Buffer.from(screenshot.data,'base64'));
  }
  await send('browsingContext.setViewport',{context,viewport:{width:1280,height:900},devicePixelRatio:1});await settled();
  await send('input.performActions',{context,actions:[{type:'pointer',id:'profile-backdrop',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:20,y:100},{type:'pointerDown',button:0},{type:'pointerUp',button:0}]}]});
  await until(()=>evaluate('!document.querySelector(".profile-dialog")'),'profile closes through backdrop');
  await preserved(code,draft);

  // Board and chat are independent docked panes. Their component state survives every placement change.
  await click('Sala ao vivo');
  const roomCode='# Sala á 😀\nescreva 10',chatDraft=' rascunho preservado\n á 😀 ';
  await source(roomCode);
  const requestsBeforeEntry=await evaluate('window.previewNetwork.fetches');
  await click('Criar sala');
  await until(()=>evaluate('Boolean(document.querySelector("dialog[open] .room-form"))'),'real create-room dialog');
  assert.equal(await evaluate('document.querySelector("dialog[open] h2").textContent'),'Criar uma sala');
  await key('\uE00C');
  assert.equal(await evaluate('Boolean(document.querySelector("dialog[open]"))'),false,'Escape cancels room entry');
  assert.equal(await evaluate('window.previewNetwork.fetches'),requestsBeforeEntry,'cancelled entry has no room API side effects');
  assert.equal(await evaluate('document.querySelector(".run-button").disabled'),true,'room execution is not simulated without participation');
  await click('Abrir console');
  const roomConsole=await evaluate('document.querySelector(".bottom-content").textContent');
  // Shared leia/results and connected local chat sending are covered by room-workspace-browser.ts.
  await click('Lousa');
  assert.equal(await evaluate('document.querySelector(".workspace-board").hidden'), false);
  assert.equal(await evaluate('document.querySelector("#learning-editor").hidden'), false, 'opening board keeps the editor visible');
  assert.equal(await evaluate('document.querySelectorAll(".workspace-board .local-board").length'), 1);
  assert.equal(await evaluate('document.querySelectorAll(".workspace-board .ws-secondary-header").length'), 0, 'board has no external header');
  assert.equal(await evaluate(`Boolean(document.querySelector('.board-tools [aria-label="Arrastar painel Lousa"]'))`), true, 'board drag handle belongs to its internal toolbar');
  await click('Abrir chat');
  assert.equal(await evaluate('document.querySelector(".workspace-chat").hidden'), false);
  assert.equal(await evaluate('document.querySelector(".workspace-board").hidden'), false, 'opening chat does not close board');
  assert.equal(await evaluate('document.querySelector(".bottom-console").getAttribute("aria-hidden")'), 'false', 'opening chat does not close console');
  assert.equal(await evaluate(`Boolean(document.querySelector('.chat-header [aria-label="Arrastar painel Chat"]'))`), true);
  assert.equal(await evaluate('document.querySelectorAll(".chat-messages li").length'), 0, 'no remote or prefilled messages');
  assert.equal(await evaluate(`document.querySelector('.room-chat button[aria-label="Enviar mensagem"]').disabled`),true,'offline chat does not claim to send messages');
  await fill('.room-chat textarea',chatDraft);
  await movePanel('board','bottom','editor');
  await movePanel('chat','right','editor');
  const boardHeight=(await rect('.workspace-board')).height;
  await dividerKey('Divisória dock-board-editor','\uE013');
  assert.ok((await rect('.workspace-board')).height>boardHeight, 'board height responds to keyboard');
  const boardAfterKey=(await rect('.workspace-board')).height;
  await dragDivider('Divisória dock-board-editor',0,-12);
  assert.ok((await rect('.workspace-board')).height>boardAfterKey, 'board height responds to pointer');
  const chatWidth=(await rect('.workspace-chat')).width;
  await dividerKey('Divisória dock-chat-editor','\uE012');
  assert.ok((await rect('.workspace-chat')).width>chatWidth, 'chat width responds to keyboard');
  const chatAfterKey=(await rect('.workspace-chat')).width;
  await dragDivider('Divisória dock-chat-editor',-12,0);
  assert.ok((await rect('.workspace-chat')).width>chatAfterKey, 'chat width responds to pointer');
  async function boardSurface(label: string) {
    await evaluate(`document.querySelector('.workspace-board .local-board').scrollIntoView({block:'center',inline:'nearest'});true`);
    await settled();
    const surface=await json(`(()=>{
      const board=document.querySelector('.workspace-board .local-board'),viewport=board.querySelector('.board-viewport'),canvas=board.querySelector('.board-canvas');
      const b=board.getBoundingClientRect(),v=viewport.getBoundingClientRect(),c=canvas.getBoundingClientRect();
      const bounds=r=>({x:r.x,y:r.y,right:r.right,bottom:r.bottom,width:r.width,height:r.height});
      return {inner:{x:b.x+board.clientLeft,y:b.y+board.clientTop,width:board.clientWidth,height:board.clientHeight},viewport:bounds(v),canvas:bounds(c)};
    })()`);
    for(const dimension of ['x','y','width','height'])
      assert.ok(Math.abs(surface.viewport[dimension]-surface.inner[dimension])<=1.1, `${label}: drawing viewport fills the entire inner board (${dimension})`);
    assert.ok(surface.canvas.x<=surface.viewport.x+1.1&&surface.canvas.y<=surface.viewport.y+1.1&&surface.canvas.right>=surface.viewport.right-1.1&&surface.canvas.bottom>=surface.viewport.bottom-1.1, `${label}: SVG covers the whole surface, including above the toolbar and below view controls`);
    return surface.viewport;
  }
  async function boardShapes() {
    return json(`Array.from(document.querySelectorAll('.workspace-board .board-canvas g[data-shape]'),group=>({id:group.dataset.shape,geometry:Array.from(group.children,shape=>shape.outerHTML)}))`);
  }
  async function pointerTool(label: string) {
    const before=await boardShapes(),button=await rect(`.workspace-board .board-tools button[aria-label="${label}"]`);
    const x=Math.round(button.x+button.width/2),y=Math.round(button.y+button.height/2);
    await send('input.performActions',{context,actions:[{type:'pointer',id:'board-tool',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x,y},{type:'pointerDown',button:0},{type:'pointerUp',button:0}]}]});
    assert.equal(await evaluate(`document.querySelector('.workspace-board .board-tools button[aria-label="${label}"]').getAttribute('aria-pressed')`),'true', `${label}: toolbar remains interactive above the drawing surface`);
    assert.deepEqual(await boardShapes(),before, `${label}: clicking an overlaid tool does not create a drawing beneath it`);
  }
  async function drawBoardStroke(edge: 'top'|'bottom',label: string) {
    const surface=await boardSurface(label);
    const stroke=await json(`(()=>{
      const canvas=document.querySelector('.workspace-board .board-canvas'),v=canvas.parentElement.getBoundingClientRect(),tools=document.querySelector('.workspace-board .board-tools').getBoundingClientRect(),controls=document.querySelector('.workspace-board .board-view-controls').getBoundingClientRect();
      // Probe actual free space, never an overlay. The top strip is deliberately
      // above the toolbar; the bottom strip is beside or below the zoom controls.
      const candidates=${JSON.stringify(edge)}==='top'
        ?[{x:v.left+v.width*.35,y:v.top+5},{x:v.left+v.width*.65,y:v.top+5}]
        :[{x:v.left+12,y:v.bottom-5},{x:v.left+v.width*.35,y:v.bottom-5},{x:v.left+12,y:controls.top-5}];
      const start=candidates.find(p=>p.x+18<v.right&&p.y>v.top&&p.y<v.bottom&&document.elementFromPoint(Math.round(p.x),Math.round(p.y))?.closest('.board-canvas')===canvas);
      return {start:start&&{x:Math.round(start.x),y:Math.round(start.y)},toolbarTop:tools.top,controlsBottom:controls.bottom,viewportBottom:v.bottom};
    })()`);
    assert.ok(stroke.start, `${label}: a real pointer can reach the ${edge} drawing surface outside its overlays`);
    if(edge==='top') assert.ok(stroke.start.y<stroke.toolbarTop, `${label}: the area above the toolbar accepts drawing`);
    const before=(await boardShapes()).length,start=stroke.start,end={x:start.x+18,y:start.y+(edge==='top'?2:-2)};
    assert.ok(end.x<surface.right&&end.y>surface.y&&end.y<surface.bottom);
    await send('input.performActions',{context,actions:[{type:'pointer',id:'board-surface-drawing',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',...start},{type:'pointerDown',button:0},{type:'pointerMove',...end},{type:'pointerUp',button:0}]}]});
    await until(()=>evaluate(`document.querySelectorAll('.workspace-board .board-canvas g[data-shape]').length===${before+1}`), `${label}: stroke accepted`);
    const accepted=await json(`(()=>{
      const canvas=document.querySelector('.workspace-board .board-canvas'),line=canvas.querySelector('g[data-shape]:last-child polyline'),matrix=canvas.getScreenCTM(),css=getComputedStyle(canvas);
      const screen=point=>{const p=new DOMPoint(point.x,point.y).matrixTransform(matrix);return {x:p.x,y:p.y}};
      return {start:line&&screen(line.points.getItem(0)),end:line&&screen(line.points.getItem(line.points.numberOfItems-1)),pointerOutline:css.outlineStyle!=='none'&&parseFloat(css.outlineWidth)>0};
    })()`);
    assert.ok(accepted.start&&accepted.end, `${label}: the active pencil records a real line`);
    for(const position of ['start','end']) for(const axis of ['x','y'])
      assert.ok(Math.abs(accepted[position][axis]-(position==='start'?start:end)[axis])<=1.1, `${label}: ${position} ${axis} maps to the pointer at the current zoom`);
    assert.equal(accepted.pointerOutline,false, `${label}: pointer drawing does not add a rectangular focus outline inside the board`);
  }
  await click('Retângulo','document.querySelector(".workspace-board")');
  const drawing=await boardSurface('initial board');
  const start={x:Math.round(drawing.x+Math.min(40,drawing.width*.2)),y:Math.round(drawing.y+drawing.height*.55)};
  await send('input.performActions',{context,actions:[{type:'pointer',id:'board-drawing',parameters:{pointerType:'mouse'},actions:[{type:'pointerMove',x:start.x,y:start.y},{type:'pointerDown',button:0},{type:'pointerMove',x:start.x+Math.round(Math.min(80,drawing.width*.3)),y:start.y+Math.round(Math.min(50,drawing.height*.3))},{type:'pointerUp',button:0}]}]});
  await until(()=>evaluate('document.querySelectorAll(".workspace-board .board-canvas rect").length===1'),'local board drawing');
  await pointerTool('Lápis');
  await drawBoardStroke('top','full surface at 100%');
  await drawBoardStroke('bottom','full surface at 100%');
  await click('Diminuir zoom');await click('Diminuir zoom');
  assert.equal(await evaluate('document.querySelector(".workspace-board output[aria-label=Zoom]").textContent'),'50%');
  await drawBoardStroke('top','full surface at 50%');
  await drawBoardStroke('bottom','full surface at 50%');
  await click('Aumentar zoom');await click('Aumentar zoom');
  let preservedBoardShapes=await boardShapes();
  async function roomPanesPreserved() {
    assert.equal(await evaluate('document.querySelector(".cm-content")===window.originalWorkspaceEditor'), true);
    assert.equal(await evaluate('document.querySelector(".cm-content").innerText'), roomCode);
    assert.equal(await evaluate('document.querySelector(".bottom-content").textContent'),roomConsole,'console state survives docking without starting an execution');
    assert.equal(await evaluate('document.querySelector(".room-chat textarea").value'), chatDraft);
    assert.equal(await evaluate('document.querySelectorAll(".chat-messages li").length'),0,'no messages invented while disconnected');
    assert.equal(await evaluate('document.querySelectorAll(".workspace-board .board-canvas rect").length'), 1);
    assert.deepEqual(await boardShapes(),preservedBoardShapes,'all board geometry survives docking, visibility and size changes');
    assert.equal(await evaluate('document.querySelectorAll(".local-board").length'), 1, 'board never remounts as a duplicate');
  }
  await roomPanesPreserved();await checkDockedBounds('board and chat docked');
  await click('main.cam');
  assert.equal(await evaluate('document.querySelector(".workspace-board").hidden'), true);
  assert.equal(await evaluate('document.querySelector(".workspace-chat").hidden'), false, 'main.cam closes only board');
  await click('Lousa');await roomPanesPreserved();
  await click('Fechar chat');await click('Abrir chat');await roomPanesPreserved();
  await preset('Editor em foco');
  assert.equal(await evaluate('document.querySelector(".workspace-board").hidden'), true);
  assert.equal(await evaluate('document.querySelector(".workspace-chat").hidden'), true);
  await roomPanesPreserved();
  await preset('Personalizado');
  assert.equal(await evaluate('document.querySelector(".workspace-board").hidden'), false);
  assert.equal(await evaluate('document.querySelector(".workspace-chat").hidden'), false);
  await roomPanesPreserved();
  await setPane('Lousa',false);await setPane('Lousa',true);
  await setPane('Chat',false);await setPane('Chat',true);await roomPanesPreserved();
  await preset('Padrão');
  assert.equal(await evaluate('document.querySelector(".workspace-board").hidden'), true);
  assert.equal(await evaluate('document.querySelector(".workspace-chat").hidden'), true);
  await preset('Sala ao vivo');
  assert.equal(await evaluate('document.querySelector(".workspace-chat").hidden'), false, 'room preset opens chat in room mode');
  await setPane('Lousa',true);await roomPanesPreserved();
  for(const width of [1280,768,390]) {
    await send('browsingContext.setViewport',{context,viewport:{width,height:900},devicePixelRatio:1});await settled();
    await roomPanesPreserved();await checkDockedBounds(`independent panes at ${width}`);
    assert.equal(await evaluate('document.documentElement.scrollWidth<=innerWidth'), true, `independent panes do not overflow the page at ${width}`);
    const chatSize=await json(`(()=>{const pane=document.querySelector('.workspace-chat').getBoundingClientRect(),field=document.querySelector('.workspace-chat form textarea').getBoundingClientRect();return {paneWidth:pane.width,fieldWidth:field.width}})()`);
    assert.ok(chatSize.fieldWidth>=Math.min(100,chatSize.paneWidth-30), `chat draft stays usable inside the ${width}px layout`);
    const boardControls=await json(`(()=>{const board=document.querySelector('.workspace-board .local-board').getBoundingClientRect();return Array.from(document.querySelectorAll('.workspace-board .board-view-controls button')).map(button=>{const r=button.getBoundingClientRect();return {label:button.getAttribute('aria-label')||button.textContent.trim(),inside:r.left>=board.left-1&&r.right<=board.right+1&&r.top>=board.top-1&&r.bottom<=board.bottom+1}})})()`);
    assert.ok(boardControls.length>0, 'board view controls are available');
    assert.deepEqual(boardControls.filter((control:{inside:boolean})=>!control.inside), [], `board view controls remain inside the board at ${width}px`);
    await drawBoardStroke('top',`full surface at ${width}px`);
    await drawBoardStroke('bottom',`full surface at ${width}px`);
    preservedBoardShapes=await boardShapes();
    const screenshot=await send('browsingContext.captureScreenshot',{context,origin:'viewport'});
    await writeFile(`.taste-skill/workspace-board-chat-${width}.png`,Buffer.from(screenshot.data,'base64'));
  }
  assert.equal(await evaluate('document.querySelectorAll(".cm-editor").length'), 1);
  assert.deepEqual(await json(`window.workspaceMotion.filter(event=>!event.target.split(' ').includes('learn-rail'))`), [], 'no independent CSS geometry transitions on reload, panes or dividers');
  assert.ok(await evaluate('window.previewNetwork.fetches>0'),'catalog and selection use the HTTP client');
  assert.equal(await evaluate('window.previewNetwork.unexpectedFetches'),0,'layout proof only uses the expected API routes');
  assert.equal(await evaluate('window.previewNetwork.sockets'), 0, 'opening room tools without submitting entry must not start collaboration');
  assert.equal(await evaluate(`performance.getEntriesByType('resource').filter(r=>new URL(r.name).pathname.startsWith('/api/')).length`), 0);
  console.log(`PASS workspace layout: coordinated motion (${reducedMotion ? 'reduced' : 'animated'}), stable rail/editor, presets/resizing/docking, API challenge GET client/ordering/loading/empty/retry/404/stale responses via browser-only fixtures, local profile/photo/edit/focus/Escape/backdrop, empty statistics, real room-entry cancellation, offline chat draft/board docking, preserved content, responsive 1280/1100/820/768/390, no other HTTP/application WebSocket.`);
  await send('session.end', {});
} finally {
  socket?.close(); browser.kill(); await browser.exited;
  await rm(profile, { recursive: true, force: true });
}
