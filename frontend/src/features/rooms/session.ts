import { roomRequest, RoomError, type Membership, type RoomState } from '../../room-client';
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
type WorkspaceState = { room: RoomState; inputs: SharedInputs; execution: RoomExecutionStatus | null };
type Collaboration = typeof import('./replica');
type RoomReplica = ReturnType<Collaboration['createRoomReplica']>;

export class RoomSession {
  private state: State = { membership:null, room:null, role:'aluno', creator:false, connection:'Desconectado', busy:false, message:'', closed:false, blocked:false, rejected:null, draft:{revision:0,items:[],dirty:false,conflict:false}, status:null, execution:emptyExecution(), generation:0 };
  private listeners = new Set<() => void>();
  private lifetime = new AbortController(); private timer: ReturnType<typeof setTimeout> | null = null;
  private polling?: AbortSignal;
  private stopped = false; private activity = 0; private inputEdits = 0; private nextID = 1;
  private collaboration?: Collaboration;
  private replica: RoomReplica | null = null;

  constructor(
    private request = roomRequest,
    private connect?: Collaboration['connectRoom'],
    private loadCollaboration: () => Promise<Collaboration> = () => import('./replica'),
  ) {}

  get doc() { return this.replica?.doc ?? null; }
  get provider() { return this.replica?.provider ?? null; }
  get editorBinding() { return this.replica?.editor; }

  mount = () => { this.stopped=false; if(this.lifetime.signal.aborted)this.lifetime=new AbortController(); };
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => { this.listeners.delete(fn); }; };
  getSnapshot = () => this.state;
  private patch(value: Partial<State>) {
    if (this.stopped || !Object.entries(value).some(([key, next]) => this.state[key as keyof State] !== next)) return;
    this.state = { ...this.state, ...value };
    this.listeners.forEach(fn => fn());
  }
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
  private releaseMembership(membership: Membership) {
    void this.request('/api/rooms/' + encodeURIComponent(membership.roomId) + '/leave', {
      method: 'POST', keepalive: true, headers: { Authorization: 'Bearer ' + membership.resumeToken },
    }).catch(() => {});
  }

  abandon = () => {
    if (!this.state.closed) return;
    if (this.state.membership) this.releaseMembership(this.state.membership);
    this.reset();
  };

  async enter(name: string, role: Role, accessCode?: string) {
    if (this.state.busy || this.state.membership) return;
    const signal = this.lifetime.signal;
    this.patch({ busy: true, message: '', closed: false });
    let membership: Membership | undefined;
    try {
      const collaboration = this.collaboration ?? await this.loadCollaboration();
      signal.throwIfAborted();
      this.collaboration = collaboration;
      const creator = accessCode === undefined;
      const joined = await this.request<Membership>(creator ? '/api/rooms' : '/api/rooms/join', {
        method: 'POST', signal, headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(creator ? { name } : { name, accessCode }),
      });
      membership = creator ? joined : { ...joined, accessCode };
      signal.throwIfAborted();
      this.createReplica(collaboration, membership, role, creator);
      void this.refresh();
    } catch (error) {
      if (membership && this.state.membership !== membership) this.releaseMembership(membership);
      if (!signal.aborted) this.error(error);
    } finally {
      if (signal === this.lifetime.signal) this.patch({ busy: false });
    }
  }

  private createReplica(collaboration: Collaboration, membership: Membership, role: Role, creator: boolean) {
    const base = `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}`;
    const replica = collaboration.createRoomReplica(base, membership, this.connect);
    this.destroyReplica();
    this.replica = replica;
    const { provider } = replica;
    provider.awareness.setLocalStateField('user', {
      name: membership.name, color: membership.color, colorLight: membership.color + '33',
    });
    provider.on('status', ({ status }: { status: string }) => {
      if (this.replica !== replica) return;
      this.patch({ connection: status === 'connected' ? 'Sincronizando' : status === 'connecting' ? 'Conectando' : 'Desconectado' });
    });
    provider.on('sync', (synced: boolean) => {
      if (this.replica === replica) this.patch({ connection: synced ? 'Conectado' : 'Sincronizando' });
    });
    provider.on('connection-close', () => {
      if (this.replica !== replica) return;
      const rejected = collaboration.rejectedRoomText(provider);
      if (rejected !== undefined) this.patch({
        rejected, blocked: true, connection: 'Alteração recusada',
        message: 'A alteração não foi aceita. Copie seu texto antes de recarregar o estado da sala.',
      });
    });
    this.patch({ membership, role, creator, generation: this.state.generation + 1, connection: 'Conectando', blocked: false, message: '' });
    provider.connect();
  }

  private destroyReplica() {
    const replica = this.replica;
    this.replica = null;
    replica?.provider.destroy();
    replica?.doc.destroy();
  }

  recover = () => {
    const { membership, closed, role, creator } = this.state;
    if (!this.collaboration || !membership || closed) return;
    try {
      this.createReplica(this.collaboration, membership, role, creator);
    } catch (error) {
      this.error(error);
    }
  };

  disconnect = () => { this.provider?.disconnect(); this.patch({ connection: 'Desconectado' }); };

  reconnect = () => {
    const provider = this.provider;
    if (!this.collaboration || !provider || this.state.blocked || this.state.closed) return;
    this.patch({ connection: 'Reconectando' });
    this.collaboration.reconnectRoom(provider);
  };

  private closed(room = this.state.room) {
    this.provider?.disconnect();
    this.patch({ room, closed: true, connection: 'Sala encerrada' });
  }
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
    try{const status=await this.api<RoomExecutionStatus>('/executions','POST',{expectedSource:this.doc!.getText('source').toString(),inputsRevision:this.state.draft.revision});this.activity++;this.patch(this.statusUpdate(status));}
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
      this.patch({
        draft: mergeInputs(this.state.draft, result.inputs, this.nextInputID),
        ...this.statusUpdate(result.execution),
      });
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
  async cancel() {
    const previous = this.state.status;
    if (!previous || previous.state === 'finished') return;
    const { id } = previous;
    this.activity++;
    try {
      const status = await this.api<RoomExecutionStatus>(`/executions/${encodeURIComponent(id)}/cancel`, 'POST');
      if (this.state.status?.id === id && this.state.status.state !== 'finished') {
        this.activity++;
        this.patch(this.statusUpdate(status));
      }
    } catch (e) { this.error(e); }
  }

  private statusUpdate(status: RoomExecutionStatus | null): Partial<State> {
    const previous = this.state.status;
    if (!status) return previous ? { status: null, execution: emptyExecution() } : {};
    const sameRun = previous?.id === status.id;
    if (sameRun && previous.state === status.state && previous.finishedAt === status.finishedAt &&
      previous.cancellationReason === status.cancellationReason) return {};
    const execution = sameRun ? this.state.execution : emptyExecution();
    return { status, execution: status.state === 'finished' ? execution : { ...execution, phase: 'running' } };
  }

  async refresh() {
    const signal = this.lifetime.signal;
    if (this.polling === signal || !this.state.membership || this.stopped || this.state.closed) return;
    this.polling = signal;
    const activity = this.activity;
    try {
      const { room, inputs, execution } = await this.api<WorkspaceState>('/workspace');
      if (this.state.closed) return;
      if (room.state && room.state !== 'open') {
        this.closed(room);
        return;
      }
      this.patch({
        room: JSON.stringify(room) === JSON.stringify(this.state.room) ? this.state.room : room,
        draft: mergeInputs(this.state.draft, inputs, this.nextInputID),
        ...(activity === this.activity ? this.statusUpdate(execution) : {}),
      });
      if (activity !== this.activity || execution?.state !== 'finished' || this.state.execution.phase === 'finished') return;
      const value = roomExecutionDetails(await this.api<RoomExecutionDetails>(`/executions/${encodeURIComponent(execution.id)}`));
      if (activity === this.activity && !this.state.closed && this.state.status?.id === value.status.id) {
        this.patch({ execution: {
          phase: 'finished',
          snapshot: { source: value.snapshot.source, inputs: [...value.snapshot.inputs] },
          result: value.result,
          message: '',
        } });
      }
    } catch (error) {
      if (!signal.aborted) this.error(error);
    } finally {
      if (this.polling === signal) this.polling = undefined;
      if (!signal.aborted && !this.stopped && this.state.membership && !this.state.closed) {
        if (this.timer) clearTimeout(this.timer);
        this.timer = setTimeout(() => void this.refresh(), 1000);
      }
    }
  }
  async leave(){if(this.state.busy)return;this.patch({busy:true});try{await this.api('/leave','POST');this.reset();}catch(e){this.error(e);this.patch({busy:false});}}
  private reset(){this.activity++;this.lifetime.abort();this.lifetime=new AbortController();if(this.timer)clearTimeout(this.timer);this.destroyReplica();this.patch({membership:null,room:null,status:null,execution:emptyExecution(),busy:false,closed:false,blocked:false,rejected:null,message:'',draft:{revision:0,items:[],dirty:false,conflict:false},generation:this.state.generation+1});}
  destroy = () => {this.stopped=true;this.activity++;this.lifetime.abort();if(this.timer)clearTimeout(this.timer);this.destroyReplica();this.listeners.clear();};
}
