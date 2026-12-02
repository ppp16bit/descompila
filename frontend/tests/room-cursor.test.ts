import { expect, test } from 'bun:test';
import * as Y from 'yjs';
import { participantCursor } from '../src/features/rooms/cursor';

function presence(doc:Y.Doc,participantId:string,index:number,name='Ana') {
  const position=Y.relativePositionToJSON(Y.createRelativePositionFromTypeIndex(doc.getText('source'),index));
  return {user:{participantId,name},cursor:{anchor:position,head:position}};
}

test('localização usa participação canônica, não nomes duplicados ou clientID',()=>{
  const doc=new Y.Doc();
  try {
    doc.getText('source').insert(0,'escreva "á😀"\nescreva 2');
    const states=[presence(doc,'first',1),presence(doc,'second',14),{user:{name:'Ana'},cursor:presence(doc,'unused',8).cursor}];
    expect(participantCursor(doc,states,'second')).toBe(14);
    expect(participantCursor(doc,states,'first')).toBe(1);
    expect(participantCursor(doc,states,'missing')).toBeNull();
  } finally {doc.destroy();}
});

test('posições relativas acompanham inserções e exclusões após a presença recebida',()=>{
  const doc=new Y.Doc();
  try {
    const source=doc.getText('source');source.insert(0,'escreva 2');
    const state=presence(doc,'p',6);
    source.insert(0,'# linha\n');
    expect(participantCursor(doc,[state],'p')).toBe(14);
    source.delete(0,8);
    expect(participantCursor(doc,[state],'p')).toBe(6);
    expect(participantCursor(doc,[presence(doc,'p',0)],'p')).toBe(0);
  } finally {doc.destroy();}
});

test('cursores de outros documentos, tipos, posições ausentes ou malformadas não geram salto',()=>{
  const doc=new Y.Doc(),other=new Y.Doc();
  try {
    doc.getText('source').insert(0,'fonte');other.getText('source').insert(0,'outra');
    const otherType=Y.relativePositionToJSON(Y.createRelativePositionFromTypeIndex(doc.getText('other'),0));
    for(const state of [
      null,[],{}, {user:{participantId:'p'},cursor:null},
      {user:{participantId:'p'},cursor:{head:{}}},
      {user:{participantId:'p'},cursor:{head:{tname:'source',item:{client:'wrong',clock:0}}}},
      {user:{participantId:'p'},cursor:{head:{tname:'source',assoc:Infinity}}},
      {user:{participantId:'p'},cursor:{head:otherType}},presence(other,'p',2),
    ])expect(participantCursor(doc,[state],'p')).toBeNull();
  } finally {doc.destroy();other.destroy();}
});

test('posição no documento vazio permanece válida e presença removida não tem destino',()=>{
  const doc=new Y.Doc();
  try {
    expect(participantCursor(doc,[presence(doc,'p',0)],'p')).toBe(0);
    expect(participantCursor(doc,[],'p')).toBeNull();
  } finally {doc.destroy();}
});
