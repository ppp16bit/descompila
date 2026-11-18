import { lazy, Suspense } from 'react';
import Landing from '../Landing';
import { AccountProvider } from '../features/access/AccountProvider';
import { isAccess, isWorkspace } from './routes';
const AccessPage = lazy(() => import('../pages/access/AccessPage'));
const ExperiencePreview = lazy(() => import('../features/experience-preview/ExperiencePreview'));
const Workspace = lazy(() => import('../pages/workspace/Workspace'));

export function App() {
  if (isAccess(window.location.pathname)) return <AccountProvider>
    <Suspense fallback={<p role="status">Carregando acesso…</p>}><AccessPage /></Suspense>
  </AccountProvider>;
  if (!isWorkspace(window.location.pathname)) return <Landing />;
  return <AccountProvider>
    <Suspense fallback={<p role="status">Carregando workspace…</p>}>
      {new URLSearchParams(window.location.search).get('experience') === 'integrated' ? <Workspace /> : <ExperiencePreview />}
    </Suspense>
  </AccountProvider>;
}
