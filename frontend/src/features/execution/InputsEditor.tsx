import { moveProgramInput, MAX_INPUTS, type ProgramInput } from '../../execution';

export function InputsEditor({ inputs, onChange, nextID }: { inputs: ProgramInput[]; onChange: (inputs: ProgramInput[]) => void; nextID: () => number }) {
  return <div className="ws-inputs">
    <h2>Entradas do programa</h2><p>Cada item será entregue a um <code>leia</code>, na ordem em que as leituras forem executadas.</p>
    {inputs.length === 0 && <p className="ws-empty">Nenhuma entrada: <code>[]</code>. Adicione um item vazio para enviar <code>[""]</code>.</p>}
    <ol>{inputs.map((input, index) => <li key={input.id}>
      <label htmlFor={`ws-input-${input.id}`}>Entrada {index + 1}</label>
      <textarea id={`ws-input-${input.id}`} rows={3} spellCheck={false} value={input.value} onChange={e => onChange(inputs.map(item => item.id === input.id ? { ...item, value: e.target.value } : item))} />
      <div className="ws-input-actions">
        <button onClick={() => onChange(moveProgramInput(inputs, input.id, -1))} disabled={index === 0} aria-label={`Mover entrada ${index + 1} para cima`}>Subir</button>
        <button onClick={() => onChange(moveProgramInput(inputs, input.id, 1))} disabled={index === inputs.length - 1} aria-label={`Mover entrada ${index + 1} para baixo`}>Descer</button>
        <button onClick={() => onChange(inputs.filter(item => item.id !== input.id))} aria-label={`Remover entrada ${index + 1}`}>Remover</button>
      </div>
    </li>)}</ol>
    <button className="ws-add-input" onClick={() => onChange([...inputs, { id: nextID(), value: '' }])} disabled={inputs.length >= MAX_INPUTS}>+ Adicionar entrada</button>

  </div>;
}
