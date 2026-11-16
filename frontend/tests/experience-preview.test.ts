import { expect, test } from 'bun:test';
import { idleSimulation, initialCases, initialSource, simulationReducer as reduce, type Action } from '../src/features/experience-preview/model';
const start = (patch: Partial<Extract<Action, {type:'start'}>> = {}): Action => ({ type:'start',mode:'challenge',scenario:'success',source:'código editável',inputs:['', ' á\n😀 '],multipleReads:true,...patch });
test('editor vazio captura somente o documento, sem incorporar a mensagem visual de boas-vindas', () => {
 const idle=idleSimulation();
 expect(idle.snapshot).toBeNull();
 const empty=reduce(idle,start({source:initialSource,inputs:[]}));
 expect(empty.snapshot).toEqual({source:'',inputs:[]});
 const written=reduce(empty,start({source:'exiba "Olá"',inputs:['']}));
 expect(written.snapshot).toEqual({source:'exiba "Olá"',inputs:['']});
});
test('prévia captura snapshot independente sem interpretar o código e ignora conclusão obsoleta', () => {
 const action = start(); if(action.type!=='start')throw Error();
 const running = reduce(idleSimulation(), action);action.inputs[0]='mudou';
 expect(running.snapshot?.inputs).toEqual(['', ' á\n😀 ']);
 const reset = reduce(running,{type:'reset'});
 expect(reduce(reset,{type:'advance',id:running.id,tests:initialCases})).toBe(reset);
});
test('estados demonstrativos incluem aprovação, saída diferente e erro separado do resultado', () => {
 for(const scenario of ['success','wrong_output','error'] as const){
  const run=reduce(idleSimulation(),start({scenario}));
  const done=reduce(run,{type:'advance',id:run.id,tests:initialCases});
  expect(done.phase).toBe(scenario==='error'?'error':'finished');
  expect(done.cases.map(c=>c.status)).toEqual(scenario==='success'?['passed','passed','passed']:scenario==='wrong_output'?['passed','passed','wrong_output']:['execution_error','execution_error','execution_error']);
  expect(done.diagnostics.length).toBe(scenario==='error'?1:0);
  if(scenario==='wrong_output'){expect(done.cases[2].output).toBe('12\n');expect(done.cases[2].expected).toBe('15\n');}
 }
});
test('leituras simuladas preservam Unicode, vazio e espaços e só recebem no estado de espera', () => {
 let run=reduce(idleSimulation(),start({mode:'room'}));
 expect(reduce(run,{type:'answer',value:'ignorada'})).toBe(run);
 run=reduce(run,{type:'advance',id:run.id,tests:[]});expect(run.phase).toBe('waiting');
 run=reduce(run,{type:'answer',value:' Pedro á 😀 '});expect(run.phase).toBe('sent');
 run=reduce(run,{type:'advance',id:run.id,tests:[]});expect(run.phase).toBe('waiting');
 run=reduce(run,{type:'answer',value:''});expect(run.phase).toBe('finished');
 expect(run.answers).toEqual([' Pedro á 😀 ','']);expect(run.output).toBe('Olá,  Pedro á 😀 . Você tem  anos.\n');
});
test('cancelar conserva dados parciais e invalida a batida posterior da simulação', () => {
 let run=reduce(idleSimulation(),start({mode:'room'}));run=reduce(run,{type:'advance',id:run.id,tests:[]});
 run=reduce(run,{type:'answer',value:'Pedro'});run=reduce(run,{type:'cancel'});
 expect(run.phase).toBe('cancelled');expect(run.answers).toEqual(['Pedro']);
 expect(reduce(run,{type:'advance',id:run.id,tests:[]})).toBe(run);
});
