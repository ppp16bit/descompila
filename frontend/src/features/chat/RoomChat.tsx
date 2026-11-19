import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import type { Membership } from '../../room-client';
import { Icon } from '../../components/ui/Icon';
import { useRoomChat } from './useRoomChat';
import './chat.css';

export function RoomChat({ membership, offline, close, hidden = false, online, tools }: {
  membership: Membership | null; offline: boolean; close: () => void;
  hidden?: boolean; online?: number; tools?: ReactNode;
}) {
  const [text, setText] = useState('');
  const chat = useRoomChat(membership, !hidden, !offline);
  const field = useRef<HTMLTextAreaElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const atBottom = useRef(true);
  useLayoutEffect(() => {
    const input = field.current;
    if (!input || hidden) return;
    const resize = () => {
      input.style.height = '0px';
      input.style.height = Math.min(128, Math.max(44, input.scrollHeight)) + 'px';
    };
    resize();
    const observer = new ResizeObserver(resize);
    observer.observe(input.parentElement!);
    return () => observer.disconnect();
  }, [text, hidden]);
  useLayoutEffect(() => {
    if (!hidden && body.current && atBottom.current) body.current.scrollTop = body.current.scrollHeight;
  }, [chat.messages, hidden]);

  async function send() {
    const draft = text;
    if (await chat.send(draft)) setText(current => current === draft ? '' : current);
  }

  return <aside className="room-chat ws-secondary" hidden={hidden} aria-label="Chat da sala">
    <header className="chat-header">{tools}<strong>Chat da sala</strong>
      {online !== undefined && <span className="chat-presence">{online} online</span>}
      <button className="chat-close" onClick={close} aria-label="Fechar chat" title="Fechar chat">×</button>
    </header>
    <div className="room-chat-body" ref={body} onScroll={event => {
      const { scrollHeight, scrollTop, clientHeight } = event.currentTarget;
      atBottom.current = scrollHeight - scrollTop - clientHeight < 40;
    }}>
      {offline && <p className="room-error" role="status">Sem conexão. Seu rascunho foi preservado.</p>}
      {chat.readError && !offline && <p className="room-error" role="status">{chat.readError}</p>}
      {chat.messages.length === 0 && <p className="ws-empty">Nenhuma mensagem.</p>}
      <ol className="chat-messages" aria-live="polite">{chat.messages.map(message => <li
        className={message.participantId === membership?.participantId ? 'is-own' : undefined} key={message.id}>
        <div className="chat-message-meta"><strong>{message.participantId === membership?.participantId ? 'Você' : message.participantName}</strong>
          <time dateTime={message.createdAt}>{new Date(message.createdAt).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })}</time>
        </div><p>{message.text}</p>
      </li>)}</ol>
    </div>
    {chat.sendError && <p className="room-error chat-send-error" role="alert">{chat.sendError}</p>}
    <form onSubmit={event => { event.preventDefault(); void send(); }}>
      <textarea ref={field} rows={1} value={text} onChange={event => setText(event.target.value)}
        onKeyDown={event => {
          if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault(); void send();
          }
        }} placeholder="Escreva uma mensagem" aria-label="Mensagem"/>
      <button disabled={!membership || offline || chat.sending || !text.trim()} aria-label="Enviar mensagem"><Icon name="send"/></button>
    </form>
  </aside>;
}
