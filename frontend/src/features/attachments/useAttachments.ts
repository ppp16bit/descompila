import { useEffect, useRef, useState } from 'react';
import { attachmentIssue, attachmentURL, maxAttachments, type Attachment } from './model';

export function useAttachments() {
  const [items, setItems] = useState<Attachment[]>([]);
  const [error, setError] = useState('');
  const next = useRef(1);
  const ownedURLs = useRef(new Set<string>());

  function revokeAll() {
    for (const value of ownedURLs.current) URL.revokeObjectURL(value);
    ownedURLs.current.clear();
  }
  useEffect(() => () => revokeAll(), []);

  function checkCapacity(count: number) {
    if (items.length + count <= maxAttachments) return true;
    setError('Remova um anexo antes de adicionar outros.');
    return false;
  }

  function addFiles(list: FileList | null) {
    const files = Array.from(list ?? []);
    if (!files.length || !checkCapacity(files.length)) return null;
    const issue = files.map(file => attachmentIssue(file)).find(Boolean);
    if (issue) {
      setError(issue);
      return null;
    }
    const additions = files.map((file): Attachment => {
      const url = URL.createObjectURL(file);
      ownedURLs.current.add(url);
      return { id: next.current++, name: file.name, url, kind: file.type === 'application/pdf' ? 'pdf' : 'image' };
    });
    setItems(previous => [...previous, ...additions]);
    setError('');
    return additions[0].kind;
  }

  function addLink(value: string) {
    const url = attachmentURL(value);
    if (!url) {
      setError('Informe um link começando com https:// ou http://.');
      return false;
    }
    if (!checkCapacity(1)) return false;
    const item: Attachment = { id: next.current++, name: new URL(url).hostname, url, kind: 'link' };
    setItems(previous => [...previous, item]);
    setError('');
    return true;
  }

  function remove(item: Attachment) {
    if (ownedURLs.current.delete(item.url)) URL.revokeObjectURL(item.url);
    setItems(previous => previous.filter(value => value.id !== item.id));
    setError('');
  }

  function clear() {
    revokeAll();
    setItems([]);
    setError('');
  }

  return { items, error, setError, addFiles, addLink, remove, clear };
}
