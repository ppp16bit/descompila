export function PanelHeader({title, close}:{title:string;close:()=>void}){
  return <header className="ws-secondary-header"><strong>{title}</strong><button className="ws-panel-close" onClick={close} aria-label={`Fechar ${title.toLocaleLowerCase('pt-BR')}`} title={`Fechar ${title.toLocaleLowerCase('pt-BR')}`}>×</button></header>;
}
