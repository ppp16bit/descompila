import type { Membership } from '../../room-client';
import { VoiceActivity } from './voice-activity';

export type VoiceParticipant = {
  peerId: string;
  participantId: string;
  name: string;
  color: string;
  microphoneOn: boolean;
  audioOn?: boolean;
  photoRevision?: number;
};
type VoiceSignal =
  | { type: 'offer' | 'answer'; sdp: string }
  | { type: 'candidate'; candidate: RTCIceCandidateInit };
type VoiceEvent =
  | { type: 'joined'; selfId: string; iceServers: RTCIceServer[]; audioStatus?: boolean }
  | { type: 'roster'; participants: VoiceParticipant[] }
  | { type: 'signal'; from: string; signal: VoiceSignal }
  | { type: 'heartbeat' };

type VoiceLink = {
  id: string;
  participantId: string;
  connection: RTCPeerConnection;
  pending: Promise<void>;
  candidates: RTCIceCandidateInit[];
};

type VoiceState = {
  phase: 'idle' | 'joining' | 'joined' | 'reconnecting';
  participants: VoiceParticipant[];
  connections: Record<string, RTCPeerConnectionState>;
  streams: Record<string, MediaStream>;
  speakingParticipants: ReadonlySet<string>;
  microphoneOn: boolean;
  microphoneBusy: boolean;
  audioOn: boolean;
  message: string;
};

const initial = (): VoiceState => ({
  phase: 'idle', participants: [], connections: {}, streams: {}, speakingParticipants: new Set(),
  microphoneOn: false, microphoneBusy: false, audioOn: true, message: '',
});
const retryDelays = [750, 1500, 3000, 6000];

export class RoomVoiceSession {
  private state = initial();
  private listeners = new Set<() => void>();
  private activity = new VoiceActivity(speakingParticipants => this.patch({ speakingParticipants }));
  private socket: WebSocket | null = null;
  private selfId = '';
  private iceServers: RTCIceServer[] = [];
  private supportsAudioStatus = false;
  private links = new Map<string, VoiceLink>();
  private microphone: MediaStreamTrack | null = null;
  private debugTimer?: number;
  private sampling = false;
  private lifetime = 0;
  private deadline?: number;
  private retryTimer?: number;
  private retries = 0;

  constructor(private membership: Membership) {}

  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };

  private patch(update: Partial<VoiceState>) {
    this.state = { ...this.state, ...update };
    for (const listener of this.listeners) listener();
  }

  join = () => {
    if (this.state.phase !== 'idle') return;
    if (typeof RTCPeerConnection === 'undefined') {
      this.patch({ message: 'Este navegador não oferece suporte à chamada de voz.' });
      return;
    }
    this.retries = 0;
    this.activity.start();
    this.patch({ phase: 'joining', message: '' });
    // Temporary, per-tab instrumentation. Never log SDP, addresses or device identifiers.
    try {
      if (sessionStorage.getItem('descompila.voice.debug') === '1') {
        this.debugTimer = window.setInterval(() => void this.sampleAudio(), 1000);
      }
    } catch { /* Storage may be unavailable in private browsing. */ }
    this.openSocket();
  };

  private trace(event: string) {
    if (this.debugTimer === undefined) return;
    const track = this.microphone;
    const settings = track?.getSettings();
    console.debug('[voice]', performance.now(), event, {
      phase: this.state.phase, track: track?.id, enabled: track?.enabled,
      muted: track?.muted, readyState: track?.readyState,
      channelCount: settings?.channelCount, sampleRate: settings?.sampleRate,
      echoCancellation: settings?.echoCancellation, noiseSuppression: settings?.noiseSuppression,
      autoGainControl: settings?.autoGainControl,
    });
  }

  private async sampleAudio() {
    if (this.sampling) return;
    this.sampling = true;
    try {
      await Promise.all(Array.from(this.links.values(), async link => {
        try {
          const report = await link.connection.getStats();
          if (this.links.get(link.id) !== link || this.debugTimer === undefined) return;
          report.forEach(stat => {
            if (!['media-source', 'inbound-rtp', 'outbound-rtp'].includes(stat.type)
              || (stat.kind ?? stat.mediaType) !== 'audio') return;
            const { timestamp, type, audioLevel, totalAudioEnergy, packetsSent, packetsReceived,
              packetsLost, jitter, concealedSamples, totalSamplesReceived } = stat;
            console.debug('[voice] stats', { peer: link.id, timestamp, type, audioLevel,
              totalAudioEnergy, packetsSent, packetsReceived, packetsLost, jitter,
              concealedSamples, totalSamplesReceived, senderTrack: link.connection.getSenders()[0]?.track?.id });
          });
        } catch { this.trace('stats unavailable'); }
      }));
    } finally { this.sampling = false; }
  }

  leave = () => { this.finish(''); };

  reconnect = () => {
    if (this.state.phase !== 'joined') return;
    this.retries = 0;
    this.retry();
  };

  toggleAudio = () => {
    if (this.state.phase === 'idle') return;
    this.activity.start();
    this.patch({ audioOn: !this.state.audioOn });
    this.reportAudio();
  };

  toggleMicrophone = async () => {
    if (this.state.phase === 'idle' || this.state.microphoneBusy) return;
    this.activity.start();
    if (this.microphone) {
      this.microphone.enabled = !this.microphone.enabled;
      this.patch({ microphoneOn: this.microphone.enabled, message: '' });
      this.trace(this.microphone.enabled ? 'unmute' : 'mute');
      this.reportMicrophone();
      return;
    }
    if (!navigator.mediaDevices?.getUserMedia) {
      this.patch({ message: 'Abra a plataforma por HTTPS ou localhost para usar o microfone.' });
      return;
    }
    const lifetime = this.lifetime;
    this.patch({ microphoneBusy: true, message: '' });
    try {
      this.trace('request capture');
      const media = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true }, video: false });
      const [track] = media.getAudioTracks();
      if (this.lifetime !== lifetime || !track) {
        media.getTracks().forEach(item => item.stop());
        if (!track && this.lifetime === lifetime) this.patch({ message: 'Nenhum microfone está disponível.' });
        return;
      }
      this.microphone = track;
      this.activity.watch(this.membership.participantId, media);
      this.trace('capture acquired');
      track.onmute = () => this.trace('source muted');
      track.onunmute = () => this.trace('source resumed');
      track.onended = () => {
        if (this.microphone !== track) return;
        this.trace('source ended');
        this.stopMicrophone();
        this.patch({ microphoneOn: false, message: 'O microfone foi desconectado.' });
        this.reportMicrophone();
      };
      for (const link of this.links.values()) this.enqueue(link, () => this.attachMicrophone(link));
      this.patch({ microphoneOn: true });
      this.reportMicrophone();
    } catch (error) {
      if (this.lifetime === lifetime) {
        this.patch({ message: error instanceof DOMException && error.name === 'NotAllowedError'
          ? 'O navegador bloqueou o microfone. Você ainda pode ouvir a chamada.'
          : 'Não foi possível usar o microfone. Confira o dispositivo e tente novamente.' });
      }
    } finally {
      if (this.lifetime === lifetime) this.patch({ microphoneBusy: false });
    }
  };

  private reportMicrophone() {
    if (this.state.phase === 'joined') {
      this.send({ type: 'microphone', microphoneOn: this.state.microphoneOn });
    }
  }

  private reportAudio() {
    if (this.state.phase === 'joined' && this.supportsAudioStatus) {
      this.send({ type: 'audio', audioOn: this.state.audioOn });
    }
  }

  private stopMicrophone() {
    const track = this.microphone;
    if (!track) return;
    this.microphone = null;
    this.activity.unwatch(this.membership.participantId);
    track.enabled = false;
    track.onended = null;
    track.onmute = null;
    track.onunmute = null;
    track.stop();
    for (const link of this.links.values()) this.enqueue(link, () => this.attachMicrophone(link));
  }

  private openSocket() {
    this.retryTimer = undefined;
    const url = new URL(`/api/rooms-voice/${encodeURIComponent(this.membership.roomId)}`, location.href);
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    let socket: WebSocket;
    try {
      socket = new WebSocket(url, ['caminho-voice-v1', `resume.${this.membership.resumeToken}`]);
    } catch {
      this.finish('Não foi possível conectar à chamada.');
      return;
    }
    this.socket = socket;
    this.watch(socket, 12000);
    socket.onmessage = ({ data }) => {
      if (socket !== this.socket || typeof data !== 'string') return;
      const event: VoiceEvent = JSON.parse(data);
      this.watch(socket, 45000);
      switch (event.type) {
        case 'joined':
          this.selfId = event.selfId;
          this.iceServers = event.iceServers;
          this.supportsAudioStatus = event.audioStatus === true;
          this.patch({ phase: 'joined', message: '' });
          this.reportMicrophone();
          this.reportAudio();
          break;
        case 'roster':
          this.receiveRoster(event.participants);
          break;
        case 'signal':
          this.receiveSignal(event.from, event.signal);
          break;
        case 'heartbeat':
          this.retries = 0;
          break;
      }
    };
    socket.onclose = ({ code }) => {
      if (socket !== this.socket) return;
      if (code === 4408) this.finish('A chamada está cheia. Há até quatro lugares.');
      else if (code === 4001) this.finish('Sua participação na chamada foi encerrada.');
      else if (code === 1006 || code === 1012 || code === 1013) this.retry();
      else this.finish('A conexão da chamada foi encerrada.');
    };
  }

  private watch(socket: WebSocket, timeout: number) {
    window.clearTimeout(this.deadline);
    this.deadline = window.setTimeout(() => {
      if (socket === this.socket) this.retry();
    }, timeout);
  }

  private send(value: object) {
    if (this.socket?.readyState === WebSocket.OPEN) this.socket.send(JSON.stringify(value));
  }

  private retry() {
    const delay = retryDelays[this.retries++];
    if (delay === undefined) {
      this.finish('Não foi possível manter a conexão de voz. Tente entrar novamente.');
      return;
    }
    this.closeTransport();
    this.patch({ phase: 'reconnecting', participants: [], connections: {}, streams: {}, message: '' });
    this.retryTimer = window.setTimeout(() => this.openSocket(), delay);
  }

  private finish(message: string) {
    this.trace('leave');
    window.clearInterval(this.debugTimer);
    this.debugTimer = undefined;
    this.lifetime++;
    window.clearTimeout(this.retryTimer);
    this.closeTransport();
    this.stopMicrophone();
    this.activity.close();
    this.patch({ ...initial(), message });
  }

  private closeTransport() {
    window.clearTimeout(this.deadline);
    const socket = this.socket;
    this.socket = null;
    this.selfId = '';
    this.iceServers = [];
    this.supportsAudioStatus = false;
    if (socket && socket.readyState < WebSocket.CLOSING) socket.close();
    for (const link of this.links.values()) this.removeLink(link);
  }

  private removeLink(link: VoiceLink) {
    this.links.delete(link.id);
    this.activity.unwatch(link.participantId);
    link.connection.onicecandidate = null;
    link.connection.ontrack = null;
    link.connection.onconnectionstatechange = null;
    link.connection.close();
  }

  private receiveRoster(participants: VoiceParticipant[]) {
    const remaining = new Set(participants.map(member => member.peerId));
    for (const link of this.links.values()) {
      if (!remaining.has(link.id)) this.removeLink(link);
    }
    const connections = Object.fromEntries(Object.entries(this.state.connections).filter(([id]) => remaining.has(id)));
    const streams = Object.fromEntries(Object.entries(this.state.streams).filter(([id]) => remaining.has(id)));
    this.patch({ participants, connections, streams });
    for (const participant of participants) {
      const { peerId } = participant;
      if (peerId === this.selfId || this.links.has(peerId)) continue;
      try {
        this.createLink(participant);
      } catch {
        this.setConnection(peerId, 'failed');
      }
    }
  }

  private setConnection(id: string, state: RTCPeerConnectionState) {
    this.patch({ connections: { ...this.state.connections, [id]: state } });
  }

  private createLink({ peerId: id, participantId }: VoiceParticipant) {
    const connection = new RTCPeerConnection({ iceServers: this.iceServers });
    const link: VoiceLink = { id, participantId, connection, pending: Promise.resolve(), candidates: [] };
    this.links.set(id, link);
    connection.onicecandidate = ({ candidate }) => {
      if (candidate) this.signal(link, { type: 'candidate', candidate: candidate.toJSON() });
    };
    connection.ontrack = ({ track }) => {
      if (track.kind === 'audio' && this.links.get(id) === link) {
        const stream = new MediaStream([track]);
        this.activity.watch(participantId, stream);
        this.patch({ streams: { ...this.state.streams, [id]: stream } });
      }
    };
    connection.onconnectionstatechange = () => {
      if (this.links.get(id) === link) this.setConnection(id, connection.connectionState);
    };
    // Use one offerer per pair, including when multiple participants join at once.
    if (this.selfId < id) {
      this.enqueue(link, async () => {
        connection.addTransceiver('audio', { direction: 'sendrecv' });
        await this.attachMicrophone(link);
        await connection.setLocalDescription(await connection.createOffer());
        this.sendDescription(link, 'offer');
      });
    }
  }

  private async attachMicrophone(link: VoiceLink) {
    const sender = link.connection.getTransceivers()[0]?.sender;
    if (sender && sender.track !== this.microphone) await sender.replaceTrack(this.microphone);
  }

  private enqueue(link: VoiceLink, operation: () => Promise<void>) {
    link.pending = link.pending.then(async () => {
      if (this.links.get(link.id) === link) await operation();
    }).catch(() => {
      if (this.links.get(link.id) === link) this.setConnection(link.id, 'failed');
    });
  }

  private sendDescription(link: VoiceLink, type: 'offer' | 'answer') {
    const sdp = link.connection.localDescription?.sdp;
    if (sdp) this.signal(link, { type, sdp });
  }

  private signal(link: VoiceLink, signal: VoiceSignal) {
    if (this.links.get(link.id) === link) this.send({ type: 'signal', to: link.id, signal });
  }

  private receiveSignal(from: string, signal: VoiceSignal) {
    const link = this.links.get(from);
    if (!link) return;
    this.enqueue(link, async () => {
      const { connection } = link;
      if (signal.type === 'candidate') {
        if (connection.remoteDescription) await connection.addIceCandidate(signal.candidate).catch(() => undefined);
        else if (link.candidates.length < 128) link.candidates.push(signal.candidate);
        return;
      }
      await connection.setRemoteDescription({ type: signal.type, sdp: signal.sdp });
      for (const candidate of link.candidates.splice(0)) {
        await connection.addIceCandidate(candidate).catch(() => undefined);
      }
      if (signal.type === 'offer') {
        const transceiver = connection.getTransceivers()[0];
        transceiver.direction = 'sendrecv';
        await this.attachMicrophone(link);
        await connection.setLocalDescription(await connection.createAnswer());
        this.sendDescription(link, 'answer');
      }
    });
  }
}
