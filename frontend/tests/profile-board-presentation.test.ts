import {test,expect} from 'bun:test';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {LocalBoard} from '../src/features/board/LocalBoard';
import {LocalProfile} from '../src/features/profile/LocalProfile';
import {ProfileStats} from '../src/features/profile/ProfileStats';
import {photoIssue} from '../src/features/profile/model';
import {RoomHeader} from '../src/features/rooms/RoomControls';
import type {RoomSession} from '../src/features/rooms/session';
test('lousa contém ferramentas e estado vazio exato sem cabeçalho externo ou fechar',()=>{
 const html=renderToStaticMarkup(createElement(LocalBoard));
 expect(html).toContain('A lousa está vazia</p>');expect(html).not.toContain('ws-secondary-header');expect(html).not.toContain('Fechar lousa');expect(html).toContain('role="toolbar"');expect(html).toContain('aria-pressed="true"');
});
test('perfil oferece abertura acessível e mantém o diálogo e formulário fora da tela enquanto fechado',()=>{
 const html=renderToStaticMarkup(createElement(LocalProfile));
 expect(html).toContain('aria-label="Perfil"');expect(html).toContain('aria-haspopup="dialog"');expect(html).toContain('aria-expanded="false"');expect(html).not.toContain('aria-disabled');
 expect(html).toContain('class="profile-trigger-avatar"');expect(html).toMatch(/<span\b[^>]*class="profile-trigger-label"[^>]*>Perfil<\/span>/);
 expect(html).toContain('<svg');expect(html).not.toContain('role="dialog"');expect(html).not.toContain('<input');expect(html).not.toContain('<select');expect(html).not.toContain('<textarea');
});
test('estatísticas da conta mostram indicadores indisponíveis enquanto a consulta carrega',()=>{
 const html=renderToStaticMarkup(createElement(ProfileStats,{accountId:'conta-analisada'}));
 const values=Array.from(html.matchAll(/<dd\b[^>]*>(.*?)<\/dd>/g),match=>match[1]);
 expect(values).toEqual(['—','—','—']);
 expect(html.match(/aria-label="Não disponível"/g)).toHaveLength(3);
 expect(html).toContain('aria-label="Quantidade de desafios resolvidos indisponível"');
 expect(html).toContain('Carregando progresso…');
 expect(html).not.toContain('profile-activity');expect(html).not.toContain('Atividade');
 const content=html.replace(/<[^>]*>/g,'');
 expect(content).not.toMatch(/\d/);expect(content).toContain('Fácil');expect(content).toContain('Médio');expect(content).toContain('Difícil');
});
test('foto aceita os formatos locais previstos até o limite exato de 2 MiB',()=>{
 const limit=2*1024*1024;
 for(const type of ['image/png','image/jpeg','image/webp']){
  expect(photoIssue({type,size:1})).toBeNull();
  expect(photoIssue({type,size:limit})).toBeNull();
  expect(photoIssue({type,size:limit+1})).toContain('2 MB');
 }
 for(const type of ['image/svg+xml','application/pdf','text/plain',''])expect(photoIssue({type,size:1})).toContain('PNG, JPG ou WebP');
});
test('participantes são nomes do servidor; papel visual só é atribuído à participação local',()=>{
 const session={getSnapshot:()=>({membership:{participantId:'local',accessCode:'CODE'},role:'aluno',creator:true,room:{participants:[{participantId:'local',name:'Ana',color:'#123456',connected:true},{participantId:'remote',name:'Pedro',color:'#654321',connected:true}]},connection:'Conectado'})} as unknown as RoomSession;
 const html=renderToStaticMarkup(createElement(RoomHeader,{session,profile:{name:'Outro nome local',role:'professor'}}));
 expect(html).toContain('Ana');expect(html).toContain('Ir para o cursor de Pedro');expect(html).toContain('>Pedro</button>');expect(html).toContain('Professor');expect(html).not.toContain('class="avatar"');expect(html).not.toContain('#123456');expect(html).not.toContain('#654321');expect(html).not.toContain('Outro nome local');
});
