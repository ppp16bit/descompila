import { useEffect, useRef, useState } from 'react';
import { RoomError, roomMemberFetch, type Membership } from '../../room-client';
import type { VoiceParticipant } from './voice-session';

type Avatar = { url: string; color: string | null };
type PreparedPhoto = Avatar & { thumbnail: Blob | null };
type RemoteAvatar = Avatar & { revision: number };
type PhotoRequest = { revision: number; lifetime: AbortController; objectURL?: string };

function voicePhotoPath(peerId: string) {
  return '/voice/' + encodeURIComponent(peerId) + '/photo';
}

async function cropPhoto(url: string, size: number) {
  const image = new Image();
  image.src = url;
  await image.decode();
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = size;
  const context = canvas.getContext('2d', { willReadFrequently: true });
  if (!context) return { canvas, color: null };
  const side = Math.min(image.naturalWidth, image.naturalHeight);
  context.drawImage(image, (image.naturalWidth - side) / 2, (image.naturalHeight - side) / 2, side, side, 0, 0, size, size);
  return { canvas, color: strongestPhotoColor(context.getImageData(0, 0, size, size).data) };
}

function strongestPhotoColor(pixels: Uint8ClampedArray): string | null {
  const groups = Array.from({ length: 24 }, () => ({ weight: 0, red: 0, green: 0, blue: 0 }));
  for (let index = 0; index < pixels.length; index += 4) {
    const red = pixels[index], green = pixels[index + 1], blue = pixels[index + 2];
    const alpha = pixels[index + 3] / 255;
    const highest = Math.max(red, green, blue), lowest = Math.min(red, green, blue);
    const chroma = highest - lowest;
    if (alpha < 0.5 || chroma < 28 || highest < 45 || lowest > 225) continue;
    let hue = highest === red ? (green - blue) / chroma : highest === green ? (blue - red) / chroma + 2 : (red - green) / chroma + 4;
    hue = ((hue * 60) + 360) % 360;
    const group = groups[Math.floor(hue / 15)];
    const weight = (chroma / 255) ** 2 * alpha;
    group.weight += weight;
    group.red += red * weight;
    group.green += green * weight;
    group.blue += blue * weight;
  }
  const strongest = groups.reduce((best, group) => group.weight > best.weight ? group : best);
  if (strongest.weight === 0) return null;
  return `rgb(${Math.round(strongest.red / strongest.weight)} ${Math.round(strongest.green / strongest.weight)} ${Math.round(strongest.blue / strongest.weight)})`;
}

async function fetchVoicePhoto(membership: Membership, path: string, options: RequestInit) {
  try {
    return await roomMemberFetch(membership, path, options);
  } catch (error) {
    if (options.signal?.aborted || (error instanceof RoomError && error.status < 500 && error.status !== 429)) throw error;
    await new Promise(resolve => setTimeout(resolve, 750));
    options.signal?.throwIfAborted();
    return roomMemberFetch(membership, path, options);
  }
}

function disposePhoto(request: PhotoRequest) {
  request.lifetime.abort();
  if (request.objectURL) {
    URL.revokeObjectURL(request.objectURL);
    request.objectURL = undefined;
  }
}

export function useVoicePhotos(membership: Membership, participants: readonly VoiceParticipant[], source: string | null) {
  const [prepared, setPrepared] = useState<{ source: string; avatar: PreparedPhoto | null } | null>(null);
  const [remotePhotos, setRemotePhotos] = useState<Record<string, RemoteAvatar>>({});
  const [photoError, setPhotoError] = useState('');
  const requests = useRef(new Map<string, PhotoRequest>());
  const revision = useRef(0);
  const ownPeerId = participants.find(participant => participant.participantId === membership.participantId)?.peerId;
  const ownPhoto = prepared?.source === source ? prepared.avatar : null;

  useEffect(() => {
    if (!source) return;
    let ignore = false;
    void cropPhoto(source, 192).then(async ({ canvas, color }) => {
      if (ignore) return;
      const thumbnail = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/png'));
      if (!ignore) setPrepared({ source, avatar: { url: source, color, thumbnail } });
    }).catch(() => {
      if (!ignore) setPrepared({ source, avatar: null });
    });
    return () => { ignore = true; };
  }, [source]);

  useEffect(() => {
    if (!ownPeerId || (source && prepared?.source !== source)) return;
    const lifetime = new AbortController();
    const thumbnail = ownPhoto?.thumbnail;
    setPhotoError('');
    void fetchVoicePhoto(membership, voicePhotoPath(ownPeerId) + '?revision=' + ++revision.current, {
      signal: lifetime.signal,
      ...(thumbnail ? { method: 'PUT', headers: { 'Content-Type': 'image/png' }, body: thumbnail } : { method: 'DELETE' }),
    }).catch(() => {
      if (!lifetime.signal.aborted && thumbnail) setPhotoError('Não foi possível compartilhar sua foto na chamada.');
    });
    return () => lifetime.abort();
  }, [membership, ownPeerId, ownPhoto, prepared?.source, source]);

  useEffect(() => {
    const active = new Map<string, number>();
    for (const participant of participants) {
      if (participant.peerId !== ownPeerId && participant.photoRevision) {
        active.set(participant.peerId, participant.photoRevision);
      }
    }
    const retired: string[] = [];
    for (const [peerId, request] of requests.current) {
      if (active.get(peerId) === request.revision) continue;
      disposePhoto(request);
      requests.current.delete(peerId);
      retired.push(peerId);
    }
    if (retired.length) setRemotePhotos(current => {
      const updated = { ...current };
      for (const peerId of retired) delete updated[peerId];
      return updated;
    });
    for (const [peerId, photoRevision] of active) {
      if (requests.current.has(peerId)) continue;
      const request: PhotoRequest = { revision: photoRevision, lifetime: new AbortController() };
      requests.current.set(peerId, request);
      const { signal } = request.lifetime;
      void fetchVoicePhoto(membership, voicePhotoPath(peerId), { signal }).then(async response => {
        const data = await response.blob();
        if (signal.aborted) return;
        const url = URL.createObjectURL(data);
        request.objectURL = url;
        const { color } = await cropPhoto(url, 48);
        if (!signal.aborted) setRemotePhotos(current => ({ ...current, [peerId]: { url, color, revision: photoRevision } }));
      }).catch(() => disposePhoto(request));
    }
  }, [membership, ownPeerId, participants]);

  useEffect(() => {
    const active = requests.current;
    return () => {
      for (const request of active.values()) disposePhoto(request);
      active.clear();
    };
  }, []);

  return { ownPhoto, remotePhotos, photoError: ownPeerId ? photoError : '' };
}
