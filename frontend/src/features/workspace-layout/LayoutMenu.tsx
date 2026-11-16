import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { PanelId } from './model';
import type { DockEdge, LayoutPreset } from './useWorkspaceLayout';

const presets: [LayoutPreset, string][] = [
  ['default', 'Padrão'], ['focus', 'Editor em foco'], ['challenge', 'Desafio'],
  ['tests', 'Testes'], ['room', 'Sala ao vivo'], ['custom', 'Personalizado'],
];
export const panelNames: Record<PanelId, string> = {
  context: 'Enunciado / Sala', editor: 'Editor', console: 'Console', tests: 'Testes', diagnostics: 'Diagnósticos',
  board: 'Lousa', chat: 'Chat',
};

export function LayoutMenu({ selected, choose, reset, shown, toggle, dock, available = Object.keys(panelNames) as PanelId[], placement = 'toolbar', icon }: {
  selected: LayoutPreset; choose: (value: LayoutPreset) => void;
  reset: () => void;
  shown: (panel: PanelId) => boolean; toggle: (panel: PanelId) => void;
  dock: (panel: PanelId, target: PanelId, edge: DockEdge) => void;
  available?: readonly PanelId[];
  placement?: 'toolbar' | 'rail'; icon?: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [panel, setPanel] = useState<PanelId>('console');
  const [edge, setEdge] = useState<DockEdge>('right');
  const [target, setTarget] = useState<PanelId>('editor');
  const container = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const availableKey = available.join(',');
  useEffect(() => {
    if (!available.includes(panel)) setPanel('console');
    if (!available.includes(target)) setTarget('editor');
  }, [availableKey, panel, target]);
  useEffect(() => {
    if (!open) return;
    container.current?.querySelector<HTMLElement>('[role=dialog] button')?.focus();
    function outside(event: PointerEvent) { if (!container.current?.contains(event.target as Node)) setOpen(false); }
    function escape(event: KeyboardEvent) {
      if (event.key !== 'Escape') return;
      event.preventDefault(); event.stopPropagation(); setOpen(false); trigger.current?.focus();
    }
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape, true);
    return () => { document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape, true); };
  }, [open]);
  return <div className={`workspace-layout-menu ${placement === 'rail' ? 'workspace-layout-menu-rail' : ''}`} ref={container}>
    <button ref={trigger} className={placement === 'rail' ? 'rail-layout-trigger' : 'secondary-button'} aria-label="Layout" title="Layout" aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(value => !value)}>{icon}<span>Layout</span></button>
    {open && <div className="workspace-layout-options glass" role="dialog" aria-label="Layout do workspace">
      <div className="layout-presets">{presets.map(([value, label]) => <button key={value} aria-pressed={selected === value} onClick={() => { choose(value); setOpen(false); trigger.current?.focus(); }}>{label}</button>)}</div>
      <fieldset><legend>Painéis</legend>{available.filter(id => id !== 'editor').map(id => <label key={id}><input type="checkbox" checked={shown(id)} onChange={() => toggle(id)}/>{panelNames[id]}</label>)}</fieldset>
      <fieldset><legend>Posicionar painel</legend>
        <label>Painel<select value={panel} onChange={event => setPanel(event.target.value as PanelId)}>{available.map(id => <option key={id} value={id}>{panelNames[id]}</option>)}</select></label>
        <label>Posição<select value={edge} onChange={event => setEdge(event.target.value as DockEdge)}><option value="left">À esquerda</option><option value="right">À direita</option><option value="top">Acima</option><option value="bottom">Abaixo</option></select></label>
        <label>Em relação a<select value={target} onChange={event => setTarget(event.target.value as PanelId)}>{available.map(id => <option key={id} value={id}>{panelNames[id]}</option>)}</select></label>
        <button disabled={panel === target} onClick={() => { dock(panel, target, edge); setOpen(false); trigger.current?.focus(); }}>Mover painel</button>
      </fieldset>
      <button className="layout-reset" onClick={() => { reset(); setOpen(false); trigger.current?.focus(); }}>Restaurar layout padrão</button>
    </div>}
  </div>;
}
