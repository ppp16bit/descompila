import {test,expect} from 'bun:test';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {LocalBoard} from '../src/features/board/LocalBoard';
import {boardColors,eraseAlong,geometries,hitShape,isErased,moveShape,polygonPoints,recolorShape,shapeBounds,type Shape} from '../src/features/board/model';
import {BoardShape} from '../src/features/board/BoardShape';
import {attachmentIssue,attachmentURL} from '../src/features/attachments/model';

test('novas formas preservam os pontos e reconhecem o interior sem selecionar cantos exteriores',()=>{
 for(const tool of ['ellipse','triangle','diamond'] as const){
  const shape:Shape={id:1,tool,points:[{x:100,y:100},{x:0,y:0}]};
  expect(shapeBounds(shape)).toEqual({x:0,y:0,width:100,height:100});
  expect(hitShape(shape,{x:50,y:50})).toBe(true);
  expect(hitShape(shape,{x:0,y:0})).toBe(false);
  expect(hitShape(shape,{x:200,y:200})).toBe(false);
  expect(moveShape(shape,10,20).points).toEqual([{x:110,y:120},{x:10,y:20}]);
  expect(shape.points).toEqual([{x:100,y:100},{x:0,y:0}]);
 }
 const line:Shape={id:2,tool:'line',points:[{x:0,y:0},{x:100,y:100}]};
 expect(hitShape(line,{x:50,y:50})).toBe(true);expect(hitShape(line,{x:0,y:100})).toBe(false);
 expect(polygonPoints({...line,tool:'triangle'})).toEqual([{x:50,y:0},{x:100,y:100},{x:0,y:100}]);
 expect(polygonPoints({...line,tool:'diamond'})).toEqual([{x:50,y:0},{x:100,y:50},{x:50,y:100},{x:0,y:50}]);
 expect(hitShape({...line,tool:'ellipse',points:[{x:10,y:10},{x:10,y:100}]},{x:10,y:50})).toBe(true);
 expect(geometries.map(shape=>shape.id)).toEqual(['rectangle','ellipse','triangle','diamond','line']);
});

test('links são referências externas http(s), nunca execução de scripts ou caminhos locais',()=>{
 expect(attachmentURL('https://example.org/aula.pdf?x=1')).toBe('https://example.org/aula.pdf?x=1');
 expect(attachmentURL('http://localhost/material')).toBe('http://localhost/material');
 for(const url of ['javascript:alert(1)','data:text/html,<script>','file:///tmp/a.pdf','blob:test','/api/x','texto'])expect(attachmentURL(url)).toBeNull();
 const serverLimit = 64;
 for(const type of ['image/png','image/jpeg','image/webp','image/gif','application/pdf'])expect(attachmentIssue({type,size:serverLimit},serverLimit)).toBeNull();
 expect(attachmentIssue({type:'application/pdf',size:serverLimit+1},serverLimit)).not.toBeNull();
 for(const type of ['image/svg+xml','text/html','text/javascript',''])expect(attachmentIssue({type,size:1},serverLimit)).not.toBeNull();
});

test('barra permanece compacta com seletor de formas e anexos ficam na sala',()=>{
 const html=renderToStaticMarkup(createElement(LocalBoard));
 expect(html).toContain('aria-label="Mais formas"');expect(html).not.toContain('aria-label="Adicionar à lousa"');
 expect(html.match(/data-tool=/g)).toHaveLength(6);
 expect(html).toContain('A lousa está vazia');expect(html).not.toContain('ws-secondary-header');
});

test('borracha apaga só o trecho percorrido e cortes acompanham a movimentação sem mutação',()=>{
 const shape:Shape={id:1,tool:'line',points:[{x:0,y:40},{x:200,y:40}],color:'#c9a554'};
 const cut=eraseAlong(shape,[{x:100,y:0},{x:100,y:70}],10);
 expect(cut.id).toBe(shape.id);expect(cut.points).toBe(shape.points);expect(cut.color).toBe(shape.color);
 expect(shape.erasures).toBeUndefined();expect(isErased(cut,{x:100,y:40})).toBe(true);
 expect(hitShape(cut,{x:100,y:40})).toBe(false);expect(hitShape(cut,{x:20,y:40})).toBe(true);expect(hitShape(cut,{x:180,y:40})).toBe(true);
 const moved=moveShape(cut,20,30);expect(isErased(moved,{x:120,y:70})).toBe(true);expect(hitShape(moved,{x:40,y:70})).toBe(true);
 expect(cut.erasures![0].from).toEqual({x:100,y:0});expect(moved.erasures![0].from).toEqual({x:120,y:30});
 expect(eraseAlong(shape,[{x:1000,y:1000},{x:1200,y:1000}])).toBe(shape);
 const click=eraseAlong(shape,[{x:60,y:40}],8);expect(isErased(click,{x:60,y:40})).toBe(true);expect(hitShape(click,{x:90,y:40})).toBe(true);
});

test('cores são por objeto e incluem texto, forma e ponta da seta; máscaras preservam o desenho fora dos cortes',()=>{
 for(const tool of ['text','rectangle','arrow'] as const){
  const original:Shape={id:8,tool,points:[{x:20,y:40},{x:200,y:40}],text:'Olá'};
  const colored=recolorShape(original,boardColors[1].value);
  expect(original.color).toBeUndefined();expect(colored.color).toBe('#c9a554');
  const html=renderToStaticMarkup(createElement(BoardShape,{shape:eraseAlong(colored,[{x:40,y:40},{x:45,y:40}]),prefix:'test',selected:false}));
  expect(html).toContain('data-color="#c9a554"');expect(html).toContain('mask="url(#test-cut-8)"');
  expect(html).toContain('stroke:black');expect(html).toContain('fill:white');
  if(tool==='text')expect(html).toContain('fill:#c9a554');
  if(tool==='arrow'){expect(html).toContain('marker-end="url(#test-arrow-8)"');expect(html).toContain('fill:#c9a554;stroke:none');}
 }
 const html=renderToStaticMarkup(createElement(LocalBoard));expect(html).toContain('aria-label="Cor do desenho"');
});
