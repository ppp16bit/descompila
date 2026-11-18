import type { PanelId } from './model';
import type { DockEdge } from './useWorkspaceLayout';
import { panelNames } from './LayoutMenu';

export function DockHandle({ panel, onDrag }: { panel: PanelId; onDrag: (panel: PanelId | null) => void }) {
  return <button className="workspace-dock-handle" draggable aria-label={`Arrastar painel ${panelNames[panel]}`} title="Arraste para reposicionar. Mais opções no menu Layout."
    onClick={event => event.currentTarget.closest('.workspace-personalizable')?.querySelector<HTMLButtonElement>('.workspace-layout-menu > button')?.click()}
    onDragStart={event => { event.dataTransfer.setData('text/caminho-panel', panel); event.dataTransfer.effectAllowed = 'move'; onDrag(panel); }}
    onDragEnd={() => onDrag(null)}><span aria-hidden="true">⠿</span></button>;
}

export function DockTargets({ target, onDock }: { target: PanelId; onDock: (target: PanelId, edge: DockEdge) => void }) {
  return <div className="workspace-dock-targets" aria-label={`Posicionar junto de ${panelNames[target]}`}>
    {(['left', 'right', 'top', 'bottom'] as DockEdge[]).map(edge => <button key={edge} className={`dock-target-${edge}`} aria-label={`Encaixar ${edge} de ${panelNames[target]}`}
      onDragOver={event => { event.preventDefault(); event.dataTransfer.dropEffect = 'move'; }}
      onDrop={event => { event.preventDefault(); onDock(target, edge); }}>{({left:'←',right:'→',top:'↑',bottom:'↓'})[edge]}</button>)}
  </div>;
}
