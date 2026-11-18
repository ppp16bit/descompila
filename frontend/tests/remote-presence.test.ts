import { expect, test } from 'bun:test';
import {remoteLabelPosition} from '../src/features/editor/remote-presence';

test('nome remoto se mantém dentro do editor na primeira linha e nas bordas',()=>{
  const viewport={left:50,top:60,right:500,bottom:500};
  const first=remoteLabelPosition({left:90,top:62,right:92,bottom:80},{width:60,height:20},viewport);
  expect(first).toEqual({left:90,top:83,maxWidth:180,visible:true,inline:false});
  const end=remoteLabelPosition({left:498,top:190,right:500,bottom:210},{width:180,height:20},viewport);
  expect(end).toEqual({left:314,top:167,maxWidth:180,visible:true,inline:false});
  const start=remoteLabelPosition({left:49,top:190,right:51,bottom:210},{width:60,height:20},viewport);
  expect(start.left).toBe(56);
});

test('painel estreito limita nomes longos e rótulo não ultrapassa a borda inferior',()=>{
 const viewport={left:50,top:60,right:150,bottom:100};
 const result=remoteLabelPosition({left:135,top:90,right:137,bottom:100},{width:180,height:20},viewport);
 expect(result).toEqual({left:56,top:67,maxWidth:88,visible:true,inline:false});
 expect(result.left+result.maxWidth).toBeLessThanOrEqual(viewport.right-6);
 expect(result.top+20).toBeLessThanOrEqual(viewport.bottom-6);
});

test('nome fica no espaço após o código, com etiquetas sucessivas independentes',()=>{
 const viewport={left:50,top:40,right:650,bottom:400};
 const caret={left:90,top:80,right:92,bottom:98};
 const first=remoteLabelPosition(caret,{width:70,height:22},viewport,240);
 expect(first.inline).toBe(true);expect(first.left).toBe(252);expect(first.maxWidth).toBe(70);
 const second=remoteLabelPosition(caret,{width:85,height:22},viewport,first.left+first.maxWidth);
 expect(second.inline).toBe(true);expect(second.left).toBeGreaterThan(first.left+first.maxWidth);
 expect(first.top).toBe(second.top);expect(second.left+second.maxWidth).toBeLessThanOrEqual(viewport.right-6);
});

test('sem espaço após o texto, etiqueta usa hover junto ao cursor sem sair do editor',()=>{
 const viewport={left:50,top:40,right:300,bottom:400};
 const caret={left:250,top:80,right:252,bottom:98};
 const result=remoteLabelPosition(caret,{width:80,height:22},viewport,290);
 expect(result.inline).toBe(false);expect(result.left+80).toBeLessThanOrEqual(viewport.right-6);
 expect(result.visible).toBe(true);
 const offscreen=remoteLabelPosition({...caret,top:450,bottom:468},{width:80,height:22},viewport,290);
 expect(offscreen.visible).toBe(false);
});

test('cursor fora da área visível não deixa um nome flutuando sobre outra linha',()=>{
 const viewport={left:50,top:60,right:500,bottom:500};
 for(const caret of [
  {left:90,top:20,right:92,bottom:40}, {left:90,top:510,right:92,bottom:530},
  {left:520,top:100,right:522,bottom:120}, {left:20,top:100,right:22,bottom:120},
 ])expect(remoteLabelPosition(caret,{width:60,height:20},viewport).visible).toBe(false);
});
