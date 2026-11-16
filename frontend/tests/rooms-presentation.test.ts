import {test,expect} from 'bun:test';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {ExecutionPanel} from '../src/features/execution/ExecutionPanel';
import type {ExecutionState} from '../src/features/execution/session';
import {RoomWorkspaceExecution} from '../src/features/rooms/RoomWorkspaceExecution';
import type {RoomSession} from '../src/features/rooms/session';
test('resultado compartilhado cancelado mantém saída parcial, diagnóstico e contadores',()=>{
 const state:ExecutionState={phase:'finished',message:'',snapshot:{source:'exiba 1',inputs:['5']},result:{output:'parcial\n',lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[],runtimeDiagnostics:[{message:'Execução interrompida',line:1,column:1}],events:[],started:true,succeeded:false,cancelled:true,inputsConsumed:1,inputsRemaining:0}};
 const html=renderToStaticMarkup(createElement(ExecutionPanel,{shared:true,state,inputs:[],onInputs:()=>{},nextID:()=>1,tab:'Saída',setTab:()=>{},locate:()=>{},close:()=>{},cancel:()=>{}}));
 expect(html).toContain('parcial\n');expect(html).toContain('Cancelamento confirmado pelo servidor');expect(html).toContain('1 consumidas');expect(html).toContain('Código e entradas executados');
 const diagnostics=renderToStaticMarkup(createElement(ExecutionPanel,{shared:true,state,inputs:[],onInputs:()=>{},nextID:()=>1,tab:'Diagnósticos',setTab:()=>{},locate:()=>{},close:()=>{},cancel:()=>{}}));
 expect(diagnostics).toContain('Execução interrompida');expect(diagnostics).toContain('Linha 1, coluna 1');
});

test('edição posterior preserva resultado e snapshot compartilhados e bloqueia posições antigas',()=>{
 const snapshot={source:'exiba valor',inputs:[' á\n😀 ', '']};
 const result={output:'parcial\n',lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[],runtimeDiagnostics:[{message:'Falha',line:1,column:7}],events:[],started:true,succeeded:false,cancelled:false,inputsConsumed:1,inputsRemaining:1};
 const state={draft:{items:[{id:1,value:'novo'}],dirty:true,conflict:false},membership:{participantId:'a'},room:{participants:[]},status:{id:'run',state:'finished',participantName:'Ana'},execution:{phase:'finished',snapshot,result,message:''}};
 const session={getSnapshot:()=>state,editInputs:()=>{},nextInputID:()=>2} as unknown as RoomSession;
 const props={session,source:'exiba 2',tab:'Saída' as const,setTab:()=>{},locate:()=>{},close:()=>{}};
 const output=renderToStaticMarkup(createElement(RoomWorkspaceExecution,props));
 expect(output).toContain('O código mudou após esta execução');expect(output).toContain('As entradas foram alteradas');
 expect(output).toContain('parcial\n');expect(output).toContain('1 consumidas');expect(output).toContain('1 restantes');
 expect(output).toContain('exiba valor');expect(output).toContain(' á\n😀 ');expect(output).toContain('(vazia)');
 const diagnostics=renderToStaticMarkup(createElement(RoomWorkspaceExecution,{...props,tab:'Diagnósticos'}));
 expect(diagnostics).toContain('Execute novamente para atualizar os diagnósticos');expect(diagnostics).not.toContain('Linha 1, coluna 7');
 expect(state.execution.snapshot).toEqual(snapshot);expect(state.execution.result).toBe(result);
});
