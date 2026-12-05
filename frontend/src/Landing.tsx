import { type ReactNode } from 'react';
import { navigation } from './navigation';
import './style.css';

function Destination({ href, children, className, label }: {
  href: string | null; children: ReactNode; className?: string; label?: string;
}) {
  return href
    ? <a href={href} className={className} aria-label={label}>{children}</a>
    : <button type="button" aria-disabled="true" aria-label={label ? `${label} — indisponível` : undefined}
        className={className} title="Destino ainda não disponível">{children}</button>;
}

export default function Landing() {
  return <div className="landing">
    <header className="site-header">
      <a href="/" className="wordmark" aria-label="Caminho, página inicial">~/caminho</a>
      <div className="social-links">
        <Destination href={navigation.github} label="GitHub" className="social-link">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 .75a11.25 11.25 0 0 0-3.56 21.92c.56.1.77-.24.77-.54v-2.1c-3.13.68-3.79-1.33-3.79-1.33-.51-1.3-1.25-1.65-1.25-1.65-1.02-.7.08-.69.08-.69 1.13.08 1.72 1.16 1.72 1.16 1 1.72 2.63 1.22 3.27.93.1-.73.39-1.22.71-1.5-2.5-.29-5.13-1.25-5.13-5.56 0-1.23.44-2.24 1.16-3.03-.12-.28-.5-1.43.11-2.98 0 0 .95-.3 3.1 1.16a10.8 10.8 0 0 1 5.62 0c2.15-1.46 3.09-1.16 3.09-1.16.61 1.55.23 2.7.11 2.98.72.79 1.16 1.8 1.16 3.03 0 4.32-2.63 5.27-5.14 5.55.4.35.76 1.03.76 2.08v3.11c0 .3.21.65.78.54A11.25 11.25 0 0 0 12 .75Z" /></svg>
        </Destination>
        <Destination href={navigation.linkedin} label="LinkedIn" className="social-link">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20.5 2h-17A1.5 1.5 0 0 0 2 3.5v17A1.5 1.5 0 0 0 3.5 22h17a1.5 1.5 0 0 0 1.5-1.5v-17A1.5 1.5 0 0 0 20.5 2ZM8 19H5V9h3ZM6.5 7.6A1.7 1.7 0 1 1 6.5 4.2a1.7 1.7 0 0 1 0 3.4ZM19 19h-3v-5.2c0-1.4-.6-1.9-1.4-1.9-1 0-1.6.7-1.6 1.9V19h-3V9h2.9v1.4c.4-.7 1.3-1.6 2.8-1.6 2 0 3.3 1.3 3.3 4Z" /></svg>
        </Destination>
      </div>
    </header>
    <main>
      <div className="introduction">
        <h1>Caminho<span className="terminal-cursor" aria-hidden="true" /></h1>
        <p className="subtitle">Aprenda lógica de programação em português.</p>
        <p className="tagline">Escreva · Execute · Entenda · Compartilhe</p>
      </div>
      <div className="presentation">
        <p>Uma linguagem simples para aprender a programar e entender cada etapa da execução.</p>
        <p>Experimente a linguagem Caminho na plataforma <strong>Descompila</strong>. Resolva desafios e aprenda em salas colaborativas.</p>
      </div>
      <div className="actions">
        <Destination href={navigation.platform} className="button button-primary">Abrir plataforma</Destination>
        <Destination href={navigation.documentation} className="button button-secondary">Documentação</Destination>
      </div>
    </main>
  </div>;
}

