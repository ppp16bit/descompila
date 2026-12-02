import { Icon } from '../../components/ui/Icon';
import { attachmentURL, type AttachmentKind } from './model';
import './attachment-card.css';

type Props = {
  item: { name: string; kind: AttachmentKind; url?: string };
  remove?: () => void;
  download?: () => void;
  disabled?: boolean;
};

export function AttachmentCard({ item, remove, download, disabled }: Props) {
  const action = download ? 'Baixar' : 'Abrir';
  const href = item.kind === 'link' ? attachmentURL(item.url ?? '') : item.url;
  const detail = item.kind === 'link' ? (href ? new URL(href).pathname : 'Link indisponível') :
    action + (item.kind === 'pdf' ? ' PDF' : ' imagem');
  const content = <>
    {item.kind === 'image' && item.url ? <img src={item.url} alt=""/> :
      <span className="attachment-symbol">
        <Icon name={item.kind === 'image' ? 'image' : item.kind === 'pdf' ? 'file' : 'link'}/>
        {item.kind !== 'image' && <small>{item.kind === 'pdf' ? 'PDF' : 'LINK'}</small>}
      </span>}
    <span className="attachment-name" title={item.name}>{item.name}<small>{detail}</small></span>
    <span className="attachment-open" aria-hidden="true"><Icon name={download ? 'download' : 'arrow'}/></span>
  </>;
  return <div className={`attachment-card is-${item.kind}`} role="listitem">
    {download ? <button type="button" className="attachment-card-action" aria-label={`Baixar ${item.name}`}
      disabled={disabled} onClick={download}>{content}</button> :
      href ? <a className="attachment-card-action" href={href} target="_blank" rel="noopener noreferrer" aria-label={`Abrir ${item.name}`}>{content}</a> :
        <span className="attachment-card-action">{content}</span>}
    {remove && <button type="button" className="attachment-remove" aria-label={`Remover ${item.name}`}
      disabled={disabled} onClick={remove}><Icon name="close"/></button>}
  </div>;
}
