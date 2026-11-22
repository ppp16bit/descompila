import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { PanelId } from './model';
import type { LayoutContext } from './preferences';
import type { DockEdge, LayoutPreset } from './useWorkspaceLayout';

const presets: [LayoutPreset, string][] = [
  ['default', 'Padrão'], ['focus', 'Editor em foco'], ['challenge', 'Desafio'],
  ['tests', 'Testes'], ['room', 'Sala'], ['custom', 'Personalizado'],
];
export const panelNames: Record<PanelId, string> = {
  context: 'Painel lateral', editor: 'Editor', console: 'Console', tests: 'Testes', diagnostics: 'Diagnósticos',
  board: 'Lousa', chat: 'Chat',
};

export const layoutsByContext: Record<LayoutContext, { panels: readonly PanelId[]; presets: readonly LayoutPreset[] }> = {
  free: { panels: ['editor', 'console', 'diagnostics'], presets: ['default', 'focus', 'custom'] },
  challenge: { panels: ['context', 'editor', 'console', 'tests', 'diagnostics'], presets: ['default', 'focus', 'challenge', 'tests', 'custom'] },
  room: { panels: ['context', 'editor', 'console', 'diagnostics', 'board', 'chat'], presets: ['default', 'focus', 'room', 'custom'] },
};

export function LayoutMenu({ context, selected, choose, reset, shown, toggle, dock, available, placement = 'toolbar', icon, storage }: {
  context: LayoutContext;
  selected: LayoutPreset; choose: (value: LayoutPreset) => void;
  reset: () => void;
  shown: (panel: PanelId) => boolean; toggle: (panel: PanelId) => void;
  dock: (panel: PanelId, target: PanelId, edge: DockEdge) => void;
  available: readonly PanelId[];
  placement?: 'toolbar' | 'rail'; icon?: ReactNode;
  storage?: { save(reset?: boolean): void; busy: boolean; feedback: { message: string; error: boolean } | null };
}) {
  const [open, setOpen] = useState(false);
  const [panel, setPanel] = useState<PanelId>('console');
  const [edge, setEdge] = useState<DockEdge>('right');
  const [target, setTarget] = useState<PanelId>('editor');
  const container = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const availableKey = available.join(',');
  const label = (panel: PanelId) => panel === 'context' ? (context === 'room' ? 'Informações da sala' : 'Enunciado') : panelNames[panel];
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
      <div className="layout-presets">{presets.filter(([value]) => layoutsByContext[context].presets.includes(value)).map(([value, title]) => <button key={value} aria-pressed={selected === value} onClick={() => { choose(value); setOpen(false); trigger.current?.focus(); }}>{title}</button>)}</div>
      <fieldset><legend>Painéis</legend>{available.filter(id => id !== 'editor').map(id => <label key={id}><input type="checkbox" checked={shown(id)} onChange={() => toggle(id)}/>{label(id)}</label>)}</fieldset>
      <fieldset><legend>Posicionar painel</legend>
        <label>Painel<select value={panel} onChange={event => setPanel(event.target.value as PanelId)}>{available.map(id => <option key={id} value={id}>{label(id)}</option>)}</select></label>
        <label>Posição<select value={edge} onChange={event => setEdge(event.target.value as DockEdge)}><option value="left">À esquerda</option><option value="right">À direita</option><option value="top">Acima</option><option value="bottom">Abaixo</option></select></label>
        <label>Em relação a<select value={target} onChange={event => setTarget(event.target.value as PanelId)}>{available.map(id => <option key={id} value={id}>{label(id)}</option>)}</select></label>
        <button disabled={panel === target || !available.includes(panel) || !available.includes(target)} onClick={() => { dock(panel, target, edge); setOpen(false); trigger.current?.focus(); }}>Mover painel</button>
      </fieldset>
      {storage && <button className="layout-reset" disabled={storage.busy} onClick={() => storage.save()}>Salvar layout</button>}
      <button className="layout-reset" disabled={storage?.busy} onClick={() => {
        if (storage) storage.save(true);
        else { reset(); setOpen(false); trigger.current?.focus(); }
      }}>Restaurar layout padrão</button>
      {storage?.feedback?.message && <p className="quiet-note" role={storage.feedback.error ? 'alert' : 'status'}>{storage.feedback.message}</p>}
    </div>}
  </div>;
}
