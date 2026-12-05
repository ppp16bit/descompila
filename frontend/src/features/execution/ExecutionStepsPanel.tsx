import { lazy, type ComponentProps } from 'react';
import { DeferredPanel } from '../../components/ui/DeferredPanel';

const LoadExecutionSteps = lazy(async () => ({ default: (await import('./ExecutionSteps')).ExecutionSteps }));

export function ExecutionStepsPanel(props: ComponentProps<typeof LoadExecutionSteps>) {
  return <DeferredPanel visible={props.active} fallback={<p className="execution-muted" role="status">Carregando passos…</p>}>
    <LoadExecutionSteps {...props} />
  </DeferredPanel>;
}
