export type WorkspacePanel = 'none' | 'chat' | 'board' | 'execution';
// Results may update retained data, but never replace a panel chosen by the user.
export function panelForIncomingExecution(current:WorkspacePanel):WorkspacePanel {
  return current;
}
