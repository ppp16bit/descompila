// Browser-only HTTP fixtures. Production always loads the published API records.
export const challengeFixtureTitles = [
  'Olá, mundo', 'Somando dois números', 'Variáveis e tipos', 'Troca de valores',
  'Par ou ímpar', 'Maior de dois números', 'Pode participar?', 'Triplo de um número',
  'Tabuada', 'Nota e conceito', 'Soma até N', 'Média de notas',
  'Contagem regressiva', 'Soma dos pares', 'Número primo', 'Fatorial', 'Sequência de Fibonacci',
] as const;

export const challengeFixtures = challengeFixtureTitles.map((title, index) => ({
  id: `fixture-${index + 1}`, title, status: 'active',
  difficulty: index < 8 ? 'easy' : index < 14 ? 'medium' : 'hard',
  description: `Enunciado publicado de ${title}.\nEspaços e saídas fazem parte do exemplo.`,
  initialSource: 'escreva "NÃO APLICAR AUTOMATICAMENTE"',
  testCases: title === 'Triplo de um número' ? [
    { inputs: ['5'], expectedOutput: '15\n' }, { inputs: ['8'], expectedOutput: '24\n' },
  ] : title === 'Somando dois números' ? [
    { inputs: ['2', '3'], expectedOutput: '5\n' }, { inputs: ['10', '7'], expectedOutput: '17\n' },
  ] : title === 'Tabuada' ? [{ inputs: ['3'], expectedOutput: '3\n6\n9\n12\n15\n18\n21\n24\n27\n30\n' }]
    : title === 'Olá, mundo' ? [{ inputs: [], expectedOutput: 'Olá, mundo\n' }]
    : title === 'Pode participar?' ? [
      { inputs: ['20'], expectedOutput: 'Pode participar\n' }, { inputs: ['15'], expectedOutput: 'Não pode participar\n' },
    ] : [{ inputs: ['5'], expectedOutput: '10\n' }],
  examples: title === 'Somando dois números' ? [['2', '3', '5'], ['10', '7', '17']].map(([left, right, sum]) => ({
    title: 'Somar', description: 'Some as entradas.', expression: [left, '+', right, '=', sum],
  })) : undefined,
  createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z',
}));

/** Keeps layout checks deterministic by stubbing the API before React mounts. */
export function challengeFixturePreload() {
  return `(()=>{
    const records=${JSON.stringify(challengeFixtures)};
    const summaries=records.map(({id,title,difficulty,status,testCases,createdAt,updatedAt})=>({id,title,difficulty,status,testCaseCount:testCases.length,createdAt,updatedAt}));
    const harness=window.challengeHarness={mode:'ready',requests:[],holdIds:[],missingIds:[],pending:[],released:0};
    const response=(value,status=200)=>new Response(JSON.stringify(value),{status,headers:{'Content-Type':'application/json'}});
    harness.release=id=>{const matches=harness.pending.filter(item=>item.id===id);harness.pending=harness.pending.filter(item=>item.id!==id);matches.forEach(item=>item.resolve(response(item.record)));harness.released+=matches.length;return matches.length};
    window.fetch=async(input,options)=>{
      const request=input instanceof Request?input:null,url=new URL(request?.url??String(input),location.href),method=(options?.method??request?.method??'GET').toUpperCase();
      if(url.origin===location.origin&&url.pathname==='/api/auth/session'&&method==='GET')return response({code:'invalid_session'},401);
      if(url.origin===location.origin&&url.pathname==='/api/check'&&method==='POST'){
        return response({lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[]});
      }
      if(url.origin===location.origin&&url.pathname==='/api/execute'&&method==='POST'){
        return response({output:'15\\n',lexicalDiagnostics:[],syntacticDiagnostics:[],semanticDiagnostics:[],runtimeDiagnostics:[],
          events:[],started:true,succeeded:true,cancelled:false,inputsConsumed:0,inputsRemaining:0});
      }
      window.previewNetwork.fetches++;
      const list=url.pathname==='/api/challenges',detail=/^\\/api\\/challenges\\/[^/]+$/.test(url.pathname);
      if(url.origin!==location.origin||method!=='GET'||(!list&&!detail)){window.previewNetwork.unexpectedFetches++;throw Error('Unexpected HTTP request in challenge browser harness')}
      harness.requests.push({method,path:url.pathname,search:url.search});
      if(list){
        if(harness.mode==='error')return response({error:{code:'internal_error',message:'Falha temporária'}},500);
        const offset=Number(url.searchParams.get('offset')??0),limit=Number(url.searchParams.get('limit')??20);
        return response({items:harness.mode==='empty'?[]:summaries.slice(offset,offset+limit),limit,offset,total:harness.mode==='empty'?0:summaries.length});
      }
      const id=decodeURIComponent(url.pathname.split('/').at(-1)),record=records.find(item=>item.id===id);
      if(!record||harness.missingIds.includes(id))return response({error:{code:'challenge_not_found',message:'Desafio inexistente'}},404);
      if(harness.holdIds.includes(id))return new Promise(resolve=>harness.pending.push({id,record,resolve}));
      return response(record);
    };
  })();`;
}
