import { sharedIconPaths } from '../../components/ui/Icon';

const paths = {
  ...sharedIconPaths,
  arrow: 'M5 12h14m-6-6 6 6-6 6', back: 'M19 12H5m6-6-6 6 6 6', chevron: 'm9 5 7 7-7 7',
  play: 'M8 5v14l12-7Z', check: 'm5 12 4 4L19 6',
  alert: 'm12 3 10 18H2L12 3Zm0 5v5m0 3v1',
  terminal: 'm5 7 5 5-5 5m8 0h6',
  layout: 'M3 4h18v16H3V4Zm6 0v16m0-9h12',
  expand: 'M8 3H3v5m13-5h5v5M3 16v5h5m8 0h5v-5',
  minimize: 'M3 8h5V3m8 0v5h5M3 16h5v5m8 0v-5h5',
  collapse: 'm6 14 6-6 6 6',
  book: 'M12 6v15M3 4l9 2 9-2v15l-9 2-9-2V4Z',
  plus: 'M12 5v14M5 12h14', stop: 'M6 6h12v12H6Z', board: 'M3 4h18v14H3V4Zm9 14v4m-4 0 4-4 4 4',
  reset: 'M4 10a8 8 0 1 1 1 8M4 4v6h6',
  trash: 'M4 7h16M10 4h4M6 7l1 13h10l1-13M10 10v7m4-7v7',
  headphones: 'M4 14v-2a8 8 0 0 1 16 0v2M4 14h3v6H5a2 2 0 0 1-2-2v-2a2 2 0 0 1 2-2Zm16 0h-3v6h2a2 2 0 0 0 2-2v-2a2 2 0 0 0-2-2Z',
  microphone: 'M12 15a3 3 0 0 0 3-3V5a3 3 0 0 0-6 0v7a3 3 0 0 0 3 3ZM5 12a7 7 0 0 0 14 0m-7 7v3m-4 0h8',
  microphoneOff: 'M3 3l18 18M9 9v3a3 3 0 0 0 5.3 1.9M15 9V5a3 3 0 0 0-5.8-1.1M5 12a7 7 0 0 0 11.8 5M19 12a7 7 0 0 1-.6 2.8M12 19v3m-4 0h8',
  volume: 'M11 5 6 9H3v6h3l5 4V5Zm4 4a5 5 0 0 1 0 6m3-9a9 9 0 0 1 0 12',
  volumeOff: 'M11 5 6 9H3v6h3l5 4V5Zm5 4 5 6m0-6-5 6',
  hangup: 'M3 11.7c5.5-4.5 12.5-4.5 18 0l-2 4-4-1.6v-2.5a10 10 0 0 0-6 0v2.5l-4 1.6-2-4Z',
};
type PreviewIconName = keyof typeof paths;
export function PreviewIcon({ name }: { name: PreviewIconName }) {
  return <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]}/></svg>;
}
