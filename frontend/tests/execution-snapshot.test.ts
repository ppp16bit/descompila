import { expect, test } from 'bun:test';
import { snapshotChanges } from '../src/features/execution/snapshot';

test('snapshot distingue código alterado e entradas exatas, sem confundir [] e [""]', () => {
  expect(snapshotChanges(null, 'novo', [''])).toEqual({source:false,inputs:false});
  const snapshot = {source:'escreva valor', inputs:[' á\n😀 ', '']};
  expect(snapshotChanges(snapshot, snapshot.source, [' á\n😀 ', ''])).toEqual({source:false,inputs:false});
  expect(snapshotChanges(snapshot, 'escreva 1', [' á\n😀 ', ''])).toEqual({source:true,inputs:false});
  expect(snapshotChanges(snapshot, snapshot.source, ['', ' á\n😀 '])).toEqual({source:false,inputs:true});
  expect(snapshotChanges({source:'',inputs:[]}, '', ['']).inputs).toBe(true);
  expect(snapshotChanges(snapshot, snapshot.source).inputs).toBe(false);
  expect(snapshot.inputs).toEqual([' á\n😀 ', '']);
});
