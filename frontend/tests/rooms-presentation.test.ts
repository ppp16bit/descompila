import {test,expect} from 'bun:test';
import {createElement} from 'react';
import {renderToReadableStream,renderToStaticMarkup} from 'react-dom/server';
import {ExecutionPanel} from '../src/features/execution/ExecutionPanel';
import type {ExecutionState} from '../src/features/execution/session';
import {RoomWorkspaceExecution} from '../src/features/rooms/RoomWorkspaceExecution';
import type {RoomSession} from '../src/features/rooms/session';
test('resultado compartilhado cancelado mantém saída parcial, diagnóstico e contadores',()=>{
 const state:ExecutionState={phase:'finished',message:'',snapshot:{source:'escreva 1',inputs:['5']},result:{output:'parcial\n',lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[],runtimeDiagnostics:[{message:'Execução interrompida',line:1,column:1}],events:[],started:true,succeeded:false,cancelled:true,inputsConsumed:1,inputsRemaining:0}};
 const html=renderToStaticMarkup(createElement(ExecutionPanel,{state,inputs:[],onInputs:()=>{},nextID:()=>1,tab:'Console',setTab:()=>{},locate:()=>{},close:()=>{},cancel:()=>{}}));
 expect(html).toContain('parcial\n');expect(html).toContain('Cancelamento confirmado pelo servidor');expect(html).toContain('Código e entradas desta saída');
 const diagnostics=renderToStaticMarkup(createElement(ExecutionPanel,{state,inputs:[],onInputs:()=>{},nextID:()=>1,tab:'Diagnósticos',setTab:()=>{},locate:()=>{},close:()=>{},cancel:()=>{}}));
 expect(diagnostics).toContain('Execução interrompida');expect(diagnostics).toContain('Linha 1, coluna 1');
});

test('edição posterior preserva resultado e snapshot compartilhados e bloqueia posições antigas',async()=>{
 const snapshot={source:'escreva valor',inputs:[' á\n😀 ', '']};
 const result={output:'parcial\n',lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[],runtimeDiagnostics:[{message:'Falha',line:1,column:7}],events:[{category:'runtime_error',position:{line:1,column:7},data:{message:'Falha'}}],started:true,succeeded:false,cancelled:false,inputsConsumed:1,inputsRemaining:1};
 const state={draft:{items:[{id:1,value:'novo'}],dirty:true,conflict:false},membership:{participantId:'a'},room:{participants:[]},status:{id:'run',state:'finished',participantName:'Ana'},execution:{phase:'finished',snapshot,result,message:''}};
 const session={getSnapshot:()=>state,editInputs:()=>{},nextInputID:()=>2,canExecute:()=>false} as unknown as RoomSession;
 const props={session,source:'escreva 2',tab:'Console' as const,setTab:()=>{},locate:()=>{},close:()=>{}};
 const output=renderToStaticMarkup(createElement(RoomWorkspaceExecution,props));
 expect(output).toContain('O código e as entradas mudaram');
 expect(output).toContain('parcial\n');
 expect(output).toContain('escreva valor');expect(output).toContain(' á\n😀 ');expect(output).toContain('(vazia)');
 const diagnostics=renderToStaticMarkup(createElement(RoomWorkspaceExecution,{...props,tab:'Diagnósticos'}));
 expect(diagnostics).toContain('Execute novamente para atualizar os diagnósticos');expect(diagnostics).not.toContain('Linha 1, coluna 7');
 const summary=renderToStaticMarkup(createElement(RoomWorkspaceExecution,{...props,tab:'Console'}));
 expect(summary).toContain('<dt>Entradas lidas</dt><dd>1</dd>');
 expect(summary).toContain('<dt>Entradas restantes</dt><dd>1</dd>');
 expect(summary).toContain('O código e as entradas mudaram');
 expect(summary).toContain('Entradas usadas (2)');
 expect(summary).toContain('novo');
 expect(summary).toContain(' á\n😀 ');
 const renderTrace = async (source: string) => {
  const stream = await renderToReadableStream(createElement(RoomWorkspaceExecution, {...props, source, tab:'Passo a passo'}));
  await stream.allReady;
  return (await new Response(stream).text()).replaceAll('<!-- -->', '');
 };
 const staleTrace = await renderTrace(props.source);
 expect(staleTrace).toContain('<code>escreva valor</code>');
 expect(staleTrace).not.toContain('Ir para a linha');
 const currentTrace = await renderTrace(snapshot.source);
 expect(currentTrace).toContain('Ir para a linha 1');
 expect(state.execution.snapshot).toEqual(snapshot);expect(state.execution.result).toBe(result);
});

test('o console da sala relaciona a saída parcial ao próximo valor de entrada', () => {
 const snapshot={source:'leia valor',inputs:[]};
 const state:ExecutionState={phase:'finished',message:'',snapshot,result:{output:'parcial\n',
   lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[],runtimeDiagnostics:[],events:[],
   started:true,succeeded:false,cancelled:false,inputsConsumed:0,inputsRemaining:0,
   error:{code:'input_exhausted',message:'Faltaram entradas',hint:{code:'missing_input',message:'No Console, forneça o próximo valor.',example:'leia idade'}}}};
 const props={state,inputs:[],onInputs:()=>{},nextID:()=>1,setTab:()=>{},locate:()=>{},close:()=>{},cancel:()=>{},
   continuation:{snapshot,submit:()=>true}};
 const summary=renderToStaticMarkup(createElement(ExecutionPanel,{...props,tab:'Console'}));
 expect(summary).toContain('Próximo valor para');
 expect(summary).toContain('Aguardando entrada');
 expect(summary).not.toContain('Faltaram entradas');
 expect(summary).toContain('<textarea');
 expect(summary).toContain('parcial');
 expect(summary).toContain('Entradas usadas (0)');
 expect(summary).not.toContain('Participantes');
 expect(summary).toContain('Enviar valor');
 expect(summary).not.toContain('>Entradas</button>');
 expect(summary).not.toContain('>Saída</button>');
 const stale=renderToStaticMarkup(createElement(ExecutionPanel,{...props,continuation:undefined,tab:'Console'}));
 expect(stale).toContain('Execute a versão atual');
 expect(stale).toContain('Como resolver');
 expect(stale).not.toContain('Enviar valor');
});
