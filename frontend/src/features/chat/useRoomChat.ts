import { useEffect, useRef, useState } from 'react';
import { RoomError, type Membership } from '../../room-client';
import { mergeMessages, readMessages, sendMessage, type RoomMessage } from './roomMessages';

export function useRoomChat(membership: Membership | null, listening: boolean, connected: boolean) {
  const [messages, setMessages] = useState<RoomMessage[]>([]);
  const [readError, setReadError] = useState('');
  const [sendError, setSendError] = useState('');
  const [sending, setSending] = useState(false);
  const cursor = useRef(0);
  const request = useRef<AbortController | null>(null);
  const pending = useRef<{ clientMessageId: string; text: string } | null>(null);
  const roomId = membership?.roomId;
  const token = membership?.resumeToken;

  useEffect(() => {
    if (!roomId || !token || !listening || !connected) return;
    const controller = new AbortController();
    const { signal } = controller;
    let timer: ReturnType<typeof setTimeout> | undefined;
    async function listen(initialWait: number) {
      try {
        let wait = initialWait;
        while (!signal.aborted) {
          const page = await readMessages(roomId!, token, cursor.current, wait, signal);
          signal.throwIfAborted();
          cursor.current = page.nextAfter;
          setMessages(current => mergeMessages(current, page.items));
          setReadError('');
          wait = page.hasMore ? 0 : 20;
        }
      } catch (error) {
        if (signal.aborted) return;
        const ended = error instanceof RoomError && [401, 403, 404, 410].includes(error.status);
        setReadError(ended ? 'O chat desta sala está indisponível.' : 'Não foi possível atualizar o chat. Reconectando…');
        if (!ended) timer = setTimeout(() => void listen(0), 2000);
      }
    }
    void listen(0);
    return () => { controller.abort(); clearTimeout(timer); };
  }, [roomId, token, listening, connected]);
  useEffect(() => () => request.current?.abort(), []);

  async function send(text: string) {
    if (!membership || !connected || request.current || !text.trim()) return false;
    if (Array.from(text).length > 4000 || /[\p{Cc}]/u.test(text.replace(/[\r\n\t]/g, ''))) {
      setSendError('Use até 4.000 caracteres de texto na mensagem.');
      return false;
    }
    const draft = pending.current?.text === text ? pending.current
      : { clientMessageId: Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join(''), text };
    pending.current = draft;
    const controller = new AbortController();
    request.current = controller;
    setSending(true); setSendError('');
    try {
      const message = await sendMessage(membership.roomId, membership.resumeToken, draft, controller.signal);
      controller.signal.throwIfAborted();
      setMessages(current => mergeMessages(current, [message]));
      pending.current = null;
      return true;
    } catch {
      if (!controller.signal.aborted) setSendError('Envio não confirmado. Seu texto foi preservado para tentar de novo.');
      return false;
    } finally {
      if (request.current === controller) {
        request.current = null;
        if (!controller.signal.aborted) setSending(false);
      }
    }
  }
  return { messages, readError, sendError, sending, send };
}
