import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { routes } from '../../app/routes';
import { AccessError, getAccountSession, loginAccount, logoutAccount, registerAccount, type Account, type AccountSession } from './api';
import type { AccessValues } from './model';

type Action = 'register' | 'login' | 'logout' | 'guest';
type AccountState = { session: AccountSession | null; checking: boolean; expired: boolean };
type AccountAccess = AccountState & {
  action: Action | null;
  register(values: AccessValues): Promise<Account | undefined>;
  login(values: Pick<AccessValues, 'name' | 'password'>): Promise<void>;
  logout(): Promise<void>;
  continueAsGuest(): Promise<void>;
};

const AccountContext = createContext<AccountAccess | null>(null);

export function useAccount() { return useContext(AccountContext); }

export function AccountProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AccountState>({ session: null, checking: true, expired: false });
  const [action, setAction] = useState<Action | null>(null);
  const lookup = useRef<AbortController | null>(null);
  const mutation = useRef<AbortController | null>(null);

  const refresh = useCallback(async () => {
    if (lookup.current || mutation.current) return;
    const request = new AbortController();
    lookup.current = request;
    try {
      const session = await getAccountSession(request.signal);
      if (!request.signal.aborted) {
        setState(previous => ({ session, checking: false, expired: !session && (previous.expired || !!previous.session) }));
      }
    } catch {
      if (!request.signal.aborted) setState(previous => {
        const expired = previous.session !== null && Date.parse(previous.session.expiresAt) <= Date.now();
        return { session: expired ? null : previous.session, checking: false, expired: expired || previous.expired };
      });
    } finally {
      if (lookup.current === request) lookup.current = null;
    }
  }, []);

  useEffect(() => {
    void refresh();
    function visible() { if (document.visibilityState === 'visible') void refresh(); }
    function restored(event: PageTransitionEvent) { if (event.persisted) void refresh(); }
    window.addEventListener('focus', refresh);
    window.addEventListener('pageshow', restored);
    document.addEventListener('visibilitychange', visible);
    return () => {
      window.removeEventListener('focus', refresh);
      window.removeEventListener('pageshow', restored);
      document.removeEventListener('visibilitychange', visible);
      lookup.current?.abort();
      mutation.current?.abort();
      lookup.current = mutation.current = null;
    };
  }, [refresh]);

  const expiresAt = state.session?.expiresAt;
  useEffect(() => {
    if (!expiresAt) return;
    const timer = window.setTimeout(refresh, Math.max(0, Date.parse(expiresAt) - Date.now()));
    return () => window.clearTimeout(timer);
  }, [expiresAt, refresh]);

  async function run<T>(next: Action, task: (signal: AbortSignal) => Promise<T>) {
    if (mutation.current) return;
    lookup.current?.abort();
    lookup.current = null;
    const request = new AbortController();
    mutation.current = request;
    setAction(next);
    try {
      const result = await task(request.signal);
      if (!request.signal.aborted) return result;
    } finally {
      if (mutation.current === request) {
        mutation.current = null;
        setAction(null);
      }
    }
  }

  async function leave(guest: boolean) {
    await run(guest ? 'guest' : 'logout', async signal => {
      try {
        await logoutAccount(signal);
      } catch (error) {
        // The guest editor is available when the API is offline. An active
        // account must wait for the server to confirm its logout.
        if (!guest || state.session || !(error instanceof AccessError) || error.code !== 'unavailable') throw error;
      }
      if (!signal.aborted) window.location.replace(guest ? routes.workspace : routes.access);
    });
  }

  return <AccountContext.Provider value={{
    ...state, action,
    register: values => run('register', signal => registerAccount(values, signal)),
    login: async values => {
      await run('login', async signal => {
        const signedIn = await loginAccount(values, signal);
        const current = await getAccountSession(signal);
        if (current?.user.id !== signedIn.user.id) {
          throw new AccessError('session_unconfirmed', 'Não foi possível confirmar a sessão. Confira se os cookies estão habilitados e entre novamente.');
        }
        if (!signal.aborted) window.location.replace(routes.workspace);
      });
    },
    logout: () => leave(false),
    continueAsGuest: () => leave(true),
  }}>{children}</AccountContext.Provider>;
}
