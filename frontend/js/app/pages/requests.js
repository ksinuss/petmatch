import {h,icon,toast,emptyState,petPhoto,profileLink} from '../ui.js';
import {api,session,photoUrl} from '../api.js';
const canChat = r => r.status !== 'declined' && (typeof r.chat_available === 'boolean' ? r.chat_available : r.adoption_mode === 'open' || ['approved','meeting','adopted'].includes(r.status));
const labels={new:'Новая заявка',review:'На рассмотрении',approved:'Подтверждена',meeting:'Назначена встреча',adopted:'Питомец пристроен',declined:'Отклонена'};
export function RequestsPage(container,{go}){
 let alive=true,rows=[],filter='all',loading=false,key='',revision=0;
 const list=h('div',{class:'request-list'});
 const count=h('span',{class:'requests-count'},'Загрузка…');
 const tabs=h('div',{class:'filter-pills'});
 const refresh=h('button',{class:'btn btn-soft',onclick:()=>load(true)},icon('refresh',16),'Обновить');
 container.append(h('header',{class:'topbar'},h('h1',{class:'topbar-title'},'Заявки на знакомство'),refresh),h('section',{class:'page requests-page'},
  h('p',{class:'page-lead'},'Следите за ответами владельцев и общайтесь в чатах. В защищённом режиме сначала требуется подтверждение.'),
  h('div',{class:'surface request-summary'},h('div',null,h('span',{class:'muted'},'Всего заявок'),h('strong',{class:'summary-number',id:'req-total'},'—')),h('div',null,h('span',{class:'muted'},'Ожидают подтверждения'),h('strong',{class:'summary-number',id:'req-pending'},'—')),h('div',null,h('span',{class:'muted'},'Доступные чаты'),h('strong',{class:'summary-number',id:'req-chats'},'—'))),
  h('div',{class:'catalog-toolbar'},tabs,count),list));
 function drawTabs(){tabs.replaceChildren(...[['all','Все'],['incoming','Входящие'],['outgoing','Исходящие']].map(([v,l])=>h('button',{class:'filter-pill'+(filter===v?' active':''),onclick:()=>{filter=v;drawTabs();draw();}},l)));}
 async function load(force=false){if(loading||!alive)return;loading=true;refresh.disabled=true;const snapshot=revision;try{const next=await api.adoptionRequests();if(!alive||snapshot!==revision)return;const nextKey=JSON.stringify(next);if(force||nextKey!==key){rows=next;key=nextKey;draw();}}catch(e){if(alive&&(force||!key))list.replaceChildren(emptyState({title:'Не удалось загрузить заявки',text:e.message}));}finally{loading=false;refresh.disabled=false;}}
 function draw(){
  const uid=session.user?.id;
  count.textContent='Заявок: '+rows.length;
  container.querySelector('#req-total').textContent=rows.length;
  container.querySelector('#req-pending').textContent=rows.filter(r=>!canChat(r)&&['new','review'].includes(r.status)).length;
  container.querySelector('#req-chats').textContent=rows.filter(canChat).length;
  const shown=rows.filter(r=>filter==='all'||(filter==='incoming'?r.owner_id===uid:r.user_id===uid));
  if(!shown.length){list.replaceChildren(emptyState({title:'Заявок пока нет',text:'Отметьте понравившегося питомца или дождитесь обращения от будущего хозяина.',actions:[h('button',{class:'btn btn-primary',onclick:()=>go('#/feed')},'К питомцам')]}));return;}
  list.replaceChildren(...shown.map(render));
 }
 function render(r){
  const available=canChat(r), incoming=r.owner_id===session.user?.id,finished=['declined','adopted'].includes(r.status);
  const controls=h('div',{class:'request-buttons'});
  const primary=h('div',{class:'request-primary'});
  const partnerId=incoming?r.user_id:r.owner_id;
  const partnerName=incoming?r.user_name:r.owner_name;
  const partnerAvatar=incoming?r.user_avatar:r.owner_avatar;
  const change=async(next,btn)=>{
   if(next==='adopted' && !window.confirm('Подтвердить пристройство питомца «'+r.pet_name+'»? Анкета исчезнет из ленты, остальные заявки будут отклонены.'))return;
   if(next==='declined' && !window.confirm('Отклонить заявку на питомца «'+r.pet_name+'»? Чат станет недоступен.'))return;
   btn.disabled=true;try{const updated=await api.updateRequestStatus(r.id,next);if(!alive)return;revision++;r.status=updated.status||next;r.match_id=updated.match_id||0;r.chat_available=typeof updated.chat_available==='boolean'?updated.chat_available:canChat({...r,chat_available:undefined});key=JSON.stringify(rows);draw();toast('Статус обновлён','success');await load(true);}catch(e){toast(e.message,'error');btn.disabled=false;}};
  const button=(label,next,cls)=>{const b=h('button',{class:'btn '+cls,onclick:()=>change(next,b)},label);return b;};
  if(available){
   const chat=h('button',{class:'btn btn-primary chat-direct',onclick:async()=>{
    chat.disabled=true;
    try{
     const result=await api.requestChat(r.id);
     if(!result.match_id)throw new Error('Чат пока недоступен. Обновите заявки.');
     if(alive)go('#/chat/'+result.match_id+'/requests');
    }catch(e){if(alive){toast(e.message==='Маршрут не найден'?'Проверьте версию сервера и обновите страницу.':e.message,'error');await load(true);}}
    finally{chat.disabled=false;}
   }},icon('chat',18),'Перейти в чат');
   primary.append(chat,h('span',{class:'chat-subtitle'},'Написать '+(incoming?'будущему хозяину':'владельцу')));
  }else if(!finished){
   primary.append(h('button',{class:'btn chat-direct',disabled:true},icon('chat',18),'Чат после подтверждения'));
   if(incoming)primary.append(button('Подтвердить заявку','approved','btn-primary'));
  }
  if(incoming&&!finished){
   if(r.status==='new')controls.append(button('На рассмотрение','review','btn-soft'));
   if(available&&r.status!=='meeting')controls.append(button('Назначить встречу','meeting','btn-soft'));
   if(available)controls.append(button('Подтвердить пристройство','adopted','btn-soft'));
   controls.append(button('Отклонить','declined','btn-outline danger-text'));
  }
  const rawDate=r.created_at||'';const date=new Date(rawDate.includes('T')?rawDate:rawDate.replace(' ','T')+'Z');
  return h('article',{class:'request-card'},
   h('button',{class:'request-photo-button','aria-label':'Открыть анкету '+r.pet_name,onclick:()=>go('#/pet/'+r.pet_id)},petPhoto(photoUrl(r.photo),'request-photo')),
   h('div',{class:'request-main'},h('div',{class:'request-heading'},h('button',{class:'text-link pet-name',onclick:()=>go('#/pet/'+r.pet_id)},r.pet_name),h('span',{class:'status status-'+r.status},labels[r.status]||r.status)),
   h('div',{class:'request-person'},h('span',{class:'muted'},incoming?'Будущий хозяин':'Владелец'),profileLink(partnerId,partnerName,photoUrl(partnerAvatar),go)),
   h('p',{class:'muted'},r.adoption_mode==='strict'?'Защищённый режим':'Обычный режим'),
   r.note&&h('p',{class:'request-note'},r.note),
   h('small',null,isNaN(date)?'':date.toLocaleDateString('ru-RU')),
   !available&&!finished&&incoming&&h('p',{class:'pending-note'},'Подтвердите заявку для открытия чата.'),
   controls),h('div',{class:'request-side'},primary,!available&&!finished&&!incoming&&h('span',{class:'waiting-indicator'},icon('info',16),'Ожидаем подтверждения владельца.')));
 }
 drawTabs();load(true);
 const timer=setInterval(()=>load(false),4000);
 return()=>{alive=false;clearInterval(timer);};
}
