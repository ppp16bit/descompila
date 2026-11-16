import { AccessForm } from '../../features/access/AccessForm';
import { routes } from '../../app/routes';
import { navigation } from '../../navigation';
import './access.css';

function Arrow({ back = false }: { back?: boolean }) {
  return <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d={back ? 'M19 12H5m6-6-6 6 6 6' : 'M5 12h14m-6-6 6 6-6 6'} />
  </svg>;
}

export default function AccessPage() {
  return <div className="access-page">
    <a className="access-skip" href="#access-content">Ir para o acesso</a>
    <header className="access-header">
      <a className="access-brand" href={routes.landing} aria-label="Caminho, página inicial">~/caminho</a>
      <a className="access-back" href={routes.landing}><Arrow back />Voltar ao início</a>
    </header>
    <main className="access-main" id="access-content">
      <div className="access-intro">
        <span className="access-mark" aria-hidden="true">.cam</span>
        <h1>Entre <span>no Caminho.</span></h1>
        <p>Seu editor, desafios e salas colaborativas em um só lugar.</p>
        <a className="access-docs" href={navigation.documentation}>Ver documentação<Arrow /></a>
      </div>
      <section className="access-form-pane" aria-label="Acesso à plataforma">
        <AccessForm />
        <div className="access-guest">
          <span>Ou conheça a plataforma</span>
          <a href={routes.workspace}>Continuar sem conta<Arrow /></a>
        </div>
      </section>
    </main>
    <footer className="access-footer">Aprenda lógica de programação em português.</footer>
  </div>;
}
