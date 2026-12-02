import { useEffect, useRef, useState, useSyncExternalStore, type CSSProperties, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import type { Membership, Participant } from '../../room-client';
import { RoomVoiceSession, type VoiceParticipant } from './voice-session';
import { useVoicePhotos } from './useVoicePhotos';
import { PreviewIcon as Icon } from '../experience-preview/PreviewIcon';
import './room-voice.css';

type Props = {
  membership: Membership;
  roomParticipants?: readonly Participant[];
  photo: string | null;
  connected: boolean;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  editorLayer: RefObject<HTMLDivElement | null>;
};

const microphoneStatus = (enabled: boolean) => enabled ? 'Microfone ligado' : 'Microfone desligado';

export function RoomVoice({ membership, roomParticipants, photo, connected, expanded, onExpandedChange, editorLayer }: Props) {
  const { name, color, participantId } = membership;
  const [voice] = useState(() => new RoomVoiceSession(membership));
  const { phase, participants, connections, streams, speakingParticipants, microphoneOn, microphoneBusy, audioOn, message } =
    useSyncExternalStore(voice.subscribe, voice.getSnapshot);
  const joined = phase === 'joined';
  const [open, setOpen] = useState(false);
  const [playbackBlocked, setPlaybackBlocked] = useState(false);
  const audioContainer = useRef<HTMLDivElement>(null);
  const { ownPhoto, remotePhotos, photoError } = useVoicePhotos(membership, participants, photo);
  const expandButton = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const expandedTarget = expanded ? editorLayer.current : null;

  function leave() {
    onExpandedChange(false);
    voice.leave();
    setPlaybackBlocked(false);
  }

  useEffect(() => voice.leave, [voice]);

  useEffect(() => {
    if (!expandedTarget) return;
    const trigger = expandButton.current;
    const screen = closeButton.current?.closest('.room-voice-screen');
    closeButton.current?.focus();
    return () => {
      if (trigger?.isConnected && (document.activeElement === document.body || screen?.contains(document.activeElement))) {
        trigger.focus();
      }
    };
  }, [expandedTarget]);

  const previewing = phase === 'idle' || phase === 'joining';
  const roster = previewing
    ? roomParticipants?.filter(person => person.inVoice && person.participantId !== participantId) ?? []
    : participants;
  const count = roster.length;
  const tiles = count ? roster : [{ peerId: '', participantId, name, color, microphoneOn }];
  const columns = tiles.length >= 2 ? 2 : 1;
  const activity = phase === 'joining' ? 'Entrando na chamada…'
    : phase === 'reconnecting' ? 'Reconectando chamada…'
    : joined ? 'Na chamada' : 'Microfone desligado ao entrar';
  const countLabel = count === 1 ? 'pessoa na chamada' : 'pessoas na chamada';
  const callSummary = (joined || phase === 'idle') && count > 0
    ? `${count} ${countLabel}`
    : phase === 'idle' ? null : activity;
  const audioStreams = Object.entries(streams);
  const audioFailed = participants.some(person => connections[person.peerId] === 'failed');

  function appearance(participant: VoiceParticipant | Participant) {
    const peer = 'peerId' in participant ? participant : null;
    const remote = peer && remotePhotos[peer.peerId];
    const avatar = participant.participantId === participantId ? ownPhoto :
      remote && remote.revision === peer?.photoRevision ? remote : null;
    return {
      style: { '--voice-color': avatar?.color ?? participant.color } as CSSProperties,
      content: avatar ? <img src={avatar.url} alt=""/> : participant.name.trim().slice(0, 1).toUpperCase() || '?',
    };
  }

  function isSpeaking(participant: VoiceParticipant | Participant) {
    const mic = participant.participantId === participantId ? microphoneOn :
      'peerId' in participant && participant.microphoneOn;
    return joined && mic && speakingParticipants.has(participant.participantId);
  }

  function resumeAudio() {
    const elements = [...(audioContainer.current?.querySelectorAll('audio') ?? [])];
    void Promise.allSettled(elements.map(element => {
      element.muted = false;
      return element.play();
    })).then(results => {
      setPlaybackBlocked(results.some(result => result.status === 'rejected' && result.reason?.name === 'NotAllowedError'));
    });
  }

  function participantConnectionStatus(participant: VoiceParticipant) {
    if (participant.participantId === participantId) return joined ? null : activity;
    const connection = connections[participant.peerId];
    if (connection === 'failed') return 'Sem conexão de áudio';
    return connection === 'connected' ? null : 'Conectando áudio…';
  }

  function feedback() {
    return <>
      {(message || photoError) && <p className="room-voice-offline" role="status">{message || photoError}</p>}
      {joined && audioFailed && <button type="button" className="room-voice-recover" onClick={voice.reconnect}>Reconectar chamada</button>}
      {joined && audioOn && playbackBlocked && audioStreams.length > 0 &&
        <button type="button" className="room-voice-recover" onClick={resumeAudio}>Liberar áudio</button>}
    </>;
  }

  function controls(surface: 'sidebar' | 'screen') {
    const microphoneAction = microphoneOn ? 'Desligar microfone' : 'Ligar microfone';
    const audioAction = audioOn ? 'Silenciar áudio' : 'Ativar áudio';
    return <>
      <button type="button" aria-pressed={microphoneOn} aria-label="Microfone" data-tooltip={microphoneAction}
        title={surface === 'sidebar' ? microphoneAction : undefined}
        disabled={microphoneBusy} onClick={() => void voice.toggleMicrophone()}>
        <Icon name={microphoneOn ? 'microphone' : 'microphoneOff'}/>
      </button>
      <button type="button" aria-pressed={audioOn} aria-label="Áudio recebido" data-tooltip={audioAction}
        title={surface === 'sidebar' ? audioAction : undefined} onClick={() => {
          voice.toggleAudio();
          if (!audioOn) resumeAudio();
        }}>
        <Icon name={audioOn ? 'volume' : 'volumeOff'}/>
      </button>
      <button type="button" className="room-voice-leave" aria-label="Sair da chamada" data-tooltip="Sair da chamada" onClick={leave}><Icon name="hangup"/><span>Sair</span></button>
    </>;
  }

  return <>
    <div ref={audioContainer} hidden>
      {audioStreams.map(([id, stream]) =>
        <RemoteVoiceAudio key={id} stream={stream} muted={!audioOn} onBlocked={setPlaybackBlocked}/>)}
    </div>
    <section className="room-voice-preview" aria-label="Chamada de voz na sala">
      <div className="room-voice-head">
        <button type="button" className="room-voice-trigger" aria-label="Chamada de voz" aria-expanded={open} onClick={() => setOpen(value => !value)}>
          <span className="room-voice-trigger-icon"><Icon name="headphones"/></span>
          <span className="room-voice-trigger-text">
            <strong>Chamada de voz</strong>
            {callSummary && <small title={callSummary}>{callSummary}</small>}
          </span>
          <Icon name="chevron"/>
        </button>
        <button ref={expandButton} type="button" className="room-voice-expand" aria-label="Expandir chamada no editor" title="Expandir no editor" aria-expanded={expanded} onClick={() => onExpandedChange(!expanded)}><Icon name="expand"/></button>
      </div>
      {open && <div className="room-voice-body">
        {count > 0 && <ul className="room-voice-roster" aria-label="Pessoas na chamada">
          {roster.map(participant => {
            const own = participant.participantId === participantId;
            const avatar = appearance(participant);
            const peer = 'peerId' in participant ? participant : null;
            const mic = own ? microphoneOn : peer?.microphoneOn;
            const receivedAudio = own ? audioOn : peer?.audioOn;
            const micLabel = mic === undefined ? undefined : microphoneStatus(mic);
            const audioLabel = receivedAudio ? 'Áudio recebido ligado' : 'Áudio recebido silenciado';
            const connectionStatus = peer && participantConnectionStatus(peer);
            const speaking = isSpeaking(participant);
            return <li className="room-voice-member" key={participant.participantId}>
              <span className="room-voice-avatar" style={avatar.style} data-speaking={speaking || undefined} aria-hidden="true">
                {avatar.content}
              </span>
              <span className="room-voice-member-name">
                <strong title={participant.name}>{participant.name}{own && ' (você)'}</strong>
                {speaking && <span className="sr-only">Falando</span>}
                {connectionStatus && <small>{connectionStatus}</small>}
              </span>
              {mic !== undefined && <span className="room-voice-member-status">
                <span role="img" aria-label={micLabel} title={micLabel} data-active={mic}>
                  <Icon name={mic ? 'microphone' : 'microphoneOff'}/>
                </span>
                {receivedAudio !== undefined &&
                  <span role="img" aria-label={audioLabel} title={audioLabel} data-active={receivedAudio}>
                    <Icon name={receivedAudio ? 'volume' : 'volumeOff'}/>
                  </span>}
              </span>}
            </li>;
          })}
        </ul>}
        {phase === 'idle' ? <>
          <p className="room-voice-description">{activity}.</p>
          <button type="button" className="room-voice-join" disabled={!connected} onClick={voice.join}>
            <Icon name="headphones"/> Entrar na chamada
          </button>
          {!connected && <p className="room-voice-offline" role="status">Reconecte-se à sala para entrar na chamada.</p>}
        </> : phase === 'joining' ? <>
          <p className="room-voice-description" role="status">{activity}</p>
          <button type="button" className="room-voice-recover" onClick={leave}>Cancelar</button>
        </> : <>
          {phase === 'reconnecting' && <p className="room-voice-description" role="status">{activity}</p>}
          <div className="room-voice-controls">{controls('sidebar')}</div>
        </>}
        {!expanded && feedback()}
      </div>}
    </section>
    {expandedTarget && createPortal(<section className="room-voice-screen" aria-label="Chamada de voz expandida">
      <header className="room-voice-screen-header">
        <div className="room-voice-screen-heading"><span className="room-voice-screen-symbol"><Icon name="headphones"/></span><div><strong>Chamada de voz</strong><small>{activity}</small></div></div>
        <div className="room-voice-screen-actions"><span className="room-voice-screen-count"><Icon name="people"/><strong>{count}</strong><span>{countLabel}</span></span>
          <button ref={closeButton} type="button" className="room-voice-screen-close" aria-label="Recolher chamada"
            title="Recolher chamada" onClick={() => onExpandedChange(false)}>
            <Icon name="minimize"/>
          </button>
        </div>
      </header>
      <div className="room-voice-grid" data-count={tiles.length} style={{ '--voice-columns': columns } as CSSProperties}>
        {tiles.map(participant => {
          const own = participant.participantId === participantId;
          const avatar = appearance(participant);
          const speaking = isSpeaking(participant);
          const status = 'peerId' in participant
            ? participantConnectionStatus(participant) || microphoneStatus(own ? microphoneOn : participant.microphoneOn)
            : 'Na chamada';
          return <div className={`room-voice-tile ${own ? 'is-self' : ''}`} key={participant.participantId}
            style={avatar.style} data-speaking={speaking || undefined}
            role="group" aria-label={`${participant.name}${own ? ' (você)' : ''}, ${speaking ? 'falando' : status}`}>
            <div className="room-voice-tile-person">
              <span className="room-voice-tile-avatar" aria-hidden="true">{avatar.content}</span>
              {previewing && !own &&
                <strong className="room-voice-tile-name" title={participant.name} aria-hidden="true">{participant.name}</strong>}
            </div>
          </div>;
        })}
      </div>
      <div className="room-voice-screen-feedback">{feedback()}</div>
      <footer className="room-voice-screen-footer">
        {phase === 'idle' ? <button type="button" className="room-voice-screen-join" disabled={!connected} onClick={voice.join}><Icon name="headphones"/>Entrar na chamada</button>
          : phase === 'joining' ? <button type="button" className="room-voice-screen-join" onClick={leave}>Cancelar</button>
          : <div className="room-voice-screen-controls">{controls('screen')}</div>}
      </footer>
    </section>, expandedTarget)}
  </>;
}

function RemoteVoiceAudio({ stream, muted, onBlocked }: {
  stream: MediaStream; muted: boolean; onBlocked: (blocked: boolean) => void;
}) {
  const audio = useRef<HTMLAudioElement>(null);
  useEffect(() => {
    const element = audio.current!;
    element.srcObject = stream;
    void element.play().catch(error => {
      if (error?.name === 'NotAllowedError') onBlocked(true);
    });
    return () => { element.srcObject = null; };
  }, [stream, onBlocked]);
  return <audio ref={audio} autoPlay muted={muted}/>;
}
