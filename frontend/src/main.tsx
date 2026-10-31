import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import './style.css';

function App() {
  return <main><h1>Caminho</h1><p>Aprenda programação, um passo de cada vez.</p><p>A interface da plataforma está em construção.</p></main>;
}

createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>);
