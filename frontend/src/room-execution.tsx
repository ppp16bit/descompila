import { useEffect, useRef, useState } from 'react';
import { apiErrorMessage } from './api';
import { describeEvent } from './events';
import { MAX_INPUTS, MAX_REQUEST_BYTES, inputValues, moveProgramInput, RequestSequence, utf8Bytes, validateExecutionPayload } from './execution';
import { roomRequest, RoomError, type Membership } from './room-client';
import { inputsDraft, mergeInputs, roomExecutionDetails, RoomResultSelection, type InputsDraft, type SharedInputs, type RoomExecutionStatus, type RoomExecutionDetails } from './room-execution-client';

export function RoomExecutionPanel({ member, readSource, canExecute }: { member: Membership; readSource: () => string | null; canExecute: boolean }) {
  const [draft, setDraft] = useState<InputsDraft | null>(null);
  const draftRef = useRef<InputsDraft | null>(null);
  const nextId = useRef(0);
  const allocateId = () => ++nextId.current;
  const [status, setStatus] = useState<RoomExecutionStatus | null>(null);
  const [details, setDetails] = useState<RoomExecutionDetails | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const sequence = useRef(new RequestSequence());
  const selection = useRef(new RoomResultSelection());
  const abort = useRef(new AbortController());
  const path = `/api/rooms/${member.roomId}`;
  const options = () => ({ headers: { Authorization: `Bearer ${member.resumeToken}` }, signal: abort.current.signal });
  const replaceDraft = (value: InputsDraft) => { draftRef.current = value; setDraft(value); };
  function select(value: RoomExecutionStatus | null) {
    selection.current.select(value?.id ?? null); setStatus(value); setDetails(selection.current.details);
  }
  useEffect(() => {
    let alive = true;
    let timer: ReturnType<typeof setTimeout>;
    const controller = abort.current;
    const poll = async () => {
      if (!alive) return;
      if (!busyRef.current) {
        const ticket = sequence.current.start();
        try {
          const remote = await roomRequest<SharedInputs>(path + '/inputs', options());
          if (!alive || !sequence.current.isCurrent(ticket)) return;
          replaceDraft(draftRef.current ? mergeInputs(draftRef.current, remote, allocateId) : inputsDraft(remote, allocateId));
          const current = await roomRequest<{ execution: RoomExecutionStatus | null }>(path + '/executions', options());
          if (!alive || !sequence.current.isCurrent(ticket)) return;
          select(current.execution);
          if (current.execution?.state === 'finished' && !selection.current.details?.result) {
            const full = roomExecutionDetails(await roomRequest<unknown>(path + '/executions/' + current.execution.id, options()));
            if (alive && sequence.current.isCurrent(ticket) && selection.current.receive(full)) setDetails(full);
          }
        } catch (failure) {
          if (alive && sequence.current.isCurrent(ticket)) {
            if (failure instanceof RoomError && failure.code === 'room_execution_not_found') return;
            setError(failure instanceof Error ? failure.message : 'Falha ao consultar a sala.');
            if (failure instanceof RoomError && (failure.status === 401 || failure.status === 404 && failure.code === 'room_not_found')) alive = false;
          }
        } finally { if (alive) timer = setTimeout(poll, 700); }
      } else timer = setTimeout(poll, 700);
    };
    void poll();
    return () => { alive = false; clearTimeout(timer); controller.abort(); sequence.current.invalidate(); };
  }, [member.roomId, member.resumeToken]);

  function edit(items: InputsDraft['items']) {
    if (draftRef.current) replaceDraft({ ...draftRef.current, items, dirty: true });
  }
  async function action(task: () => Promise<void>) {
    if (busyRef.current) return;
    busyRef.current = true; setBusy(true); setError(''); sequence.current.invalidate();
    try { await task(); }
    catch (failure) {
      if (!abort.current.signal.aborted) {
        setError(failure instanceof Error ? failure.message : 'Falha de conexão.');
        if (failure instanceof RoomError && failure.code === 'inputs_revision_conflict' && draftRef.current)
          replaceDraft({ ...draftRef.current, conflict: true });
      }
    } finally { busyRef.current = false; if (!abort.current.signal.aborted) setBusy(false); }
  }
  function saveInputs() {
    if (!draft) return;
    const values = inputValues(draft.items);
    const issue = validateExecutionPayload({ source: '', inputs: values });
    const body = JSON.stringify({ revision: draft.revision, inputs: values });
    if (issue || utf8Bytes(body) > MAX_REQUEST_BYTES) { setError(issue?.message ?? 'O corpo HTTP excede 131.072 bytes.'); return; }
    void action(async () => {
      const remote = await roomRequest<SharedInputs>(path + '/inputs', { ...options(), method: 'PUT', headers: { ...options().headers, 'Content-Type': 'application/json' }, body });
      if (!abort.current.signal.aborted) replaceDraft(inputsDraft(remote, allocateId));
    });
  }
  function execute() {
    const expectedSource = readSource();
    if (!draft || draft.dirty || draft.conflict || expectedSource === null || !canExecute) return;
    const body = JSON.stringify({ expectedSource, inputsRevision: draft.revision });
    if (utf8Bytes(expectedSource) > 65_536 || utf8Bytes(body) > MAX_REQUEST_BYTES) { setError('O código ou o JSON completo excede a cota da API.'); return; }
    void action(async () => {
      const accepted = await roomRequest<RoomExecutionStatus>(path + '/executions', { ...options(), method: 'POST', headers: { ...options().headers, 'Content-Type': 'application/json' }, body });
      if (!abort.current.signal.aborted) select(accepted);
    });
  }
  const result = details?.result;
  const cancellationMessages: Record<string, string> = { cancelled: 'cancelamento solicitado', deadline_exceeded: 'prazo de dois segundos esgotado', room_expired: 'sala expirada', server_shutdown: 'servidor encerrando' };
  return <section aria-label="Execução compartilhada">
    <h2>Entradas compartilhadas</h2>
    <p>Cada item é entregue a um leia, na ordem da execução. Nenhum item significa []; um item vazio significa [""]. Salve antes de executar.</p>
    <p>Revisão {draft?.revision ?? '…'} — {draft?.dirty ? 'alterações locais não salvas' : 'entradas compartilhadas salvas'}</p>
    {draft?.conflict && <p role="alert">Conflito: outro participante alterou as entradas. Seu rascunho foi preservado; recarregue a versão compartilhada antes de salvar.</p>}
    <button disabled={!draft || busy || draft.items.length >= MAX_INPUTS} onClick={() => draft && edit([...draft.items, { id: allocateId(), value: '' }])}>Adicionar entrada</button>
    <ol>{draft?.items.map((item, index) => <li key={item.id}>
      <label>Entrada {index + 1}<textarea aria-label={`Entrada compartilhada ${index + 1}`} value={item.value} disabled={busy} onChange={event => edit(draft.items.map(value => value.id === item.id ? { ...value, value: event.target.value } : value))} /></label>
      <button disabled={busy || index === 0} onClick={() => edit(moveProgramInput(draft.items, item.id, -1))}>↑</button>
      <button disabled={busy || index === draft.items.length - 1} onClick={() => edit(moveProgramInput(draft.items, item.id, 1))}>↓</button>
      <button disabled={busy} onClick={() => edit(draft.items.filter(value => value.id !== item.id))}>Remover entrada {index + 1}</button>
    </li>)}</ol>
    <button disabled={!draft?.dirty || draft.conflict || busy} onClick={saveInputs}>Salvar entradas</button>{' '}
    <button disabled={busy} onClick={() => void action(async () => { const remote = await roomRequest<SharedInputs>(path + '/inputs', options()); if (!abort.current.signal.aborted) replaceDraft(inputsDraft(remote, allocateId)); })}>Descartar rascunho e recarregar entradas</button>
    <h2>Execução da sala</h2>
    <button disabled={!canExecute || !draft || draft.dirty || draft.conflict || busy || !!status && status.state !== 'finished'} onClick={execute}>Executar na sala</button>{' '}
    <button disabled={busy || !status || status.state === 'finished'} onClick={() => status && void action(async () => {
      const cancelled = await roomRequest<RoomExecutionStatus>(path + '/executions/' + status.id + '/cancel', { ...options(), method: 'POST' });
      if (!abort.current.signal.aborted && selection.current.id === cancelled.id) select(cancelled);
    })}>Cancelar execução</button>
    {' '}<button disabled={busy || !status} onClick={() => status && void action(async () => {
      const full = roomExecutionDetails(await roomRequest<unknown>(path + '/executions/' + status.id, options()));
      if (!abort.current.signal.aborted && selection.current.receive(full)) { select(full.status); setDetails(full); }
    })}>Consultar snapshot</button>
    <p data-testid="room-execution-status">{status ? `${status.id} — ${status.state === 'running' ? 'executando' : status.state === 'cancelling' ? 'cancelando' : 'finalizada'} — solicitante: ${status.participantName}` : 'Nenhuma execução nesta sala.'}</p>
    {status && <p>Início: {status.createdAt} {status.finishedAt && `— término: ${status.finishedAt}`} {status.cancellationReason && `— interrupção: ${cancellationMessages[status.cancellationReason] ?? 'informada pelo servidor'}`}</p>}
    {error && <p role="alert">{error}</p>}
    {result && <div data-testid="room-result">
      <p>{result.succeeded ? 'Execução concluída com sucesso.' : result.cancelled ? 'Execução cancelada ou prazo excedido.' : 'Execução concluída com falha.'}</p>
      {result.error && <p role="alert">{apiErrorMessage(result.error)}</p>}
      <p>{result.inputsConsumed} entradas consumidas; {result.inputsRemaining} restantes. Uma entrada entregue conta mesmo se a conversão falhar.</p>
      <h3>Saída compartilhada</h3><pre data-testid="room-output" style={{ whiteSpace: 'pre-wrap' }}>{result.output}</pre>
      <h3>Diagnósticos</h3>
      <ul>{([['Léxico', result.lexicalDiagnostics], ['Sintático', result.syntacticDiagnostics], ['Semântico', result.semanticDiagnostics], ['Execução', result.runtimeDiagnostics]] as const).flatMap(([stage, diagnostics]) => diagnostics.map((d, i) => <li key={stage + i}>{stage}: {d.message} — linha {d.line}, coluna {d.column}</li>))}</ul>
      <h3>Passo a passo</h3><ol>{result.events.map((event, index) => <li key={index}>{describeEvent(event)} — linha {event.position.line}, coluna {event.position.column}</li>)}</ol>
    </div>}
    {details && <details><summary>Snapshot executado ({details.status.id})</summary>
      <p>SHA-256: {details.snapshot.sourceHash} — revisão das entradas: {details.snapshot.inputsRevision}</p>
      <pre style={{ whiteSpace: 'pre-wrap' }}>{details.snapshot.source}</pre>
      <ol>{details.snapshot.inputs.map((value, index) => <li key={index}>{value === '' && <span>Entrada vazia</span>}<pre style={{ whiteSpace: 'pre-wrap' }}>{value}</pre></li>)}</ol>
    </details>}
  </section>;
}
