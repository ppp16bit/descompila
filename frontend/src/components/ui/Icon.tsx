export const sharedIconPaths = {
  user: 'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0M4 22v-2a8 8 0 0 1 16 0v2',
  close: 'm6 6 12 12M6 18 18 6',
  code: 'm8 6-6 6 6 6m8-12 6 6-6 6m-3-15-2 18',
  challenge: 'm3 7 2 2 4-4M13 6h8M3 17l2 2 4-4M13 18h8',
  people: 'M15 7a3 3 0 1 1-6 0 3 3 0 0 1 6 0M5 21v-3a7 7 0 0 1 14 0v3M19 5a3 3 0 0 1 0 6',
  sidebar: 'M4 4h16v16H4zM9 4v16',
  home: 'm3 10 9-7 9 7M5 9v12h14V9M10 21v-7h4v7',
} as const;

const paths = {
  ...sharedIconPaths,
  chat: 'M7 4h10a4 4 0 0 1 4 4v4a4 4 0 0 1-4 4h-5l-5 4v-4a4 4 0 0 1-4-4V8a4 4 0 0 1 4-4ZM7.5 9h9m-9 3.5h6',
  pointer: 'm5 3 14 8-7 2-3 7-4-17z',
  pencil: 'm4 16 12-12 4 4L8 20H4v-4zm10-10 4 4',
  text: 'M4 5h16M12 5v15M8 20h8',
  rectangle: 'M4 5h16v14H4z',
  arrow: 'M5 19 19 5M7 5h12v12',
  download: 'M12 3v12m-5-5 5 5 5-5M5 17v4h14v-4',
  eraser: 'm14 3 7 7a2 2 0 0 1 0 3l-7 7H8l-5-5a2 2 0 0 1 0-3L12 3a2 2 0 0 1 2 0ZM8 7l9 9M14 20h8',
  ellipse: 'M21 12a9 7 0 1 1-18 0 9 7 0 0 1 18 0Z',
  triangle: 'M12 3 22 21H2L12 3Z',
  diamond: 'M12 2 22 12 12 22 2 12 12 2Z',
  line: 'M4 20 20 4',
  chevron: 'm7 10 5 5 5-5',
  file: 'M5 3h9l5 5v13H5V3Zm9 0v6h5M8 14h8M8 17h5',
  image: 'M3 3h18v18H3V3Zm0 14 5-5 4 4 3-3 6 6M10 8a2 2 0 1 1-4 0 2 2 0 0 1 4 0Z',
  link: 'm10 14 4-4M8 16l-1 1a4 4 0 0 1-6-6l4-4a4 4 0 0 1 6 0m2 10a4 4 0 0 0 6 0l4-4a4 4 0 0 0-6-6l-1 1',
  attachment: 'm8 13 7-7a3 3 0 0 1 4 4L9 20a5 5 0 0 1-7-7L13 2m-7 13 8-8',
  send: 'm3 11 18-8-6 18-4-7-8-3zm8 3 10-11',
};
export function Icon({ name }: { name: keyof typeof paths }) {
  return <svg viewBox="0 0 24 24" aria-hidden="true" width="20" height="20"><path d={paths[name]} /></svg>;
}
