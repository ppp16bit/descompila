import { Icon } from '../ui/Icon';
import { routes } from '../../app/routes';
import { LocalProfile } from '../../features/profile/LocalProfile';

export function Sidebar({ collapsed, onToggle, onChallenges, onEditor, challengeActive, onRoom, roomActive }: { collapsed: boolean; onToggle: () => void; onChallenges: () => void; onEditor: () => void; challengeActive: boolean; onRoom: () => void; roomActive: boolean }) {
  const editorActive = !challengeActive && !roomActive;
  return <aside className={`ws-sidebar ${collapsed ? 'is-collapsed' : ''}`}>
    <a className="ws-brand" href={routes.landing} aria-label="Caminho, voltar à página inicial">.cam<span>Caminho</span></a>
    <button className="ws-nav-item ws-nav-toggle" onClick={onToggle} aria-expanded={!collapsed} aria-label={collapsed ? 'Expandir navegação' : 'Recolher navegação'} title={collapsed ? 'Expandir navegação' : 'Recolher navegação'}><Icon name="sidebar" /><span>Recolher</span></button>
    <nav aria-label="Seções da plataforma">
      <a className={`ws-nav-item ${editorActive ? 'is-active' : ''}`} href={routes.workspace} onClick={e => { e.preventDefault(); onEditor(); }} aria-current={editorActive ? 'page' : undefined} title="Editor"><Icon name="code" /><span>Editor</span></a>
      <button className={`ws-nav-item ${challengeActive ? 'is-active' : ''}`} onClick={onChallenges} title="Desafios" aria-label="Desafios" aria-current={challengeActive ? 'page' : undefined}><Icon name="challenge" /><span>Desafios</span></button>
      <button className="ws-nav-item" onClick={onRoom} title="Sala" aria-label="Sala" aria-current={roomActive ? 'page' : undefined}><Icon name="people" /><span>Sala</span></button>
    </nav>
    <div className="rail-profile"><LocalProfile expanded={!collapsed}/></div>
  </aside>;
}
