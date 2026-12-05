import { useId, useLayoutEffect, useRef } from 'react';
import { Icon } from '../../components/ui/Icon';
import { MAX_INPUTS } from '../../execution';
import './test-case-inputs.css';

export function TestCaseInputs({ inputs, onChange }: {
  inputs: string[];
  onChange: (inputs: string[]) => void;
}) {
  const help = useId();
  const lastInput = useRef<HTMLTextAreaElement>(null);
  const focusNewInput = useRef(false);

  useLayoutEffect(() => {
    if (!focusNewInput.current) return;
    focusNewInput.current = false;
    lastInput.current?.focus();
  }, [inputs.length]);

  return <fieldset className="test-case-inputs" aria-describedby={help}>
    <legend>Entradas do teste</legend>
    <p id={help}>Adicione um valor para cada vez que o programa executar <code>leia</code>. A leitura segue a ordem dos campos.</p>
    {inputs.length === 0 && <p className="quiet-note">Sem entradas neste teste.</p>}
    {inputs.map((value, index) => <div className="test-input-row" key={index}>
      <label>Entrada {index + 1}<textarea ref={index === inputs.length - 1 ? lastInput : undefined}
        rows={1} spellCheck={false} value={value}
        onChange={event => onChange(inputs.map((input, position) => position === index ? event.target.value : input))}/></label>
      <button type="button" className="test-input-remove" aria-label={`Remover entrada ${index + 1}`}
        title={`Remover entrada ${index + 1}`} onClick={() => onChange(inputs.filter((_, position) => position !== index))}>
        <Icon name="close"/>
      </button>
    </div>)}
    <button type="button" className="secondary-button" disabled={inputs.length >= MAX_INPUTS} onClick={() => {
      focusNewInput.current = true;
      onChange([...inputs, '']);
    }}>Adicionar entrada</button>
  </fieldset>;
}
