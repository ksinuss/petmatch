import {h, icon, toast, petPhoto, emptyState, profileLink, backButton} from '../ui.js';
import {api, session, photoUrl} from '../api.js';
import {watchPet} from '../feed-actions.js';
import {petMeta, modeName, factSections, detailChips, showApplicationResult} from '../pet-details.js';

export function PetPage(container,{params,go}) {
  let alive = true, close, watcher;
  const body = h('section',{class:'page pet-detail-page'},h('p',{class:'muted'},'Загрузка анкеты…'));
  container.append(h('header',{class:'topbar'},backButton(go),h('h1',{class:'topbar-title'},'Анкета питомца')),body);

  function actions(p) {
    if (p.owner_id === session.user?.id) {
      return h('button',{class:'btn btn-primary btn-lg',onclick:()=>go('#/edit-pet/'+p.id)},'Редактировать анкету');
    }
    const row = h('div',{class:'pet-detail-actions'});
    let busy = false;
    async function submit(apply) {
      if (busy) return;
      busy = row.inert = true;
      watcher?.record();
      try {
        if (apply) {
          const result = await api.createAdoptionRequest(p.id);
          if (!alive) return;
          p.request_status = result.status || 'new';
          close = showApplicationResult(p,result,go,()=>{close=null;});
        } else {
          await (p.is_favorite ? api.removeSavedPet(p.id) : api.savePet(p.id));
          if (!alive) return;
          p.is_favorite = !p.is_favorite;
          toast(p.is_favorite ? 'Сохранено в избранном без заявки' : 'Удалено из избранного','success');
        }
        drawActions();
      } catch (e) {
        if (alive) toast(e.message,'error');
      } finally {
        busy = row.inert = false;
      }
    }
    function drawActions() {
      row.replaceChildren();
      if (p.request_status) {
        row.append(h('button',{class:'btn btn-soft btn-lg',onclick:()=>go('#/requests')},icon('clipboard',18),'К моим заявкам'));
      } else if (p.status === 'available') {
        row.append(h('button',{class:'btn btn-primary btn-lg',onclick:()=>submit(true)},icon('heartFill',18),'Хочу познакомиться'));
      }
      if (p.is_favorite || (!p.request_status && !p.skipped && p.status === 'available')) {
        const label = p.is_favorite ? 'Убрать из избранного' : 'В избранное';
        row.append(h('button',{class:'icon-btn save-pet',title:label,'aria-label':label,onclick:()=>submit(false)},
          icon(p.is_favorite ? 'bookmarkFill' : 'bookmark',20)));
      }
    }
    drawActions();
    return row;
  }

  async function load() {
    try {
      const p = await api.pet(Number(params[0]));
      if (!alive) return;
      const currentPhoto = h('div',null,petPhoto(photoUrl(p.photos?.[0]),'detail-photo'));
      const gallery = h('div',{class:'detail-gallery'},currentPhoto);
      if (p.photos?.length > 1) gallery.append(h('div',{class:'detail-thumbnails'},...p.photos.map((src,i)=>
        h('button',{class:'detail-thumb','aria-label':'Фото '+(i+1),onclick:()=>{
          currentPhoto.replaceChildren(petPhoto(photoUrl(src),'detail-photo'));
        }},petPhoto(photoUrl(src),'thumb-photo')))));
      body.replaceChildren(h('div',{class:'pet-detail-top'},gallery,
        h('div',{class:'detail-summary'},
          h('span',{class:'chip-light'},p.status==='available'?'Ищет дом':'Пристроен'),
          h('h2',null,p.name),h('p',{class:'detail-meta'},petMeta(p)),h('p',null,p.breed||''),detailChips(p),
          h('p',{class:'detail-description'},p.description||'Описание не указано.'),
          h('div',{class:'profile-owner-card'},h('span',{class:'muted'},'Владелец / куратор'),
            profileLink(p.owner_id,p.owner_name,photoUrl(p.owner_avatar),go,{size:'medium'})),
          h('p',{class:'mode-explanation'},modeName(p)+' · '+(p.adoption_mode==='strict'?'чат после подтверждения заявки':'чат откроется сразу после заявки')),
          actions(p))),
        ...factSections(p));
      if (p.owner_id !== session.user?.id && p.status === 'available') {
        watcher = watchPet(currentPhoto,p,'view',()=>Boolean(close));
      }
    } catch (e) {
      if (alive) body.replaceChildren(emptyState({title:'Анкета недоступна',text:e.message}));
    }
  }
  load();
  return ()=>{alive=false;watcher?.stop();close?.();};
}
