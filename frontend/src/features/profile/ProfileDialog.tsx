import { useEffect, useRef, useState, type PointerEvent } from 'react';
import { routes } from '../../app/routes';
import { Icon } from '../../components/ui/Icon';
import { useAccount } from '../access/AccountProvider';
import { accessMessage } from '../access/api';
import { resourceMessage } from '../../lib/api/accountResources';
import type { Role } from '../rooms/session';
import type { ProfileDetails } from './model';
import { ProfileStats } from './ProfileStats';

export function ProfileDialog({id,profile,save,choosePhoto,photoError,close,restoreFocus,loading,loadError,retry,uploading}: {
  id:string;profile:ProfileDetails;save:(profile:ProfileDetails)=>Promise<void>;choosePhoto:(file:File)=>void;
  photoError:string;close:()=>void;restoreFocus:()=>void;
  loading:boolean;loadError:string;retry:()=>void;uploading:boolean;
}) {
  const dialog=useRef<HTMLDialogElement>(null),file=useRef<HTMLInputElement>(null),name=useRef<HTMLInputElement>(null),edit=useRef<HTMLButtonElement>(null);
  const backdrop=useRef(false);
  const wasEditing=useRef(false);
  const [editing,setEditing]=useState(false),[draft,setDraft]=useState(profile);
  const access = useAccount();
  const account = access?.session?.user;
  const signedIn = !!account;
  const [logoutError, setLogoutError] = useState('');
  const [saveError, setSaveError] = useState('');
  const [saving, setSaving] = useState(false);
  const unavailable = loading || !!loadError;
  useEffect(()=>{const element=dialog.current!;element.showModal();return()=>{element.close();restoreFocus();};},[]);
  useEffect(()=>{
    if(editing)name.current?.focus();
    else if(wasEditing.current)edit.current?.focus();
    wasEditing.current=editing;
  },[editing]);
  async function signOut() {
    setLogoutError('');
    try {
      await access?.logout();
    } catch (error) {
      setLogoutError(accessMessage(error));
    }
  }
  function outside(event:PointerEvent<HTMLDialogElement>){
    const bounds=event.currentTarget.getBoundingClientRect();
    return event.target===event.currentTarget&&(event.clientX<bounds.left||event.clientX>bounds.right||event.clientY<bounds.top||event.clientY>bounds.bottom);
  }
  return <dialog ref={dialog} id={id} className="profile-dialog" aria-labelledby={`${id}-title`}
    onKeyDown={event=>{if(event.key==='Escape')event.stopPropagation();}}
    onCancel={event=>{event.preventDefault();event.stopPropagation();close();}}
    onPointerDown={event=>{backdrop.current=outside(event);}}
    onPointerUp={event=>{if(backdrop.current&&outside(event))close();backdrop.current=false;}}>
    <div className="profile-dialog-content">
      <span className="profile-local-label">Perfil</span>
      <button type="button" className="profile-close" onClick={close} aria-label="Fechar perfil" title="Fechar perfil">×</button>
      <section className="profile-identity">
        <button type="button" className="profile-avatar" aria-label="Escolher foto de perfil" title="Escolher foto de perfil" disabled={unavailable || uploading} onClick={()=>file.current?.click()}>
          {profile.photo?<img src={profile.photo} alt="Foto do perfil"/>:<Icon name="user"/>}
          <span className="profile-avatar-edit" aria-hidden="true"><Icon name="pencil"/></span>
        </button>
        <input ref={file} type="file" hidden accept="image/png,image/jpeg,image/webp" aria-label="Foto de perfil" disabled={unavailable || uploading} onChange={event=>{const selected=event.target.files?.[0];if(selected)choosePhoto(selected);event.target.value='';}}/>
        {uploading&&<p className="profile-stats-empty" role="status">Salvando foto…</p>}
        {photoError&&<p className="profile-photo-error" role="alert">{photoError}</p>}
        {loading&&<p className="profile-stats-empty" role="status">Carregando perfil…</p>}
        {loadError&&<p className="profile-photo-error" role="alert">{loadError} <button type="button" onClick={retry}>Tentar novamente</button></p>}
        {editing?<form className="profile-edit-form" onSubmit={async event=>{
          event.preventDefault();
          if(saving || unavailable)return;
          if(!draft.name.trim()){name.current?.setCustomValidity('Informe seu nome.');name.current?.reportValidity();return;}
          setSaveError('');
          setSaving(true);
          try {
            await save({ ...profile, name: draft.name.trim(), role: signedIn ? profile.role : draft.role, description: draft.description });
            setEditing(false);
          } catch (error) {
            setSaveError(resourceMessage(error));
          } finally {
            setSaving(false);
          }
        }}>
          <label htmlFor={`${id}-name`}>{signedIn ? 'Nome de exibição' : 'Nome'}<input id={`${id}-name`} ref={name} required maxLength={100} disabled={saving} value={draft.name} placeholder="Seu nome" autoComplete="nickname" onChange={event=>{event.target.setCustomValidity('');setDraft(current=>({...current,name:event.target.value}));}}/></label>
          {!signedIn && <label htmlFor={`${id}-role`}>Identificação<select id={`${id}-role`} value={draft.role} onChange={event=>setDraft(current=>({...current,role:event.target.value as Role}))}><option value="aluno">Aluno</option><option value="professor">Professor</option></select></label>}
          <label className="profile-description-field" htmlFor={`${id}-description`}>Descrição<textarea id={`${id}-description`} maxLength={280} rows={2} disabled={saving} placeholder="Conte um pouco sobre você." value={draft.description} onChange={event=>setDraft(current=>({...current,description:event.target.value}))}/></label>
          {saveError&&<p className="profile-photo-error" role="alert">{saveError}</p>}
          <div className="profile-form-actions"><button type="button" disabled={saving} onClick={()=>setEditing(false)}>Cancelar</button><button type="submit" disabled={saving}>{saving ? 'Salvando…' : 'Salvar perfil'}</button></div>
        </form>:<>
          <h2 id={`${id}-title`}>{profile.name||'Seu nome'}</h2>
          <span className={`profile-badge profile-badge-${profile.role}`}>{profile.role==='professor'?'Professor':'Aluno'}</span>
          <p className={`profile-description ${profile.description?'':'is-empty'}`}>{profile.description||'Conte um pouco sobre você.'}</p>
          <button type="button" ref={edit} className="profile-edit" disabled={unavailable} onClick={()=>{setSaveError('');setDraft(profile);setEditing(true);}}><Icon name="pencil"/>Editar perfil</button>
        </>}
        {editing&&<h2 id={`${id}-title`} className="profile-sr-only">Editar perfil</h2>}
      </section>
      {account && <ProfileStats accountId={account.id}/>}
      {access && <div className="profile-account">
        {access.checking ? <p role="status">Verificando sessão…</p> : signedIn
          ? <button type="button" disabled={!!access.action} onClick={() => void signOut()}>
              {access.action === 'logout' ? 'Saindo…' : 'Sair da conta'}
            </button>
          : <>
            {access.expired && <p role="status">Sua sessão expirou. Entre novamente.</p>}
            <a href={routes.access}>Entrar na conta</a>
          </>}
        {logoutError && <p className="profile-photo-error" role="alert">{logoutError}</p>}
      </div>}
    </div>
  </dialog>;
}
