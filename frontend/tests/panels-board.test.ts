import {test,expect} from 'bun:test';
import {hitShape,moveShape,type Shape} from '../src/features/board/model';
import {panelForIncomingExecution} from '../src/pages/workspace/panels';
import {eventTitle} from '../src/features/execution/event-title';
test('títulos das etapas reconhecem eventos públicos e mantêm descrição genérica para futuras categorias',()=>{
 expect(eventTitle('declaration')).toBe('Declaração de variável');
 expect(eventTitle('output')).toBe('Saída');
 expect(eventTitle('future_event')).toBe('Evento de execução');
 expect(eventTitle('__proto__')).toBe('Evento de execução');
});
test('execução recebida não substitui lousa escolhida durante a requisição',()=>{
 expect(panelForIncomingExecution('none')).toBe('none');
 for(const current of ['board','chat','execution'] as const)expect(panelForIncomingExecution(current)).toBe(current);
});
test('seleção e borracha localizam linhas completas, formas e texto; movimentação não muta o original',()=>{
 const arrow:Shape={id:1,tool:'arrow',points:[{x:0,y:0},{x:100,y:100}]};
 expect(hitShape(arrow,{x:50,y:50})).toBe(true);expect(hitShape(arrow,{x:50,y:90})).toBe(false);
 const rect:Shape={id:2,tool:'rectangle',points:[{x:100,y:100},{x:20,y:20}]};
 expect(hitShape(rect,{x:50,y:50})).toBe(true);
 const text:Shape={id:3,tool:'text',points:[{x:10,y:50}],text:'Olá 😀'};
 expect(hitShape(text,{x:20,y:40})).toBe(true);
 const moved=moveShape(rect,10,-10);expect(moved.points).toEqual([{x:110,y:90},{x:30,y:10}]);expect(rect.points[0]).toEqual({x:100,y:100});
 const pencil:Shape={id:4,tool:'pencil',points:[{x:10,y:10},{x:110,y:10}]};expect(hitShape(pencil,{x:60,y:10})).toBe(true);
});

test('diagnósticos agrupam todas as etapas e não mostram posições antigas após edição',async()=>{
 const {createElement}=await import('react');const {renderToStaticMarkup}=await import('react-dom/server');
 const {ExecutionPanel}=await import('../src/features/execution/ExecutionPanel');
 const result={output:'parcial',lexicalDiagnostics:[{message:'Erro léxico',line:1,column:2}],syntacticDiagnostics:[{message:'Erro sintático',line:2,column:3}],semanticDiagnostics:[{message:'Erro semântico',line:3,column:4}],runtimeDiagnostics:[{message:'Erro de execução',line:4,column:5,hint:{code:'division_by_zero',message:'Confira o divisor',example:'escreva 10 / 2'}}],events:[],started:true,succeeded:false,cancelled:false,inputsConsumed:0,inputsRemaining:0};
 const props={state:{phase:'finished' as const,result,snapshot:{source:'escreva 1',inputs:[]},message:''},inputs:[],onInputs:()=>{},nextID:()=>1,tab:'Diagnósticos' as const,setTab:()=>{},locate:()=>{},close:()=>{},cancel:()=>{}};
 const html=renderToStaticMarkup(createElement(ExecutionPanel,props));for(const diagnostic of [...result.lexicalDiagnostics,...result.syntacticDiagnostics,...result.semanticDiagnostics,...result.runtimeDiagnostics]){expect(html).toContain(diagnostic.message);expect(html).toContain(`Linha ${diagnostic.line}, coluna ${diagnostic.column}`);}
 expect(html).toContain('Como resolver');expect(html).toContain('Confira o divisor');expect(html).toContain('escreva 10 / 2');
 const stale=renderToStaticMarkup(createElement(ExecutionPanel,{...props,positionsAvailable:false}));expect(stale).toContain('O código foi editado');expect(stale).not.toContain('ws-diagnostic-group');
});
