import * as Y from 'yjs';
import { connectRoom, reconnectRoom, rejectedRoomText, roomRequest, RoomError, type Membership, type RoomState } from '../../room-client';
import { inputsDraft, mergeInputs, roomExecutionDetails, type InputsDraft, type SharedInputs, type RoomExecutionStatus, type RoomExecutionDetails } from '../../room-execution-client';
import { validateExecutionPayload, type ProgramInput } from '../../execution';
import type { ExecutionState } from '../execution/session';
export type Role = 'professor' | 'aluno';
export const roleLabel = (role: Role) => role === 'professor' ? 'Professor' : 'Aluno';
const emptyExecution = (): ExecutionState => ({ phase:'idle', result:null, snapshot:null, message:'' });
type State = {
  membership: Membership | null; room: RoomState | null; role: Role; creator: boolean;
  connection: string; busy: boolean; message: string; closed: boolean; blocked: boolean; rejected: string | null;
  draft: InputsDraft; status: RoomExecutionStatus | null; execution: ExecutionState; generation: number;
};
export class RoomSession {
  private state: State = { membership:null, room:null, role:'aluno', creator:false, connection:'Desconectado', busy:false, message:'', closed:false, blocked:false, rejected:null, draft:{revision:0,items:[],dirty:false,conflict:false}, status:null, execution:emptyExecution(), generation:0 };
  private listeners = new Set<() => void>();
  private lifetime = new AbortController(); private timer: ReturnType<typeof setTimeout> | null = null;
  private runningPoll = false; private stopped = false; private activity = 0; private inputEdits = 0; private nextID = 1;
  doc: Y.Doc | null = null; provider: ReturnType<typeof connectRoom> | null = null;
  constructor(private request = roomRequest, private connect = connectRoom) {}
  mount = () => { this.stopped=false; if(this.lifetime.signal.aborted)this.lifetime=new AbortController(); };
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => { this.listeners.delete(fn); }; };
  getSnapshot = () => this.state;
  private patch(value: Partial<State>) { if (!this.stopped) { this.state={...this.state,...value}; this.listeners.forEach(fn=>fn()); } }
  private error(error: unknown) {
    if (this.stopped || this.lifetime.signal.aborted || (error instanceof DOMException && error.name==='AbortError')) return;
    if (this.state.membership && error instanceof RoomError &&
      (error.status===401 || error.code==='room_closed' || (error.status===404&&error.code==='room_not_found'))) this.closed();
    this.patch({message: error instanceof RoomError ? error.message : 'Não foi possível conectar. Confira a conexão e tente novamente.'});
  }
  private async api<T>(suffix: string, method='GET', body?: unknown): Promise<T> {
    const m=this.state.membership!;
    const signal=this.lifetime.signal;
    const result=await this.request<T>(`/api/rooms/${encodeURIComponent(m.roomId)}${suffix}`, {method,signal:this.lifetime.signal,headers:{Authorization:`Bearer ${m.resumeToken}`,...(body!==undefined?{'Content-Type':'application/json'}:{})},...(body!==undefined?{body:JSON.stringify(body)}:{})});
    signal.throwIfAborted(); return result;
  }
  cancelEntry = () => { if(!this.state.membership){this.lifetime.abort();this.lifetime=new AbortController();this.patch({busy:false,message:''});} };
  abandon = () => {
    if (!this.state.closed) return;
    const membership = this.state.membership;
    if (membership) {
      void this.request('/api/rooms/' + encodeURIComponent(membership.roomId) + '/leave', {
        method: 'POST', keepalive: true, headers: { Authorization: 'Bearer ' + membership.resumeToken },
      }).catch(() => {});
    }
    this.reset();
  };
  async enter(name: string, role: Role, accessCode?: string) {
    if (this.state.busy || this.state.membership) return;
    const signal=this.lifetime.signal;
    this.patch({busy:true,message:'',closed:false});
    try {
      const creator=accessCode===undefined;
      const created=creator?await this.request<{accessCode:string}>('/api/rooms',{method:'POST',signal}):null;
      signal.throwIfAborted();
      const code=created?.accessCode ?? accessCode!;
      const joined=await this.request<Membership>('/api/rooms/join',{method:'POST',signal:this.lifetime.signal,headers:{'Content-Type':'application/json'},body:JSON.stringify({name,accessCode:code})});
      signal.throwIfAborted(); if(this.stopped)return;
      this.patch({membership:{...joined,accessCode:code},role,creator}); this.createReplica(); void this.refresh();
    } catch(e){if(!signal.aborted)this.error(e);} finally{if(signal===this.lifetime.signal)this.patch({busy:false});}
  }
  private createReplica() {
    this.provider?.destroy(); this.doc?.destroy();
    const doc=new Y.Doc(); const base=`${location.protocol==='https:'?'wss:':'ws:'}//${location.host}`;
    const provider=this.connect(base,this.state.membership!,doc); this.doc=doc;this.provider=provider;
    provider.awareness.setLocalStateField('user',{name:this.state.membership!.name,color:this.state.membership!.color,colorLight:this.state.membership!.color+'33'});
    provider.on('status',({status}:{status:string})=>{if(this.provider===provider)this.patch({connection:status==='connected'?'Sincronizando':status==='connecting'?'Conectando':'Desconectado'});});
    provider.on('sync',(synced:boolean)=>{if(this.provider===provider)this.patch({connection:synced?'Conectado':'Sincronizando'});});
    provider.on('connection-close',()=>{if(this.provider!==provider)return;const rejected=rejectedRoomText(provider);if(rejected!==undefined)this.patch({rejected,blocked:true,connection:'Alteração recusada',message:'A alteração não foi aceita. Copie seu texto antes de recarregar o estado da sala.'});});
    this.patch({generation:this.state.generation+1,connection:'Conectando',blocked:false,message:''});provider.connect();
  }
  recover = () => { if(this.state.membership&&!this.state.closed)this.createReplica(); };
  disconnect = () => { this.provider?.disconnect();this.patch({connection:'Desconectado'}); };
  reconnect = () => { if(this.provider && !this.state.blocked && !this.state.closed){this.patch({connection:'Reconectando'});reconnectRoom(this.provider);} };
  private closed() { this.provider?.disconnect(); this.patch({closed:true,connection:'Sala encerrada'}); }
  async end() {
    const membership = this.state.membership;
    if (!membership || this.state.closed || this.state.busy) return false;
    const signal = this.lifetime.signal;
    this.patch({busy:true,message:''});
    try {
      await this.request('/api/rooms/' + encodeURIComponent(membership.roomId) + '/close', {method:'POST', signal});
      signal.throwIfAborted();
      this.closed();
      return true;
    } catch(error) {
      if (!signal.aborted) this.error(error);
      return false;
    } finally { if (!signal.aborted) this.patch({busy:false}); }
  }
  editInputs = (items:ProgramInput[]) => {this.inputEdits++;this.patch({draft:{...this.state.draft,items,dirty:true},message:''});};
  nextInputID = () => this.nextID++;
  private receiveInputs(value:SharedInputs){this.patch({draft:mergeInputs(this.state.draft,value,this.nextInputID)});}
  async reloadInputs(){const edits=this.inputEdits;try{const value=await this.api<SharedInputs>('/inputs');if(edits===this.inputEdits)this.patch({draft:inputsDraft(value,this.nextInputID),message:''});}catch(e){this.error(e);}}
  async saveInputs(){
    if(this.state.busy)return;
    const edits=this.inputEdits;const draft=this.state.draft, values=draft.items.map(i=>i.value);const issue=validateExecutionPayload({source:'',inputs:values});
    if(issue){this.patch({message:issue.message});return;}
    this.patch({busy:true,message:''});
    try{const value=await this.api<SharedInputs>('/inputs','PUT',{revision:draft.revision,inputs:values});
      if(this.inputEdits===edits)this.patch({draft:inputsDraft(value,this.nextInputID)});
      else this.patch({draft:{...this.state.draft,revision:value.revision,conflict:false}});
    }catch(e){if(e instanceof RoomError&&e.code==='inputs_revision_conflict')this.patch({draft:{...this.state.draft,conflict:true}});this.error(e);}finally{this.patch({busy:false});}
  }
  async execute(){
    if(!this.canExecute())return;
    this.activity++;this.patch({busy:true,message:''});
    try{const status=await this.api<RoomExecutionStatus>('/executions','POST',{expectedSource:this.doc!.getText('source').toString(),inputsRevision:this.state.draft.revision});this.activity++;this.receiveStatus(status);}
    catch(e){this.error(e);}finally{this.patch({busy:false});}
  }
  async provideInput(value: string, waitingFor?: string) {
    if (this.state.busy || this.state.closed || !this.state.membership) return false;
    if (waitingFor === undefined) {
      this.editInputs([...this.state.draft.items, { id: this.nextInputID(), value }]);
      await this.saveInputs();
      return true;
    }

    if (waitingFor !== this.state.status?.id) {
      this.patch({ message: 'A execução da sala mudou. Confira o resultado mais recente.' });
      return false;
    }
    if (!this.canExecute()) {
      this.patch({ message: 'Sincronize a sala e confira as entradas compartilhadas antes de responder.' });
      return false;
    }

    const signal = this.lifetime.signal;
    this.activity++;
    this.patch({ busy: true, message: '' });
    try {
      const result = await this.api<{ execution: RoomExecutionStatus; inputs: SharedInputs }>(
        `/executions/${encodeURIComponent(waitingFor)}/continue`, 'POST', { value },
      );
      this.activity++;
      this.receiveInputs(result.inputs);
      this.receiveStatus(result.execution);
      return true;
    } catch (error) {
      if (!signal.aborted) {
        if (error instanceof RoomError && (error.code === 'source_conflict' || error.code === 'inputs_revision_conflict')) {
          this.patch({ message: 'O código ou as entradas mudaram. Execute a versão atual antes de responder.' });
        } else {
          this.error(error);
        }
      }
      return false;
    } finally {
      if (!signal.aborted) this.patch({ busy: false });
    }
  }
  canExecute(){return !this.stopped&&!!this.doc&&!!this.state.membership&&!this.state.closed&&!this.state.blocked&&this.state.connection==='Conectado'&&!this.state.busy&&!this.state.draft.dirty&&!this.state.draft.conflict&&this.state.status?.state!=='running'&&this.state.status?.state!=='cancelling';}
  async cancel(){const id=this.state.status?.id;if(!id||this.state.status?.state==='finished')return;this.activity++;
    try{const status=await this.api<RoomExecutionStatus>(`/executions/${encodeURIComponent(id)}/cancel`,'POST');if(this.state.status?.id===id)this.receiveStatus(status);}catch(e){this.error(e);}}
  private receiveStatus(status:RoomExecutionStatus|null){
    if(!status){this.patch({status:null,execution:emptyExecution()});return;}
    const different=this.state.status?.id!==status.id;
    this.patch({status,execution:different?{...emptyExecution(),phase:status.state==='finished'?'idle':'running'}:{...this.state.execution,phase:status.state==='finished'?this.state.execution.phase:'running'}});
  }
  async refresh(){
    if(this.runningPoll||!this.state.membership||this.stopped||this.state.closed)return;
    this.runningPoll=true;const activity=this.activity;
    try{
      const room=await this.api<RoomState>('');this.patch({room});
      if (room.state && room.state !== 'open') { this.closed(); return; }
      this.receiveInputs(await this.api<SharedInputs>('/inputs'));
      const {execution}=await this.api<{execution:RoomExecutionStatus|null}>('/executions');
      if(activity!==this.activity)return;
      this.receiveStatus(execution);
      if(execution?.state==='finished'&&!this.state.execution.result){
        const value=roomExecutionDetails(await this.api<RoomExecutionDetails>(`/executions/${encodeURIComponent(execution.id)}`));
        if(activity===this.activity&&this.state.status?.id===value.status.id)this.patch({execution:{phase:'finished',snapshot:{source:value.snapshot.source,inputs:[...value.snapshot.inputs]},result:value.result,message:''}});
      }
    }catch(e){this.error(e);}finally{this.runningPoll=false;if(!this.stopped&&this.state.membership&&!this.state.closed){if(this.timer)clearTimeout(this.timer);this.timer=setTimeout(()=>void this.refresh(),1000);}}
  }
  async leave(){if(this.state.busy)return;this.patch({busy:true});try{await this.api('/leave','POST');this.reset();}catch(e){this.error(e);this.patch({busy:false});}}
  private reset(){this.activity++;this.lifetime.abort();this.lifetime=new AbortController();if(this.timer)clearTimeout(this.timer);this.provider?.destroy();this.doc?.destroy();this.provider=null;this.doc=null;this.patch({membership:null,room:null,status:null,execution:emptyExecution(),busy:false,closed:false,blocked:false,rejected:null,message:'',draft:{revision:0,items:[],dirty:false,conflict:false},generation:this.state.generation+1});}
  destroy = () => {this.stopped=true;this.activity++;this.lifetime.abort();if(this.timer)clearTimeout(this.timer);this.provider?.destroy();this.doc?.destroy();this.listeners.clear();};
}
