import {h,icon,accountAvatar,petPhoto,roleLabel,emptyState,backButton} from '../ui.js';
import {api,session,photoUrl} from '../api.js';
import {galleryGrid,photoViewer} from '../gallery.js';
import {publicCommon,shelterIdentity,shelterAdoption,shelterSupport,lifestyleCommon,preferenceFields,shelterLifestyle,fieldValue} from '../form-schema.js';
import {petMeta,detailChips} from '../pet-details.js';
export function UserPage(container,{params,go}){
 const id=Number(params[0]);let alive=true,closePhoto=null;
 const page=h('section',{class:'page public-profile-page'},h('p',{class:'muted'},'Загрузка профиля…'));
 const title=h('h1',{class:'topbar-title'},'Профиль пользователя');
 container.append(h('header',{class:'topbar'},backButton(go),title),page);
 function infoSection(title,fields,details){
  const filled=fields.filter(f=>details[f.key]);
  if(!filled.length)return null;
  return h('section',{class:'surface detail-facts'},h('h2',null,title),h('dl',{class:'pet-facts'},...filled.map(f=>h('div',{class:'fact'},h('dt',null,f.label),h('dd',null,fieldValue(f,details[f.key]))))));
 }
 async function load(){try{
  const [u,pets,photos]=await Promise.all([api.user(id),api.userPets(id),api.userPhotos(id)]);
  if(!alive)return;
  const my=u.id===session.user?.id,details=u.details||{},shelter=u.role==='shelter';title.textContent=shelter?'Профиль приюта':'Профиль пользователя';
  const cards=(pets||[]).map(p=>h('article',{class:'surface owned-card'},
   h('button',{class:'owned-photo-button',onclick:()=>go('#/pet/'+p.id),'aria-label':'Открыть анкету '+p.name},petPhoto(photoUrl(p.photos?.[0]),'owned-photo')),
   h('div',{class:'owned-body'},h('button',{class:'text-link pet-name',onclick:()=>go('#/pet/'+p.id)},p.name),h('p',{class:'muted'},petMeta(p)),detailChips(p),h('span',{class:'chip-light'},p.status==='available'?'Ищет дом':'Пристроен'),h('button',{class:'btn btn-soft',onclick:()=>go('#/pet/'+p.id)},'Посмотреть анкету'))));
  page.replaceChildren(...[
   h('section',{class:'surface public-profile-hero'},accountAvatar(photoUrl(u.avatar_url),u.display_name,'public-avatar'),h('div',{class:'public-profile-identity'},h('span',{class:'chip-light'},roleLabel(u.role)),h('h2',null,u.display_name),u.location&&h('p',{class:'pet-owner-line'},icon('pin',17),u.location),h('p',{class:'public-bio'},u.bio||'Пользователь пока не добавил описание.')),my&&h('button',{class:'btn btn-primary',onclick:()=>go('#/profile')},'Редактировать')),
   infoSection(shelter?'О приюте':'О пользователе',shelter?shelterIdentity:publicCommon,details),
   shelter&&photos.length>0&&h('section',{class:'surface detail-facts'},h('h2',null,'Фотогалерея приюта'),galleryGrid(photos,{onOpen:p=>{closePhoto?.();closePhoto=photoViewer(p);}})),
   shelter&&infoSection('Знакомство и пристройство',shelterAdoption,details),
   shelter&&infoSection('Помощь и контакты',shelterSupport,details),
   infoSection(shelter?'Условия пристройства':'Образ жизни и опыт',shelter?shelterLifestyle:lifestyleCommon,details),
   !shelter&&infoSection('Предпочтения при выборе питомца',preferenceFields,details),
   h('div',{class:'section-head profile-pets-head'},h('h2',null,'Анкеты питомцев'),h('span',{class:'muted'},String(cards.length))),
   cards.length?h('div',{class:'owned-grid'},cards):h('section',{class:'surface empty-profile-pets'},'У пользователя пока нет опубликованных анкет питомцев.')].filter(Boolean));
 }catch(e){if(alive)page.replaceChildren(emptyState({title:'Профиль недоступен',text:e.message,actions:[h('button',{class:'btn btn-soft',onclick:load},'Повторить')]}));}}
 load();return()=>{alive=false;closePhoto?.();};
}
