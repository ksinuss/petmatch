import { h, icon, petPhoto, ageLabel, typeLabel, profileLink } from './ui.js';
import { photoUrl } from './api.js';
import {petSections,petFields,fieldValue} from './form-schema.js';
export const labels = {
  sex: {male:'Мальчик',female:'Девочка'},
  size: {small:'Небольшой',medium:'Средний',large:'Крупный'},
  activity: {low:'Спокойный',medium:'Умеренный',high:'Активный'},
  yesno: {yes:'Да',no:'Нет',unknown:'Неизвестно'},
};
export const formatAge = p => p.age ? ageLabel(p.age) + (p.details?.age_months ? ' ' + p.details.age_months + ' мес.' : '') : p.details?.age_months ? p.details.age_months + ' мес.' : 'Меньше года';
export const petMeta = p => [p.details?.species&&p.type==='other'?p.details.species:typeLabel(p.type),formatAge(p),labels.sex[p.details?.sex]].filter(Boolean).join(' · ');
export const modeName = p => p.adoption_mode === 'strict' ? 'Защищённый режим' : 'Обычный режим';
export function facts(p,fields=petFields) {
 const d=p.details||{};
 return h('dl',{class:'pet-facts'},...fields.map(f=>h('div',{class:'fact'},h('dt',null,f.label),h('dd',null,fieldValue(f,d[f.key])||'Не указано'))));
}
export function factSections(p){
 return petSections.map(s=>h('section',{class:'surface detail-facts'},h('h2',null,s.title),facts(p,s.fields)));
}
export function detailChips(p) {
 const d=p.details||{};
 return h('div',{class:'pet-chips'},...[labels.sex[d.sex],labels.size[d.size],labels.activity[d.activity],d.location].filter(Boolean).map(t=>h('span',{class:'chip-light'},t)));
}
export function petTile(p,{go,action,skip,insight,bookmark,skipLabel="Пропустить",skipDisabled=false}={}) {
 return h('article',{class:'catalog-card'},
  h('button',{class:'catalog-photo-button',type:'button',onclick:()=>go?.('#/pet/'+p.id),'aria-label':'Открыть анкету '+p.name},petPhoto(photoUrl(p.photos?.[0]),'catalog-photo'),
    h('span',{class:'photo-badge'},p.adoption_mode==='strict'?'С подтверждением':'Чат сразу')),
  h('div',{class:'catalog-info'},
   h('div',{class:'catalog-title'},h('button',{class:'text-link pet-name',onclick:()=>go?.('#/pet/'+p.id)},p.name),h('span',{class:'age-pill'},formatAge(p)),bookmark),
   h('p',{class:'muted'},[typeLabel(p.type),p.details?.species||p.breed].filter(Boolean).join(' · ')),detailChips(p),
   h('p',{class:'catalog-description'},p.description||'Описание пока не добавлено.'),insight,
   h('div',{class:'pet-owner-line'},profileLink(p.owner_id,p.owner_name,photoUrl(p.owner_avatar),go)),
   h('div',{class:'catalog-actions'},skip&&h('button',{class:'btn btn-soft skip-btn',type:'button',disabled:skipDisabled,onclick:skip},icon('x',16),skipLabel),action||h('button',{class:'btn btn-soft',onclick:()=>go?.('#/pet/'+p.id)},'Подробнее'))));
}
export function showApplicationResult(p,result,go,onClose) {
 const close=()=>{overlay.remove();onClose?.();};
 const overlay=h('div',{class:'application-overlay',onclick:e=>{if(e.target===overlay)close();}},
  h('section',{class:'application-dialog',role:'dialog','aria-modal':'true','aria-label':'Заявка отправлена'},
   h('button',{class:'application-photo-link',onclick:()=>{close();go('#/pet/'+p.id);},'aria-label':'Открыть анкету '+p.name},petPhoto(photoUrl(p.photos?.[0]),'application-photo')),
   h('div',{class:'application-content'},
    h('span',{class:'success-mark'},icon('check',22)),
    h('h2',null,result.status==='declined'?'Заявка отклонена':'Заявка на знакомство'),
    h('button',{class:'text-link pet-name application-pet-name',onclick:()=>{close();go('#/pet/'+p.id);}},p.name),
    h('p',null,result.status==='declined'?'Владелец отклонил эту заявку.':result.match_id?'Заявка сохранена. Можно сразу написать владельцу.':'Заявка отправлена! Владелец должен подтвердить её, прежде чем откроется чат.'),
    (result.match_id>0&&result.status!=='declined')&&h('button',{class:'btn btn-primary btn-block',onclick:()=>{close();go('#/chat/'+result.match_id);}},icon('chat',18),'Перейти в чат'),
    h('button',{class:'btn btn-soft btn-block',onclick:()=>{close();go('#/requests');}},'Мои заявки'),
    h('button',{class:'btn btn-outline btn-block',onclick:close},'Продолжить просмотр'))));
 document.getElementById('app').append(overlay);overlay.querySelector('button')?.focus();
 return close;
}
