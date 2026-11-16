const paths = {
  arrow: 'M5 12h14m-6-6 6 6-6 6', back: 'M19 12H5m6-6-6 6 6 6', chevron: 'm9 5 7 7-7 7',
  play: 'm9 5 11 7-11 7V5Z', close: 'm6 6 12 12M6 18 18 6', check: 'm5 12 4 4L19 6',
  alert: 'm12 3 10 18H2L12 3Zm0 5v5m0 3v1', code: 'm8 6-6 6 6 6m8-12 6 6-6 6m-3-15-2 18',
  challenge: 'm3 7 2 2 4-4M13 6h8M3 17l2 2 4-4M13 18h8', people: 'M15 7a3 3 0 1 1-6 0 3 3 0 0 1 6 0M5 21v-3a7 7 0 0 1 14 0v3M19 5a3 3 0 0 1 0 6',
  sidebar: 'M4 4h16v16H4zM9 4v16', terminal: 'm5 7 5 5-5 5m8 0h6', dots: 'M5 11v2m7-2v2m7-2v2',
  home: 'm3 10 9-7 9 7M5 9v12h14V9M10 21v-7h4v7',
  layout: 'M3 4h18v16H3V4Zm6 0v16m0-9h12',
  expand: 'M8 3H3v5m13-5h5v5M3 16v5h5m8 0h5v-5', collapse: 'm6 14 6-6 6 6',
  user: 'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0M4 22v-2a8 8 0 0 1 16 0v2',
  book: 'M12 6v15M3 4l9 2 9-2v15l-9 2-9-2V4Z', light: 'M9 18h6m-5 3h4M8 14a6 6 0 1 1 8 0l-1 2H9l-1-2Z',
  plus: 'M12 5v14M5 12h14', stop: 'M6 6h12v12H6Z', board: 'M3 4h18v14H3V4Zm9 14v4m-4 0 4-4 4 4',
  chat: 'M4 4h16v12H9l-5 4V4Z', reset: 'M4 10a8 8 0 1 1 1 8M4 4v6h6',
};
export type PreviewIconName = keyof typeof paths;
export function PreviewIcon({ name }: { name: PreviewIconName }) {
  return <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]}/></svg>;
}
