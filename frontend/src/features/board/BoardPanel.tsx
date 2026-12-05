import { lazy, type ComponentProps } from 'react';
import { DeferredPanel } from '../../components/ui/DeferredPanel';

const LoadBoard = lazy(async () => ({ default: (await import('./LocalBoard')).LocalBoard }));

export function BoardPanel(props: ComponentProps<typeof LoadBoard>) {
  return <DeferredPanel visible={!props.hidden}><LoadBoard {...props} /></DeferredPanel>;
}
