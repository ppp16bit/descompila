import { useEffect, useRef, useState } from 'react';
import { RoomError, roomMemberFetch, type Membership, type RoomAttachment, type RoomState } from '../../room-client';
import { Icon } from '../../components/ui/Icon';
import { AttachmentCard } from '../attachments/AttachmentCard';
import { attachmentIssue, attachmentTypes, attachmentURL, maxAttachmentFileBytes, maxAttachments, type AttachmentKind } from '../attachments/model';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import './room-attachments.css';

const categories = [
  { kind: 'image', label: 'Imagens', icon: 'image' },
  { kind: 'pdf', label: 'PDFs', icon: 'file' },
  { kind: 'link', label: 'Links', icon: 'link' },
] as const;

function attachmentActionError(error: unknown) {
  if (error instanceof RoomError) {
    if (!error.code && error.status === 413) return 'O arquivo excede o limite de envio deste servidor.';
    if (!error.code && error.status >= 500) return 'O servidor interrompeu a transferência. Tente novamente.';
    return error.message;
  }
  return 'Não foi possível concluir a transferência. Tente novamente.';
}

const noAttachments: readonly RoomAttachment[] = [];

type QueuedAttachment = { id: string; file: File };

function newAttachmentID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
}

function fileCount(count: number) {
  return count === 1 ? '1 arquivo' : `${count} arquivos`;
}

export function RoomAttachments({ membership, room }: { membership: Membership; room: RoomState | null }) {
  const items = room?.attachments ?? noAttachments;
  const capacity = room?.attachmentCapacity;
  const sharingAvailable = room?.attachments !== undefined;
  const sharingStatus = room ? 'Atualize a API em execução para compartilhar anexos.' : 'Carregando anexos da sala…';
  const [category, setCategory] = useState<AttachmentKind>('image');
  const [open, setOpen] = useState(false);
  const [url, setURL] = useState('');
  const [error, setError] = useState('');
  const [operation, setOperation] = useState('');
  const [completed, setCompleted] = useState('');
  const [queue, setQueue] = useState<QueuedAttachment[]>([]);
  const pending = useRef<AbortController | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const groups = {
    image: items.filter(item => item.kind === 'image'),
    pdf: items.filter(item => item.kind === 'pdf'),
    link: items.filter(item => item.kind === 'link'),
  };
  const recent = items.slice().reverse();
  const remainingAttachments = capacity?.remainingAttachments ?? Math.max(0, maxAttachments - items.length);
  const maxFileBytes = capacity?.maxFileBytes ?? maxAttachmentFileBytes;
  const roomFull = remainingAttachments === 0 || capacity?.remainingBytes === 0;

  useEffect(() => () => pending.current?.abort(), []);
  useEffect(() => {
    if (!items.length) return;
    setQueue(current => {
      const unsent = current.filter(entry => !items.some(item => item.id === entry.id));
      return unsent.length === current.length ? current : unsent;
    });
  }, [items]);

  async function transfer(status: string, action: (signal: AbortSignal) => Promise<void>) {
    if (pending.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    pending.current = controller;
    setError('');
    setCompleted('');
    setOperation(status);
    try {
      await action(signal);
    } catch (failure) {
      if (!signal.aborted) setError(attachmentActionError(failure));
    } finally {
      pending.current = null;
      if (!signal.aborted) setOperation('');
    }
  }

  function putAttachment(id: string, body: BodyInit, headers: HeadersInit, signal: AbortSignal) {
    const send = () => roomMemberFetch(membership, '/attachments/' + id, { method: 'PUT', body, headers, signal });
    return send().catch(error => {
      if (signal.aborted || !(error instanceof TypeError)) throw error;
      return send();
    });
  }

  function selectionIssue(files: File[]) {
    if (files.length > remainingAttachments) {
      return remainingAttachments === 0 ? 'A sala atingiu o limite de anexos.' :
        `A sala tem espaço para mais ${fileCount(remainingAttachments)}.`;
    }
    for (const file of files) {
      const issue = file.size === 0 ? 'O arquivo está vazio.' : attachmentIssue(file, maxFileBytes);
      if (issue) return `Revise o arquivo “${file.name}”. ${issue}`;
    }
    const bytes = files.reduce((size, file) => size + file.size, 0);
    if (capacity && bytes > capacity.remainingBytes) {
      return 'Os arquivos selecionados excedem o espaço restante na sala.';
    }
    return null;
  }

  function stageFiles(files: File[]) {
    if (!sharingAvailable || !files.length || pending.current) return;
    setCompleted('');
    const issue = selectionIssue([...queue.map(entry => entry.file), ...files]);
    setError(issue ?? '');
    if (issue) return;
    const additions = files.map(file => ({ id: newAttachmentID(), file }));
    setQueue(current => [...current, ...additions]);
  }

  function sendFiles() {
    if (!sharingAvailable || !queue.length || pending.current) return;
    const issue = selectionIssue(queue.map(entry => entry.file));
    if (issue) {
      setError(issue);
      return;
    }
    const batch = queue;
    void transfer('Enviando arquivos…', async signal => {
      let sent = 0;
      try {
        for (const { id, file } of batch) {
          setOperation(batch.length === 1 ? 'Enviando arquivo…' : `Enviando ${sent + 1} de ${batch.length} arquivos…`);
          await putAttachment(id, file, {
            'Content-Type': file.type, 'X-Attachment-Name': encodeURIComponent(file.name),
          }, signal);
          signal.throwIfAborted();
          sent++;
          setQueue(current => current.filter(entry => entry.id !== id));
        }
        setCategory(batch[0].file.type === 'application/pdf' ? 'pdf' : 'image');
        setCompleted(`${fileCount(sent)} ${sent === 1 ? 'enviado' : 'enviados'}.`);
      } catch (failure) {
        if (sent === 0 || signal.aborted) throw failure;
        setError(`${sent} de ${batch.length} arquivos enviados. ${attachmentActionError(failure)}`);
      }
    });
  }

  function addLink() {
    if (!sharingAvailable) return;
    const link = attachmentURL(url);
    if (!link) {
      setError('Informe um link começando com https:// ou http://.');
      return;
    }
    void transfer('Adicionando link…', async signal => {
      await putAttachment(newAttachmentID(), JSON.stringify({ url: link }), { 'Content-Type': 'application/json' }, signal);
      if (!signal.aborted) setURL('');
    });
  }

  function download(item: RoomAttachment) {
    void transfer('Baixando arquivo…', async signal => {
      const response = await roomMemberFetch(membership, '/attachments/' + encodeURIComponent(item.id), { signal });
      const data = await response.blob();
      signal.throwIfAborted();
      const address = URL.createObjectURL(data);
      const anchor = document.createElement('a');
      anchor.href = address;
      anchor.download = item.name;
      anchor.click();
      setTimeout(() => URL.revokeObjectURL(address), 1500);
    });
  }

  function remove(item: RoomAttachment) {
    void transfer('Removendo anexo…', async signal => {
      await roomMemberFetch(membership, '/attachments/' + encodeURIComponent(item.id), { method: 'DELETE', signal });
    });
  }

  function chooseCategory(kind: AttachmentKind) {
    setCategory(kind);
    setError('');
  }

  const feedback = <>
    {(operation || completed) && <p className="room-attachment-status" role="status">{operation || completed}</p>}
    {error && <p className="room-attachment-error" role="alert">{error}</p>}
  </>;

  return <section className="room-attachments" aria-label="Anexos da sala">
    <div className="room-attachments-heading">
      <h3><Icon name="attachment"/> Anexos da sala</h3>
      <button type="button" aria-label="Abrir anexos da sala" title="Abrir anexos da sala" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <Icon name="arrow"/>
      </button>
    </div>
    <div className="room-attachment-categories room-attachment-shortcuts">
      {categories.map(({ kind, label, icon }) => <button key={kind} type="button" aria-haspopup="dialog"
        aria-label={`${label} (${groups[kind].length})`} onClick={() => { chooseCategory(kind); setOpen(true); }}>
        <span className="room-attachment-type-icon"><Icon name={icon}/></span>
        <span className="room-attachment-type-label">{label}</span>
        <span className="room-attachment-count">{groups[kind].length}</span>
      </button>)}
    </div>
    {recent.length > 0 ? <div className="room-attachment-recent">
      <h4>Anexos recentes</h4>
      <ul>
        {recent.map(item => {
          const link = item.kind === 'link' ? attachmentURL(item.url ?? '') : null;
          const content = <>
            <span className="room-attachment-thumb" aria-hidden="true">
              <Icon name={item.kind === 'image' ? 'image' : item.kind === 'pdf' ? 'file' : 'link'}/>
            </span>
            <span className="room-attachment-filename">{item.name}</span>
            <Icon name={link ? 'arrow' : 'download'}/>
          </>;
          return <li key={item.id}>
            {link ? <a className="room-attachment-quick-action" href={link} target="_blank" rel="noopener noreferrer" title={item.name}>{content}</a> :
              item.kind === 'link' ? <span className="room-attachment-quick-action" title="Link indisponível">{content}</span> :
                <button className="room-attachment-quick-action" type="button" disabled={!!operation}
                  aria-label={`Baixar ${item.name}`} title={item.name} onClick={() => download(item)}>{content}</button>}
          </li>;
        })}
      </ul>
    </div> : <div className="room-attachments-empty-state">
      <p className="room-attachments-no-items">{sharingAvailable ? 'Nenhum anexo na sala.' : sharingStatus}</p>
      <button type="button" aria-haspopup="dialog" onClick={() => setOpen(true)}>Adicionar anexo</button>
    </div>}
    {!open && feedback}
    {open && <ChallengeDialog title="Anexos da sala" close={() => { setOpen(false); setError(''); setCompleted(''); }}>
      <div className="room-attachments-dialog">
        <div className="room-attachment-categories" role="group" aria-label="Tipos de anexo">
          {categories.map(({ kind, label }) => <button key={kind} type="button" aria-label={`${label} (${groups[kind].length})`}
            aria-pressed={category === kind} onClick={() => chooseCategory(kind)}>
            {label}<span>{groups[kind].length}</span>
          </button>)}
        </div>
        <input ref={fileInput} type="file" hidden multiple accept={attachmentTypes} aria-label="Selecionar imagens e PDFs"
          disabled={!!operation} onChange={event => {
            const files = Array.from(event.currentTarget.files ?? []);
            event.currentTarget.value = '';
            stageFiles(files);
          }}/>
        {!sharingAvailable ? <p className="room-attachment-status" role="status">{sharingStatus}</p> :
          category === 'link' ? <form className="room-link-form" onSubmit={event => { event.preventDefault(); addLink(); }}>
          <label>Link<input type="url" value={url} placeholder="https://" required disabled={!!operation} onChange={event => setURL(event.target.value)}/></label>
          <button type="submit" className="primary-button" aria-label="Adicionar link" title="Adicionar link" disabled={!!operation}><Icon name="link"/></button>
        </form> : <div className="room-attachment-picker">
          <button type="button" className="secondary-button room-attachment-add" disabled={!!operation || roomFull}
            onClick={() => fileInput.current?.click()}>
            <Icon name="file"/> {queue.length ? 'Adicionar mais arquivos' : 'Selecionar imagens e PDFs'}
          </button>
          <p className="room-attachment-capacity">{roomFull ? 'A sala atingiu o limite de anexos.' :
            `Até ${fileCount(remainingAttachments)} · ${maxFileBytes / (1024 * 1024)} MB por arquivo`}</p>
          {queue.length > 0 && <>
            <ul className="room-attachment-queue" aria-label="Arquivos selecionados">
              {queue.map(({ id, file }) => <li key={id}>
                <Icon name={file.type === 'application/pdf' ? 'file' : 'image'}/>
                <span className="room-attachment-filename" title={file.name}>{file.name}</span>
                <button type="button" aria-label={`Retirar ${file.name} da seleção`} disabled={!!operation} onClick={() => {
                  setQueue(current => current.filter(entry => entry.id !== id));
                  setError('');
                }}><Icon name="close"/></button>
              </li>)}
            </ul>
            <button type="button" className="primary-button room-attachment-send" disabled={!!operation} onClick={sendFiles}>
              <Icon name="send"/> Enviar {fileCount(queue.length)}
            </button>
          </>}
        </div>}
        {feedback}
        {sharingAvailable && (groups[category].length ? <div className="room-attachment-list" role="list" aria-label={categories.find(item => item.kind === category)?.label}>
          {groups[category].map(item => <AttachmentCard key={item.id} item={item} disabled={!!operation}
            download={item.kind !== 'link' ? () => download(item) : undefined} remove={item.canRemove ? () => remove(item) : undefined}/>)}
        </div> : <p className="room-attachment-empty">Nenhum anexo deste tipo.</p>)}
      </div>
    </ChallengeDialog>}
  </section>;
}
