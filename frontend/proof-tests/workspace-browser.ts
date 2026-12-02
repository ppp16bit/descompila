// Start cmd/api with a temporary database and Vite at 127.0.0.1:5174.
// Firefox is required. No database is opened by this script itself.
import { mkdtemp, rm, writeFile, mkdir } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { strict as assert } from 'node:assert';

const profile = await mkdtemp(join(tmpdir(), 'caminho-workspace-browser-'));
const browser = Bun.spawn(['firefox', '--headless', '--no-remote', '--profile', profile, '--remote-debugging-port', '0'], { stdout: 'pipe', stderr: 'pipe' });
let endpoint = '', logs = '';
async function read(stream: ReadableStream<Uint8Array>) { for await (const chunk of stream) { logs += new TextDecoder().decode(chunk); endpoint ||= logs.match(/ws:\/\/127\.0\.0\.1:\d+/)?.[0] ?? ''; } }
void read(browser.stdout); void read(browser.stderr);
async function until(check: () => unknown | Promise<unknown>, label: string) { const end = Date.now() + 15000; while (!await check()) { if (Date.now() > end) throw Error('Timeout ' + label + '\n' + logs); await Bun.sleep(20); } }
let ws: WebSocket | undefined;
try {
  await until(() => endpoint, 'Firefox'); ws = new WebSocket(endpoint + '/session'); await until(() => ws!.readyState === 1, 'BiDi');
  let sequence = 0; const pending = new Map<number, any>();
  ws.onmessage = e => { const m = JSON.parse(String(e.data)), task = pending.get(m.id); if (task) { pending.delete(m.id); m.type === 'error' ? task.reject(Error(JSON.stringify(m))) : task.resolve(m.result); } };
  const send = (method: string, params: object): Promise<any> => new Promise((resolve, reject) => { const id = ++sequence; const timer = setTimeout(() => { pending.delete(id); reject(Error(method + ' timeout')); }, 15000); pending.set(id, { resolve: (v: any) => { clearTimeout(timer); resolve(v); }, reject: (e: Error) => { clearTimeout(timer); reject(e); } }); ws!.send(JSON.stringify({ id, method, params })); });
  await send('session.new', { capabilities: {} });
  const { context } = await send('browsingContext.create', { type: 'tab' });
  async function evaluate(expression: string) { const r = await send('script.evaluate', { expression, target: { context }, awaitPromise: true }); if (r.type === 'exception') throw Error(JSON.stringify(r)); return r.result.value; }
  async function click(label: string) { await evaluate(`(() => { const element = Array.from(document.querySelectorAll('button,a,summary')).find(el => el.getAttribute('aria-label') === ${JSON.stringify(label)} || el.textContent.trim() === ${JSON.stringify(label)}); if (!element) throw new Error(${JSON.stringify('Missing control: ' + label)}); element.click(); return true; })()`); }
  async function source(value: string) { await click('Recolher painel de execução').catch(() => {}); await evaluate(`(() => { const content = document.querySelector('.cm-content'); content.focus(); window.getSelection().selectAllChildren(content); document.execCommand('insertText', false, ${JSON.stringify(value)}); return true; })()`); }
  await mkdir('.taste-skill', { recursive: true });
  await send('browsingContext.setViewport', { context, viewport: { width: 1440, height: 900 }, devicePixelRatio: 1 });
  await send('browsingContext.navigate', { context, url: 'http://127.0.0.1:5174', wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".terminal-cursor"))'), 'landing');
  assert.equal(await evaluate('getComputedStyle(document.querySelector(".terminal-cursor")).animationName'), 'cursor-blink');
  const landing = await send('browsingContext.captureScreenshot', { context, origin: 'document' });
  await writeFile('.taste-skill/workspace-landing.png', Buffer.from(landing.data, 'base64'));
  await click('Abrir plataforma');
  await until(() => evaluate('Boolean(document.querySelector(".access-form"))'), 'access screen');
  await click('Continuar sem conta');
  // This regression exercises the preserved HTTP integration, not the visual simulation.
  await send('browsingContext.navigate', { context, url: 'http://127.0.0.1:5174/workspace?experience=integrated', wait: 'complete' });
  await until(() => evaluate('Boolean(document.querySelector(".cm-content"))'), 'workspace');
  await source('var valor: numero\nleia valor\nescreva \"Dobro: ${valor * 2}\"');
  await click('Expandir navegação');
  await click('Abrir painel de execução');
  await click('Adicionar entrada');
  await evaluate(`const input = document.querySelector('textarea'); Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(input, '5'); input.dispatchEvent(new Event('input', {bubbles:true})); true`);
  await click('▶ Executar');
  await until(() => evaluate('document.querySelector(".ws-output")?.textContent === "Dobro: 10\\n"'), 'real API output');
  await click('Código e entradas desta saída');
  assert((await evaluate('document.querySelector(".execution-flow-snapshot").textContent')).includes('Dobro:'));
  await click('Passo a passo');
  assert.equal(await evaluate('document.querySelector(".execution-trace-progress span").textContent.startsWith("Passo 1 de ")'), true);
  assert.equal(await evaluate('document.querySelectorAll(".ws-execution-header").length'), 1);
  assert.equal(await evaluate('document.querySelector(".execution-trace-direction").closest("#execution-panel")?.id'), 'execution-panel');
  await click('Próximo');
  assert.equal(await evaluate('document.querySelector(".execution-trace-select select").value'), '1');
  const steps = await send('browsingContext.captureScreenshot', { context, origin: 'document' });
  await writeFile('.taste-skill/workspace-steps.png', Buffer.from(steps.data, 'base64'));
  await click('Console');
  for (const width of [1440, 1280, 768, 390]) {
    await send('browsingContext.setViewport', { context, viewport: { width, height: 900 }, devicePixelRatio: 1 });
    assert.equal(await evaluate('document.documentElement.scrollWidth <= innerWidth'), true);
    await until(() => evaluate(`Math.abs(document.querySelector('.ws-sidebar').getBoundingClientRect().width - ${width <= 600 ? 56 : width <= 900 ? 180 : 208}) < 1`), 'sidebar transition settled');
    const shot = await send('browsingContext.captureScreenshot', { context, origin: 'document' });
    await writeFile(`.taste-skill/workspace-${width}.png`, Buffer.from(shot.data, 'base64'));
  }
  await send('browsingContext.setViewport', { context, viewport: { width: 1280, height: 760 }, devicePixelRatio: 1 });
  await click('Recolher navegação');
  assert.equal(await evaluate('document.querySelector(".cm-content").textContent.includes("Dobro:")'), true);
  await evaluate(`const separator = document.querySelector('[role=separator]'); separator.focus(); separator.dispatchEvent(new KeyboardEvent('keydown', {key:'ArrowLeft', bubbles:true})); true`);
  assert.equal(await evaluate('document.querySelector("[role=separator]").getAttribute("aria-valuenow")'), '392');
  await click('Recolher painel de execução'); await click('Abrir painel de execução');
  assert.equal(await evaluate('document.querySelector(".cm-content").textContent.includes("Dobro:")'), true);
  await source('escreva desconhecido'); await click('▶ Executar');
  await until(() => evaluate('Boolean(document.querySelector(".ws-diagnostic-group"))'), 'diagnostic');
  await evaluate('document.querySelector(".ws-diagnostic-group button").click(); true');
  assert.equal(await evaluate('document.activeElement.classList.contains("cm-content")'), true);
  await source('var valor: numero\nleia valor\nescreva valor'); await click('Abrir painel de execução'); await click('Console'); await click('Remover entrada 1'); await click('▶ Executar');
  await until(() => evaluate('document.querySelector(".execution-error")?.textContent.includes("Faltou um valor")'), 'input exhausted');
  await evaluate('window.originalFetch = window.fetch; window.fetch = async () => { throw new TypeError("offline"); }; true');
  await click('▶ Executar'); await until(() => evaluate('document.querySelector(".ws-notice")?.textContent.includes("conectar")'), 'connection error');
  await evaluate('window.fetch = (_, options) => new Promise((resolve,reject) => { window.pendingSignal=options.signal; options.signal.addEventListener("abort",()=>reject(new DOMException("Aborted","AbortError"))); }); true');
  await click('▶ Executar'); await until(() => evaluate('Boolean(window.pendingSignal)'), 'pending request');
  await click('Cancelar requisição');
  assert.equal(await evaluate('window.pendingSignal.aborted'), true);
  assert.equal(await evaluate('document.querySelector(".ws-notice").textContent.includes("Não foi recebida confirmação")'), true);
  await evaluate('window.fetch = window.originalFetch; true');
  await click('Caminho, voltar à página inicial');
  await until(() => evaluate('Boolean(document.querySelector(".landing"))'), 'return landing');
  console.log('PASS Firefox + HTTP real: landing, code/inputs, Dobro: 10, snapshots, diagnostics/position, input exhausted, connection failure, cancel request, panel toggle/keyboard resize, sidebar, 1440/1280/768/390 and return landing.');
  await send('session.end', {});
} finally { ws?.close(); browser.kill(); await browser.exited; await rm(profile, { recursive: true, force: true }); }
