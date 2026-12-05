import { useState } from 'react';
import { AccessForm } from '../../features/access/AccessForm';
import { useAccount } from '../../features/access/AccountProvider';
import { accessMessage } from '../../features/access/api';
import { routes } from '../../app/routes';
import { usePlatformTitle } from '../../app/titles';
import { navigation } from '../../navigation';
import './access.css';

function Arrow({ back = false }: { back?: boolean }) {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d={back ? 'M19 12H5m6-6-6 6 6 6' : 'M5 12h14m-6-6 6 6-6 6'} />
  </svg>;
}

export default function AccessPage() {
  const account = useAccount()!;
  const [error, setError] = useState('');
  usePlatformTitle('Acesso');
  async function leave(guest: boolean) {
    setError('');
    try {
      if (guest) await account.continueAsGuest();
      else await account.logout();
    } catch (failure) {
      setError(accessMessage(failure));
    }
  }

  return <div className="access-page">
    <a className="access-skip" href="#access-content">Ir para o acesso</a>
    <header className="access-header">
      <a className="access-brand" href={routes.landing} aria-label="Descompila, página inicial">~/descompila</a>
      <a className="access-back" href={routes.landing}><Arrow back />Voltar ao início</a>
    </header>
    <main className="access-main" id="access-content">
      <div className="access-intro">
        <span className="access-mark" aria-hidden="true">.cam</span>
        <h1>Entre no <span>Descompila.</span></h1>
        <p>Seu editor, desafios e salas colaborativas em um só lugar.</p>
        <a className="access-docs" href={navigation.documentation}>Ver documentação<Arrow /></a>
      </div>
      <section className="access-form-pane" aria-label="Acesso à plataforma">
        {account.checking ? <p className="access-session-status" role="status">Verificando sessão…</p>
          : account.session ? <>
            <div className="access-form-heading">
              <h2>{account.session.user.name}</h2>
              <p>Sessão ativa · {account.session.user.role === 'professor' ? 'Professor' : 'Aluno'}</p>
            </div>
            <a href={routes.workspace} className="access-submit">Abrir plataforma<Arrow /></a>
            <div className="access-guest">
              <button type="button" disabled={!!account.action} onClick={() => void leave(false)}>
                {account.action === 'logout' ? 'Saindo…' : 'Sair da conta'}
              </button>
            </div>
          </> : <>
            {account.expired && <p className="access-session-status" role="status">Sua sessão expirou. Entre novamente.</p>}
            <AccessForm />
            <div className="access-guest">
              <span>Ou conheça a plataforma</span>
              <button type="button" disabled={!!account.action} onClick={() => void leave(true)}>
                {account.action === 'guest' ? 'Abrindo…' : 'Continuar sem conta'}<Arrow />
              </button>
            </div>
          </>}
        {error && <p className="access-feedback" role="alert">{error}</p>}
      </section>
    </main>
    <footer className="access-footer">Aprenda lógica de programação em português.</footer>
  </div>;
}
