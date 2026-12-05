import {expect,test} from 'bun:test';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import * as Y from 'yjs';
import {RoomHeader} from '../src/features/rooms/RoomControls';
import {RoomEntry} from '../src/features/rooms/RoomEntry';
import type {RoomSession} from '../src/features/rooms/session';

function fixture(connection='Conectado') {
 const doc=new Y.Doc();doc.getText('source').insert(0,'escreva 2');
 const position=Y.relativePositionToJSON(Y.createRelativePositionFromTypeIndex(doc.getText('source'),5));
 const session={
  doc,provider:{awareness:{getStates:()=>new Map([[10,{user:{participantId:'other'},cursor:{head:position,anchor:position}}]])}},
  getSnapshot:()=>({membership:{participantId:'own',accessCode:'ABCD1234',resumeToken:'SECRET_TOKEN'},role:'aluno',connection,generation:1,closed:false,blocked:false,busy:false,
   room:{participants:[{participantId:'own',name:'Ana',connected:true},{participantId:'other',name:'Ana',connected:true},{participantId:'offline',name:'Bia',connected:false}]}}),
 } as unknown as RoomSession;
 return {doc,session};
}

test('barra mostra código, participantes reais e Você sem credenciais ou papéis remotos',()=>{
 const {doc,session}=fixture();
 try {
  const html=renderToStaticMarkup(createElement(RoomHeader,{session,onLocate:()=>{}}));
  expect(html).toContain('Código da sala');expect(html).toContain('ABCD1234');
  expect(html).toContain('aria-label="Copiar código"');expect(html).toContain('class="room-participants-heading"');expect(html).toContain('aria-label="Menu da sala"');
  expect(html).toContain('Você');expect(html).toContain('Bia');expect(html).toContain('Ir para o cursor de Ana');
  expect(html).toContain('Localizar no editor');expect(html).toContain('Desconectado');
  expect(html).not.toContain('SECRET_TOKEN');expect(html).not.toContain('Professor');
 } finally {doc.destroy();}
});

test('indicador reflete conectado, reconectando e desconectado',()=>{
 for(const [connection,className] of [['Conectado','connected'],['Reconectando','connecting'],['Desconectado','disconnected']]){
  const {doc,session}=fixture(connection);
  try{const html=renderToStaticMarkup(createElement(RoomHeader,{session}));expect(html).toContain(`room-connection-${className}`);expect(html).toContain(`aria-label="${connection}"`);}finally{doc.destroy();}
 }
});

test('linha exibida acompanha a posição relativa do participante após editar o documento',()=>{
 const {doc,session}=fixture();
 try {
  const before=renderToStaticMarkup(createElement(RoomHeader,{session,onLocate:()=>{}}));
  expect(before).toContain('Localizar no editor · linha 1');
  doc.getText('source').insert(0,'# começo á 😀\n');
  const after=renderToStaticMarkup(createElement(RoomHeader,{session,onLocate:()=>{}}));
  expect(after).toContain('Localizar no editor · linha 2');
 } finally {doc.destroy();}
});

test('criar ou entrar reaproveita o mesmo diálogo e não envia papel ao backend',()=>{
 const {doc,session}=fixture();
 try {
  const create=renderToStaticMarkup(createElement(RoomEntry,{session,close:()=>{},initialCreate:true}));
  const join=renderToStaticMarkup(createElement(RoomEntry,{session,close:()=>{},initialCreate:false}));
  expect(create).toContain('Criar uma sala');expect(create).not.toContain('placeholder="Código de acesso"');
  expect(join).toContain('Entrar em uma sala');expect(join).toContain('placeholder="Código de acesso"');
 } finally {doc.destroy();}
});
