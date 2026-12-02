// Runs genuine Yjs + y-websocket clients against a race-instrumented Go process.
import * as Y from 'yjs';
import { WebsocketProvider } from 'y-websocket';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { strict as assert } from 'node:assert';
import { connectRoom, reconnectRoom, rejectedRoomText, type Membership } from '../src/room-client';
import { roomExecutionDetails, type RoomExecutionDetails, type RoomExecutionStatus } from '../src/room-execution-client';

const managed = process.argv.includes('--rooms');

const temporary = await mkdtemp(join(tmpdir(), 'caminho-interop-'));
const binary = join(temporary, 'proof');
const build = Bun.spawn(['go', 'build', '-race', '-o', binary, managed ? './cmd/api' : './cmd/collab-proof'], {
  cwd: new URL('../../backend/', import.meta.url).pathname,
  env: { ...process.env, GOCACHE: '/tmp/codex-go-cache' }, stdout: 'inherit', stderr: 'inherit',
});
if (await build.exited !== 0) throw new Error('Go build failed');
const server = Bun.spawn([binary, '-addr', '127.0.0.1:0', ...(managed ? ['-db', join(temporary,'api.db')] : [])], { stdout: 'pipe', stderr: 'pipe' });
let log = '';
let base = '';
const logReader = (async () => {
  for await (const chunk of server.stderr) {
    log += new TextDecoder().decode(chunk);
    base ||= log.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0] ?? '';
  }
})();

const clients: { doc: Y.Doc; text: Y.Text; provider: WebsocketProvider; membership?: Membership }[] = [];
const memberships: Membership[] = [];
const identities = new Map<string, {roomId: string; accessCode: string}>();
// Bounded condition polling: elapsed delay is never evidence of synchronization.
async function until(condition: () => boolean | Promise<boolean>, label: string, ms = 8000) {
  const deadline = performance.now() + ms;
  while (!await condition()) {
    if (performance.now() > deadline) throw new Error(`Timeout: ${label}\n${log}`);
    await new Promise(resolve => setTimeout(resolve, 10));
  }
}
async function client(room: string, resumed?: Membership) {
  const doc = new Y.Doc();
  const text = doc.getText('source');
  let provider: WebsocketProvider;
  let membership: Membership | undefined;
  if (managed) {
    let identity = identities.get(room);
    if (!identity) {
      const response = await fetch(base + '/api/rooms', { method: 'POST' }); assert.equal(response.status, 201);
      identity = await response.json(); identities.set(room, identity!);
    }
    if (resumed) membership = resumed;
    else {
      const response = await fetch(base + '/api/rooms/join', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({accessCode:identity!.accessCode,name:'Ana'}) });
      assert.equal(response.status,200);
      membership = {...await response.json(),accessCode:identity!.accessCode}; memberships.push(membership!);
    }
    provider = connectRoom(base.replace('http:','ws:'),membership!,doc);
    provider.awareness.setLocalStateField('user',{name:'untrusted name'});
    provider.connect();
  } else provider = new WebsocketProvider(base.replace('http:', 'ws:') + '/api/collab-proof/ws', room, doc, { disableBc: true });
  const c = { doc, text, provider, membership };
  clients.push(c);
  return c;
}
async function backend(room: string) {
  const identity=identities.get(room);
  const membership=memberships.find(p=>p.roomId===identity?.roomId);
  const response = managed ? await fetch(`${base}/api/rooms/${identity!.roomId}`,{headers:{Authorization:`Bearer ${membership!.resumeToken}`}}) : await fetch(`${base}/api/collab-proof/rooms/${room}`);
  if (!response.ok) return null;
  return (await response.json()).source as string;
}
async function converged(room: string, group: typeof clients) {
  await until(async () => {
    if (!group.every(c => c.provider.synced)) return false;
    const source = await backend(room);
    return group.every(c => c.text.toString() === source);
  }, `convergence ${room}`);
}
async function disconnected(group: typeof clients) {
  for (const c of group) c.provider.disconnect();
  await until(() => group.every(c => !c.provider.wsconnected), 'disconnected');
}
function reconnect(group: typeof clients) { for (const c of group) c.provider.connect(); }

try {
  await until(() => Boolean(base), 'server ready');
  const a = await client('shared'), b = await client('shared');
  await converged('shared', [a,b]);
  assert.equal(a.text.toString(), '');
  console.log('PASS 1: empty document');

  a.text.insert(0, 'primeiro');
  await converged('shared', [a,b]);
  b.text.insert(b.text.length, ' segundo');
  await converged('shared', [a,b]);
  assert.equal(await backend('shared'), 'primeiro segundo');
  console.log('PASS 2: both insert');

  await disconnected([a,b]);
  a.text.insert(0, 'A'); b.text.insert(0, 'B');
  reconnect([a,b]);
  await converged('shared', [a,b]);
  assert.match(a.text.toString(), /^(AB|BA)primeiro segundo$/);
  console.log('PASS 3: concurrent same position');

  await disconnected([a,b]);
  a.text.delete(0, 5); b.text.delete(2, 6); b.text.insert(2, 'sobreposto');
  reconnect([a,b]);
  await converged('shared', [a,b]);
  const overlap = a.text.toString();
  assert.equal(overlap, 'sobrepostoro segundo');
  console.log('PASS 4: overlapping deletes/insertion');

  const unicode = ' á é ç a\u0301 e\u0301 😀 👩🏽‍💻 世界\n';
  a.text.insert(a.text.length, unicode);
  await converged('shared', [a,b]);
  assert(a.text.toString().endsWith(unicode));
  console.log('PASS 5: composed/decomposed Unicode and emoji');

  await disconnected([b]);
  b.text.insert(b.text.length, 'offline');
  a.text.insert(0, 'online');
  reconnect([b]);
  await converged('shared', [a,b]);
  assert(a.text.toString().endsWith('offline'));
  assert(a.text.toString().startsWith('online'));
  console.log('PASS 6: offline edits + reconnect');

  const final = a.text.toString();
  for (let i=0; i<3; i++) {
    await disconnected([a,b]);
    assert.equal(await backend('shared'), final);
    reconnect([a,b]);
    await converged('shared', [a,b]);
    assert.equal(a.text.toString(), final);
  }
  console.log('PASS 7: repeated reconnect, all peers disconnected, no duplication');

  const isolated = await client('other');
  await converged('other', [isolated]);
  assert.equal(isolated.text.toString(), '');
  isolated.text.insert(0, 'outra sala');
  await converged('other', [isolated]);
  assert.equal(await backend('shared'), final);
  console.log('PASS 8: isolated rooms');
  assert.equal(await backend('shared'), a.text.toString());
  assert.equal(a.text.toString(), b.text.toString());
  console.log('PASS 9: clients == materialized Go');

  const editors = [await client('continuous'), await client('continuous')];
  await converged('continuous', editors);
  let acceptedUpdateBytes = 0, maximumMessage = 0, maximumState = 0;
  const restoreSends: (() => void)[] = [];
  for (const c of editors) {
    const socket = c.provider.ws!;
    const send = socket.send;
    // Observe the actual provider transport, including the sync envelope.
    socket.send = data => {
      const bytes = typeof data === 'string' ? new TextEncoder().encode(data).byteLength : data instanceof Blob ? data.size : data.byteLength;
      assert(bytes <= 256 * 1024, `outgoing message too large: ${bytes}`);
      maximumMessage = Math.max(maximumMessage, bytes);
      send.call(socket, data);
    };
    restoreSends.push(() => { socket.send = send; });
  }
  try {
    for (let i = 0; i < 72; i++) {
      const writer = editors[i % 2];
      const expected = `versão ${i}: á a\u0301 😀\n` + 'x'.repeat(32 * 1024);
      let update: Uint8Array | undefined;
      const capture = (bytes: Uint8Array, origin: unknown) => { if (origin === null) update = bytes; };
      writer.doc.on('update', capture);
      try {
        writer.doc.transact(() => {
          writer.text.delete(0, writer.text.length);
          writer.text.insert(0, expected);
        });
      } finally { writer.doc.off('update', capture); }
      assert(update, 'missing genuine local update');
      await converged('continuous', editors);
      assert.equal(await backend('continuous'), expected);
      acceptedUpdateBytes += update.byteLength;
      for (const c of editors) {
        const size = Y.encodeStateAsUpdate(c.doc).byteLength;
        maximumState = Math.max(maximumState, size);
        assert(size < 64 * 1024, `encoded state too large: ${size}`);
        assert.equal(c.text.toString(), expected);
        assert.equal(rejectedRoomText(c.provider), undefined);
      }
      if (i === 70) assert(acceptedUpdateBytes > 2 * 1024 * 1024, 'must cross 2 MiB before the final edit');
    }
    assert(maximumMessage > 32 * 1024, 'transport observation did not capture edits');
    assert(acceptedUpdateBytes > 2 * 1024 * 1024);
    console.log(`PASS continuous edits: ${acceptedUpdateBytes} accepted update bytes, maximum state ${maximumState}, maximum wire message ${maximumMessage}; clients == Go after every edit`);
  } finally { for (const restore of restoreSends) restore(); }
  await disconnected(editors);
  reconnect(editors);
  await converged('continuous', editors);
  console.log('PASS continuous edits: reconnect after more than 2 MiB without duplication');

  if (managed) {
    await until(()=>[...a.provider.awareness.getStates().values()].some(state=>state.user?.participantId===memberships[1].participantId && state.user?.name==='Ana'),'server-owned presence');
    assert.notEqual(memberships[0].participantId,memberships[1].participantId);
    assert.notEqual(memberships[0].resumeToken,memberships[1].resumeToken);
    const replacement = connectRoom(base.replace('http:','ws:'), memberships[0], a.doc);
    replacement.connect();
    await until(()=>replacement.synced && !a.provider.wsconnected,'replacement connected');
    a.provider.destroy(); a.provider=replacement;
    a.text.insert(0,'replacement');await converged('shared',[a,b]);
    const left=await fetch(`${base}/api/rooms/${memberships[1].roomId}/leave`,{method:'POST',headers:{Authorization:`Bearer ${memberships[1].resumeToken}`}});
    assert.equal(left.status,204);
    await until(()=>!b.provider.wsconnected,'explicit leave closes websocket');
    await until(()=>![...a.provider.awareness.getStates().values()].some(state=>state.user?.participantId===memberships[1].participantId),'leave removes cursor');
    assert.equal((await fetch(`${base}/api/rooms/${memberships[1].roomId}`,{headers:{Authorization:`Bearer ${memberships[1].resumeToken}`}})).status,401);
    console.log('PASS managed rooms: duplicate names, canonical presence, replacement, explicit leave');

    const large = await client('quota');
    await converged('quota', [large]);
    const unicode = ' á a\u0301 😀 👩🏽‍💻\n';
    large.text.insert(0, 'x'.repeat(63 * 1024) + unicode);
    await converged('quota', [large]);
    assert(Y.encodeStateAsUpdate(large.doc).byteLength < 64 * 1024);
    assert(Y.encodeStateAsUpdate(large.doc).byteLength > 62 * 1024);
    const newcomer = await client('quota');
    await converged('quota', [large, newcomer]);
    await disconnected([newcomer]);
    reconnect([newcomer]);
    await converged('quota', [large, newcomer]);
    console.log('PASS quotas: near-limit state received by newcomer and on reconnect');

    async function rejected(c: typeof large, offline: boolean, extra: string, expectedCode: number) {
      const accepted = await backend('quota');
      if (offline) await disconnected([c]);
      let closed = 0;
      c.provider.on('connection-close', event => { if (event) closed = event.code; });
      c.text.insert(c.text.length, extra);
      const local = c.text.toString();
      if (offline) reconnect([c]);
      await until(() => closed === expectedCode && rejectedRoomText(c.provider) !== undefined, 'explicit quota refusal');
      assert.equal(rejectedRoomText(c.provider), local);
      assert.equal(c.text.toString(), local);
      assert.equal(c.provider.shouldConnect, false);
      assert.equal(reconnectRoom(c.provider), false, 'old replica must not reconnect');
      assert.equal(c.provider.shouldConnect, false);
      assert.equal(await backend('quota'), accepted, 'refused candidate changed server');
      const fresh = await client('quota', c.membership);
      await converged('quota', [large, fresh]);
      assert.equal(fresh.text.toString(), accepted);
      assert.equal(rejectedRoomText(c.provider), local, 'copy survives fresh-replica recovery');
      assert.notEqual(fresh.doc.clientID, c.doc.clientID);
      assert.equal(fresh.provider.shouldConnect, true);
      return fresh;
    }
    const recovered = await rejected(newcomer, false, 'y'.repeat(4096), 4409);
    console.log('PASS quotas: online rejection preserves accepted state and local copy; fresh replica converges');
    const recoveredOffline = await rejected(recovered, true, 'z'.repeat(4096), 4409);
    console.log('PASS quotas: oversized offline state refuses once; no reconnect loop');
    const recoveredMessage = await rejected(recoveredOffline, true, 'w'.repeat(300 * 1024), 1009);
    console.log('PASS quotas: oversized wire message stops retry and recovers with a new replica');
    recoveredMessage.text.delete(0, 20);
    await converged('quota', [large, recoveredMessage]);
    assert(large.text.toString().endsWith(unicode));
    await disconnected([recoveredMessage]);
    reconnect([recoveredMessage]);
    await converged('quota', [large, recoveredMessage]);
    assert.equal(large.text.toString(), 'x'.repeat(63 * 1024 - 20) + unicode);
    console.log('PASS quotas: recovered replica deletes, preserves Unicode, reconnects without duplication');

    const runner = await client('execution'), observer = await client('execution');
    await converged('execution', [runner, observer]);
    const root = `${base}/api/rooms/${runner.membership!.roomId}`;
    const request = (c: typeof runner, route: string, method = 'GET', value?: unknown) => fetch(root + route, {
      method, headers: { Authorization: `Bearer ${c.membership!.resumeToken}`, ...(value === undefined ? {} : {'Content-Type':'application/json'}) },
      body: value === undefined ? undefined : JSON.stringify(value),
    });
    const source = 'var valor: numero\nleia valor\nescreva valor * 2';
    runner.text.insert(0, source); await converged('execution', [runner, observer]);
    const saved = await request(runner, '/inputs', 'PUT', { revision:0, inputs:['5'] }); assert.equal(saved.status,200);
    assert.deepEqual(await saved.json(), { revision:1, inputs:['5'] });
    assert.equal((await request(observer, '/inputs', 'PUT', { revision:0, inputs:['8'] })).status,409);
    assert.deepEqual(await (await request(observer,'/inputs')).json(),{ revision:1, inputs:['5'] });
    await disconnected([runner]);
    runner.text.insert(runner.text.length, '\n# edição offline');
    assert.equal((await request(runner, '/executions','POST',{expectedSource:runner.text.toString(), inputsRevision:1})).status,409);
    assert.deepEqual(await (await request(observer,'/executions')).json(),{ execution:null });
    reconnect([runner]); await converged('execution',[runner,observer]);
    const expected = runner.text.toString();
    const started = await request(runner,'/executions','POST',{expectedSource:expected,inputsRevision:1});
    assert.equal(started.status,202); const first: RoomExecutionStatus = await started.json();
    assert(started.headers.get('Location')!.endsWith(first.id));
    async function complete(c: typeof runner, id: string): Promise<RoomExecutionDetails> {
      await until(async()=> (await (await request(c,'/executions')).json()).execution?.state === 'finished','shared execution finished');
      const response = await request(c,'/executions/'+id); assert.equal(response.status,200);
      return roomExecutionDetails(await response.json());
    }
    // Subsequent changes belong only to the next snapshot.
    assert.equal((await request(observer,'/inputs','PUT',{revision:1,inputs:['8']})).status,200);
    runner.text.insert(runner.text.length,'\n# próxima execução'); await converged('execution',[runner,observer]);
    const firstResult = await complete(observer,first.id);
    assert.equal(firstResult.result!.output,'10\n'); assert.equal(firstResult.result!.succeeded,true);
    assert.equal(firstResult.result!.inputsConsumed,1); assert.equal(firstResult.result!.inputsRemaining,0);
    assert(firstResult.result!.events.length>0); assert.equal(firstResult.snapshot.source,expected);
    assert.deepEqual(firstResult.snapshot.inputs,['5']); assert.equal(firstResult.snapshot.inputsRevision,1);
    assert.deepEqual(await (await request(runner,'/executions/'+first.id)).json(),firstResult);
    const light = await (await request(observer,'/executions')).json();
    assert(!('snapshot' in light.execution)); assert(!('result' in light.execution));
    await disconnected([observer]); reconnect([observer]); await converged('execution',[runner,observer]);
    assert.deepEqual(await (await request(observer,'/executions/'+first.id)).json(),firstResult);
    const secondStart = await request(observer,'/executions','POST',{expectedSource:runner.text.toString(),inputsRevision:2});assert.equal(secondStart.status,202);
    const second: RoomExecutionStatus = await secondStart.json(); assert.notEqual(first.id,second.id);
    assert.equal((await request(runner,'/executions/'+first.id+'/cancel','POST')).status,404);
    assert.equal((await complete(runner,second.id)).result!.output,'16\n');
    runner.doc.transact(()=>{runner.text.delete(0,runner.text.length);runner.text.insert(0,'escreva "antes"\nvar valor: texto\nleia valor');});
    await converged('execution',[runner,observer]);
    assert.equal((await request(observer,'/inputs','PUT',{revision:2,inputs:[]})).status,200);
    const exhausted = await request(runner,'/executions','POST',{expectedSource:runner.text.toString(),inputsRevision:3});assert.equal(exhausted.status,202);
    const exhaustedResult=await complete(observer,(await exhausted.json()).id);
    assert.equal(exhaustedResult.result!.output,'antes\n');assert.equal(exhaustedResult.result!.error?.code,'input_exhausted');
    runner.doc.transact(()=>{runner.text.delete(0,runner.text.length);runner.text.insert(0,'escreva ausente');});
    await converged('execution',[runner,observer]);
    const invalid = await request(runner,'/executions','POST',{expectedSource:runner.text.toString(),inputsRevision:3});assert.equal(invalid.status,202);
    const invalidResult=await complete(observer,(await invalid.json()).id);
    assert.equal(invalidResult.result!.succeeded,false);assert(invalidResult.result!.semanticDiagnostics.length>0);
    console.log('PASS shared execution: input revisions, local/Go conflict, immutable snapshots, leia, shared results, reconnect, next run, stale cancel, partial output and language diagnostics');
  }
} finally {
  for (const c of clients) { c.provider.destroy(); c.doc.destroy(); }
  server.kill('SIGTERM');
  let timer: ReturnType<typeof setTimeout>;
  const exit = await Promise.race([server.exited, new Promise<never>((_, reject) => { timer = setTimeout(() => { server.kill('SIGKILL'); reject(new Error('shutdown timeout')); }, 8000); })]).finally(() => clearTimeout(timer!));
  await logReader;
  assert.equal(exit, 0, log);
  assert(!log.includes('DATA RACE'), log);
  await rm(temporary, { recursive: true });
}
