import { ChallengeError, challengesAPI, type Challenge } from './api';

type Selection = { selected: Challenge | null; loading: boolean; error: string };
export class ChallengeSelection {
  private state: Selection = { selected: null, loading: false, error: '' };
  private listeners = new Set<() => void>();
  private ticket = 0;
  private controller: AbortController | null = null;
  constructor(private apply: (challenge: Challenge) => void, private get = challengesAPI.get) {}
  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(patch: Partial<Selection>) { this.state = { ...this.state, ...patch }; this.listeners.forEach(fn => fn()); }
  cancel = () => { this.ticket++; this.controller?.abort(); this.controller = null; this.publish({ loading: false, error: '' }); };
  async select(id: string) {
    this.cancel(); const ticket = this.ticket; const controller = new AbortController(); this.controller = controller;
    this.publish({ loading: true });
    try {
      const challenge = await this.get(id, controller.signal);
      if (ticket !== this.ticket) return;
      this.controller = null;
      this.commit(challenge);
    } catch (error) {
      if (ticket === this.ticket) this.publish({ loading: false, error: error instanceof ChallengeError ? error.message : 'Não foi possível abrir o desafio. Tente novamente.' });
    }
  }
  private commit(challenge: Challenge) {
    this.publish({ selected: challenge, loading: false, error: '' });
    this.apply(challenge);
  }
}
