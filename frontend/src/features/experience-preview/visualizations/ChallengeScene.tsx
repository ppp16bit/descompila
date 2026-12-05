import { useId } from 'react';
import type { TestCase } from '../../challenges/api';
import { outputLines } from '../../challenges/walkthrough/model';
import { AlgorithmScenes } from './algorithms';
import { Fundamentals } from './fundamentals';
import { LogicScenes } from './logic';
import { numeric } from './primitives';
import './scene.css';

const sceneLabels: Readonly<Record<number, readonly string[]>> = {
  1: ['Terminal vazio', 'Mensagem no terminal'],
  2: ['Número recebido', 'Uma posição à esquerda'],
  3: ['Valores iniciais nos baús', 'Valores em movimento', 'Valores trocados'],
  4: ['Dimensões do terreno', 'Uma fileira preenchida', 'Área preenchida'],
  5: ['Anos, meses e dias', 'Idade em dias'],
  6: ['Temperatura em Fahrenheit', 'Temperatura em Celsius'],
  7: ['Pontuações e pesos', 'Pontuação combinada'],
  8: ['Pontuação recebida', 'Estado da fase'],
  9: ['Quantidade de maçãs', 'Custo da compra'],
  10: ['Placar da partida', 'Resultado da partida'],
  11: ['Horas de início e fim', 'Passagem pela meia-noite', 'Duração da missão'],
  12: ['Pontuações recebidas', 'Pontuações ordenadas no pódio'],
  13: ['Medidas dos três lados', 'Resultado da formação do triângulo'],
  14: ['Código e chave disponíveis', 'Tentativa de acesso', 'Estado da porta'],
  15: ['Missões e pontos', 'Estado da conquista'],
  16: ['Escada vazia', 'Primeiros degraus', 'Escada completa'],
  17: ['Tentativas de divisor', 'Entradas conferidas', 'Resultado da divisão'],
  18: ['Moedas disponíveis', 'Moedas em coleta', 'Total de moedas'],
  19: ['Cristais recebidos', 'Cristais separados por intervalo'],
  20: ['Temperaturas registradas', 'Temperaturas máxima e mínima'],
  21: ['Inventário inicial', 'Itens registrados', 'Total e média do inventário'],
  22: ['Grade vazia', 'Primeira fileira de produtos', 'Grade de produtos completa'],
  23: ['Grade vazia', 'Bordas de cima e de baixo', 'Muralha completa'],
  24: ['Personagens e nome procurado', 'Resultado da busca'],
  25: ['Ordem inicial dos vagões', 'Ordem invertida dos vagões'],
  26: ['Cristais e multiplicador', 'Valores dos cristais multiplicados'],
  27: ['Dois inventários de origem', 'Inventário combinado por posição'],
  28: ['Valores recebidos', 'Linha da média e valores acima dela'],
  29: ['Blocos na ordem inicial', 'Blocos em ordem crescente'],
  30: ['Valores e índices do vetor', 'Posições dos valores que se repetem'],
};

export function challengeSceneStages(number: number, example: TestCase): readonly string[] {
  const labels = sceneLabels[number];
  if (!labels) return [];
  if (number === 11 && numeric(example.inputs[1]) > numeric(example.inputs[0])) {
    return [labels[0], labels[2]];
  }
  return labels;
}

export function ChallengeScene({ number, example, step }: { number: number; example: TestCase; step: number }) {
  const id = useId();
  const stages = challengeSceneStages(number, example);
  if (stages.length === 0) return null;
  const current = Math.max(0, Math.min(step, stages.length - 1));
  const final = current === stages.length - 1;
  const output = outputLines(example).filter(line => line.length > 0);
  const data = { lesson: number, inputs: example.inputs, output, step: current, final };
  const Illustration = number <= 10 ? Fundamentals : number <= 20 ? LogicScenes : AlgorithmScenes;

  return <svg className="challenge-scene" role="img" viewBox="0 0 320 152" preserveAspectRatio="xMidYMid meet"
    aria-labelledby={id + '-title'} aria-describedby={id + '-description'} data-challenge-scene={number} data-scene-step={current}>
    <title id={id + '-title'}>{stages[current]}</title>
    <desc id={id + '-description'}>{final
      ? 'Saída esperada. ' + output.join(', ')
      : (example.inputs.length ? 'Entradas. ' + example.inputs.join(', ') : 'Exemplo sem entradas.')}</desc>
    <g aria-hidden="true"><Illustration {...data}/></g>
  </svg>;
}
