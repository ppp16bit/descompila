import { test, expect } from 'bun:test';
import { RoomSession, roleLabel } from '../src/features/rooms/session';
import type { roomRequest, connectRoom } from '../src/room-client';
import { RoomError } from '../src/room-client';
const deferred=<T>()=>{let resolve!:(value:T)=>void;const promise=new Promise<T>(r=>resolve=r);return {resolve,promise};};
function fixture(){
 Object.defineProperty(globalThis,'location',{value:{protocol:'http:',host:'localhost'},configurable:true});
 const events=new Map<string,Function[]>();let destroyed=0;let disconnected=0;let roomGate:ReturnType<typeof deferred<unknown>>|null=null;
 const calls:{path:string;options:RequestInit}[]=[];
 const membership={roomId:'r',instanceId:'i',participantId:'p',resumeToken:'secret',name:'Ana',color:'#78824b'};
 let statusGate:ReturnType<typeof deferred<any>>|null=null;const statusRead=deferred<void>();let saveGate:ReturnType<typeof deferred<any>>|null=null;
 let revision=0;let inputs:string[]=[];let status:any=null;let failSave=false;
 const provider={awareness:{setLocalStateField(){}},on(name:string,fn:Function){events.set(name,[...(events.get(name)??[]),fn]);},connect(){events.get('sync')?.forEach(fn=>fn(true));},disconnect(){disconnected++;},destroy(){destroyed++;}};
 const request=async(path:string,options:RequestInit={})=>{calls.push({path,options});
  if(path==='/api/rooms')return{...membership,accessCode:'ABCD'};
  if(path==='/api/rooms/join')return membership;
  if(path==='/api/rooms/r'){if(roomGate)return roomGate.promise;return{...membership,accessCode:'ABCD',source:'',participants:[{participantId:'p',name:'Ana',connected:true,color:'#78824b'}]};}
  if(path.endsWith('/inputs')){if(options.method==='PUT'){if(saveGate)return saveGate.promise;if(failSave)throw new RoomError('Conflito',409,'inputs_revision_conflict');const body=JSON.parse(options.body as string);inputs=body.inputs;revision++;}return{revision,inputs};}
  if(path.endsWith('/executions')){if(options.method!=='POST'&&statusGate){statusRead.resolve();return statusGate.promise;}if(options.method==='POST')status={id:'new',state:'running',participantId:'p',participantName:'Ana',createdAt:'now',finishedAt:null};return options.method==='POST'?status:{execution:status};}
  if(path.endsWith('/cancel'))return{...status,state:'cancelling'};
  return undefined;
 };
 const session=new RoomSession(request as typeof roomRequest,(()=>provider) as unknown as typeof connectRoom);
 return{session,calls,provider,statusRead,set statusGate(value:ReturnType<typeof deferred<any>>){statusGate=value;},set saveGate(value:ReturnType<typeof deferred<any>>){saveGate=value;},get destroyed(){return destroyed;},get disconnected(){return disconnected;},set gate(value:ReturnType<typeof deferred<unknown>>){roomGate=value;},conflict(){failSave=true;}};
}
test('criação e entrada usam contrato atual, papel apenas local, saída destrói conexão',async()=>{
 const f=fixture();try{await f.session.enter('Ana','professor');expect(f.calls[0].path).toBe('/api/rooms');expect(JSON.parse(f.calls[0].options.body as string)).toEqual({name:'Ana'});expect(f.calls.some(call=>call.path==='/api/rooms/join')).toBe(false);expect(f.session.getSnapshot().creator).toBe(true);expect(roleLabel(f.session.getSnapshot().role)).toBe('Professor');expect(f.session.getSnapshot().connection).toBe('Conectado');await f.session.leave();expect(f.session.getSnapshot().membership).toBeNull();expect(f.destroyed).toBe(1);}finally{f.session.destroy();}
 const g=fixture();try{await g.session.enter('Ana','aluno','CODE');expect(g.calls[0].path).toBe('/api/rooms/join');expect(g.session.getSnapshot().creator).toBe(false);expect(roleLabel(g.session.getSnapshot().role)).toBe('Aluno');}finally{g.session.destroy();}
});
test('entradas preservam vazio e Unicode; conflito preserva rascunho; execução captura Y.Text',async()=>{
 const f=fixture();try{await f.session.enter('Ana','aluno','CODE');
 f.session.editInputs([{id:1,value:''},{id:2,value:' á\n😀 '}]);await f.session.saveInputs();expect(f.session.getSnapshot().draft.items.map(i=>i.value)).toEqual(['',' á\n😀 ']);
 f.session.doc!.getText('source').insert(0,'escreva 2');await f.session.execute();
 expect(JSON.parse(f.calls.find(c=>c.path.endsWith('/executions')&&c.options.method==='POST')!.options.body as string)).toEqual({expectedSource:'escreva 2',inputsRevision:1});
 await f.session.cancel();expect(f.session.getSnapshot().status?.state).toBe('cancelling');expect(f.session.canExecute()).toBe(false);
 f.conflict();f.session.editInputs([{id:3,value:'rascunho'}]);await f.session.saveInputs();expect(f.session.getSnapshot().draft.conflict).toBe(true);expect(f.session.getSnapshot().draft.items[0].value).toBe('rascunho');
 }finally{f.session.destroy();}
});
test('desmontar aborta polling pendente, destrói WebSocket e ignora resposta atrasada',async()=>{
 const f=fixture(),gate=deferred<unknown>();f.gate=gate;
 await f.session.enter('Ana','aluno','CODE');const signal=f.calls.find(c=>c.path==='/api/rooms/r')!.options.signal!;
 f.session.destroy();expect(signal.aborted).toBe(true);expect(f.destroyed).toBe(1);
 gate.resolve({roomId:'old',participants:[]});await gate.promise;await Promise.resolve();expect(f.session.getSnapshot().room).toBeNull();
});

test('polling anterior ao início não substitui execução recém-admitida',async()=>{
 const f=fixture(),gate=deferred<any>();f.statusGate=gate;
 try{await f.session.enter('Ana','aluno','CODE');await f.statusRead.promise;await f.session.execute();
 expect(f.session.getSnapshot().status?.id).toBe('new');gate.resolve({execution:{id:'old',state:'finished'}});await gate.promise;await Promise.resolve();
 expect(f.session.getSnapshot().status?.id).toBe('new');expect(f.session.getSnapshot().execution.result).toBeNull();
 }finally{f.session.destroy();}
});
test('edições durante o compartilhamento permanecem pendentes após salvar o snapshot anterior',async()=>{
 const f=fixture(),gate=deferred<any>();f.saveGate=gate;
 try{await f.session.enter('Ana','aluno','CODE');f.session.editInputs([{id:1,value:'A'}]);const saving=f.session.saveInputs();
 f.session.editInputs([{id:1,value:'B'}]);gate.resolve({revision:1,inputs:['A']});await saving;
 expect(f.session.getSnapshot().draft.items[0].value).toBe('B');expect(f.session.getSnapshot().draft.dirty).toBe(true);expect(f.session.getSnapshot().draft.revision).toBe(1);
 }finally{f.session.destroy();}
});
test('código inválido, sala expirada e limite de participantes mostram erros sem admissão',async()=>{
 for(const [status,code] of [[404,'room_not_found'],[429,'room_limit_exceeded']] as const){
 const session=new RoomSession((async()=>{throw new RoomError('Não foi possível entrar',status,code);}) as typeof roomRequest);
 try{await session.enter('Ana','aluno','BAD');expect(session.getSnapshot().membership).toBeNull();expect(session.getSnapshot().busy).toBe(false);expect(session.getSnapshot().message).toBe('Não foi possível entrar');}finally{session.destroy();}
 }
});
