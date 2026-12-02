type AudioInput = {
  track: MediaStreamTrack;
  source: MediaStreamAudioSourceNode;
  analyser: AnalyserNode;
  activeUntil: number;
};

const sampleIntervalMs = 80;
const speechHoldMs = 260;
const minimumSpeechLevel = .018;

export class VoiceActivity {
  private context?: AudioContext;
  private inputs = new Map<string, AudioInput>();
  private samples = new Float32Array(2048);
  private timer?: number;
  private speaking: ReadonlySet<string> = new Set();

  constructor(private readonly onChange: (speaking: ReadonlySet<string>) => void) {}

  start() {
    if (typeof AudioContext === 'undefined') return;
    try {
      this.context ??= new AudioContext();
      if (this.context.state === 'suspended') void this.context.resume().catch(() => {});
    } catch {
      // The call can still play audio when level analysis is unavailable.
    }
  }

  watch(participantId: string, stream: MediaStream) {
    this.unwatch(participantId);
    const context = this.context;
    const [track] = stream.getAudioTracks();
    if (!context || !track) return;
    try {
      const source = context.createMediaStreamSource(stream);
      const analyser = context.createAnalyser();
      analyser.fftSize = this.samples.length;
      // The existing audio elements handle playback.
      source.connect(analyser);
      this.inputs.set(participantId, { track, source, analyser, activeUntil: 0 });
      this.timer ??= window.setInterval(() => this.sample(), sampleIntervalMs);
    } catch {
      // Keep a stream playable even when the browser cannot analyse it.
    }
  }

  unwatch(participantId: string) {
    const input = this.inputs.get(participantId);
    if (!input) return;
    input.source.disconnect();
    this.inputs.delete(participantId);
    if (this.speaking.has(participantId)) {
      const remaining = new Set(this.speaking);
      remaining.delete(participantId);
      this.publish(remaining);
    }
    if (this.inputs.size === 0) {
      window.clearInterval(this.timer);
      this.timer = undefined;
    }
  }

  close() {
    window.clearInterval(this.timer);
    this.timer = undefined;
    for (const { source } of this.inputs.values()) source.disconnect();
    this.inputs.clear();
    const context = this.context;
    this.context = undefined;
    if (context) void context.close().catch(() => {});
    this.publish(new Set());
  }

  private sample() {
    const now = performance.now();
    const speaking = new Set<string>();
    for (const [participantId, input] of this.inputs) {
      const { track, analyser } = input;
      if (this.context?.state !== 'running' || !track.enabled || track.muted || track.readyState !== 'live') {
        input.activeUntil = 0;
        continue;
      }

      analyser.getFloatTimeDomainData(this.samples);
      let energy = 0;
      for (const sample of this.samples) energy += sample * sample;
      if (energy / this.samples.length >= minimumSpeechLevel ** 2) input.activeUntil = now + speechHoldMs;
      if (input.activeUntil > now) speaking.add(participantId);
    }
    this.publish(speaking);
  }

  private publish(speaking: ReadonlySet<string>) {
    if (speaking.size === this.speaking.size && [...speaking].every(id => this.speaking.has(id))) return;
    this.speaking = speaking;
    this.onChange(speaking);
  }
}
