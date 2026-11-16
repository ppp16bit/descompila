export const routes = { landing: '/', access: '/acesso', workspace: '/workspace' } as const;
export function isAccess(path: string) { return path === routes.access || path === routes.access + '/'; }
export function isWorkspace(path: string) { return path === routes.workspace || path === routes.workspace + '/'; }
