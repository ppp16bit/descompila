import { useEffect, useId, useRef, useState, type KeyboardEvent, type FormEvent } from 'react';
import { accessErrors, type AccessErrors, type AccessMode, type AccessRole } from './model';

const modes: AccessMode[] = ['login', 'register'];

export function AccessForm() {
  const id = useId();
  const [mode, setMode] = useState<AccessMode>('login');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<AccessRole>('aluno');
  const [revealed, setRevealed] = useState(false);
  const [errors, setErrors] = useState<AccessErrors>({});
  const [feedback, setFeedback] = useState('');
  const nameInput = useRef<HTMLInputElement>(null);
  const passwordInput = useRef<HTMLInputElement>(null);
  const feedbackElement = useRef<HTMLParagraphElement>(null);
  const tabs = useRef<(HTMLButtonElement | null)[]>([]);
  const registering = mode === 'register';

  useEffect(() => { if (feedback) feedbackElement.current?.focus(); }, [feedback]);

  function selectMode(next: AccessMode) {
    if (next === mode) return;
    setMode(next);
    setPassword('');
    setRevealed(false);
    setErrors({});
    setFeedback('');
  }
  function tabKey(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    let next: number;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') next = (index + 1) % modes.length;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = modes.length - 1;
    else return;
    event.preventDefault();
    selectMode(modes[next]);
    tabs.current[next]?.focus();
  }
  function changed(field: keyof AccessErrors) {
    setErrors(current => ({ ...current, [field]: undefined }));
    setFeedback('');
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const next = accessErrors(mode, { name, password, role });
    setErrors(next);
    if (next.name) { nameInput.current?.focus(); return; }
    if (next.password) { passwordInput.current?.focus(); return; }
    if (next.role) return;
    // Deliberately no account, session, storage or network side effects.
    setPassword('');
    setRevealed(false);
    setFeedback(`O ${registering ? 'cadastro' : 'login'} ainda não está disponível. Continue sem conta para abrir a plataforma.`);
  }

  return <div className="access-form-shell">
    <div className="access-tabs" role="tablist" aria-label="Acesso à plataforma">
      {modes.map((item, index) => <button key={item} ref={element => { tabs.current[index] = element; }}
        id={`${id}-${item}-tab`} type="button" role="tab" aria-selected={mode === item}
        aria-controls={`${id}-panel`} tabIndex={mode === item ? 0 : -1}
        onClick={() => selectMode(item)} onKeyDown={event => tabKey(event, index)}>
        {item === 'login' ? 'Entrar' : 'Criar conta'}
      </button>)}
    </div>
    <div id={`${id}-panel`} role="tabpanel" aria-labelledby={`${id}-${mode}-tab`}>
      <div className="access-form-heading">
        <h2>{registering ? 'Crie sua conta' : 'Acesse sua conta'}</h2>
        <p>{registering ? 'Comece com seu nome e uma senha.' : 'Informe seus dados para continuar.'}</p>
      </div>
      <form className="access-form" onSubmit={submit} noValidate>
        <div className="access-field">
          <label htmlFor={`${id}-name`}>Nome</label>
          <input ref={nameInput} id={`${id}-name`} name="name" autoComplete="username" value={name}
            placeholder="Como você se chama?" required aria-invalid={Boolean(errors.name)}
            aria-describedby={errors.name ? `${id}-name-error` : undefined}
            onChange={event => { setName(event.target.value); changed('name'); }}/>
          {errors.name && <p className="access-field-error" id={`${id}-name-error`}>{errors.name}</p>}
        </div>
        {registering && <fieldset className="access-role-field">
          <legend>Como você participa?</legend>
          <div className="access-role-options">
            {(['aluno', 'professor'] as AccessRole[]).map(value => <label className="access-role-option" key={value}>
              <input type="radio" name="role" value={value} checked={role === value}
                onChange={() => { setRole(value); changed('role'); }}/>
              <span>{value === 'aluno' ? 'Aluno' : 'Professor'}</span>
            </label>)}
          </div>
          {errors.role && <p className="access-field-error">{errors.role}</p>}
        </fieldset>}
        <div className="access-field">
          <label htmlFor={`${id}-password`}>Senha</label>
          <div className="access-input-wrap">
            <input ref={passwordInput} id={`${id}-password`} name="password" type={revealed ? 'text' : 'password'}
              autoComplete={registering ? 'new-password' : 'current-password'} value={password}
              placeholder={registering ? 'Escolha uma senha' : 'Sua senha'} required
              aria-invalid={Boolean(errors.password)} aria-describedby={errors.password ? `${id}-password-error` : undefined}
              onChange={event => { setPassword(event.target.value); changed('password'); }}/>
            <button className="access-password-toggle" type="button" aria-label={revealed ? 'Ocultar senha' : 'Mostrar senha'}
              title={revealed ? 'Ocultar senha' : 'Mostrar senha'} aria-pressed={revealed} aria-controls={`${id}-password`}
              onClick={() => setRevealed(value => !value)}>
              <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z"/>
                <circle cx="12" cy="12" r="3"/>
                {revealed && <path d="m3 3 18 18"/>}
              </svg>
            </button>
          </div>
          {errors.password && <p className="access-field-error" id={`${id}-password-error`}>{errors.password}</p>}
        </div>
        <button className="access-submit" type="submit">
          <span>{registering ? 'Criar conta' : 'Entrar'}</span>
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M5 12h14m-6-6 6 6-6 6"/></svg>
        </button>
        {feedback && <p className="access-feedback" role="status" tabIndex={-1} ref={feedbackElement}>{feedback}</p>}
      </form>
    </div>
  </div>;
}
