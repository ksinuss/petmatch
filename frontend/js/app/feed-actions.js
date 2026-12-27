import {h, icon, petPhoto, emptyState, profileLink} from './ui.js';
import {api, photoUrl, session} from './api.js';
import {petMeta} from './pet-details.js';

// A response, a filter being typed, a background tab or a card behind a modal
// must not count as a real impression. Unmounting cancels pending observers.
export function watchPet(node, pet, kind, isCovered = () => false) {
  const account = session.token;
  let timer, observer, done = false, inViewport = false, pending;
  function stop() {
    clearTimeout(timer);
    observer?.disconnect();
    document.removeEventListener?.('visibilitychange', check);
  }
  function record() {
    if (done || document.hidden || !node.isConnected || isCovered() || session.token !== account) return pending;
    done = true;
    stop();
    pending = api.feedEvent(kind, pet.id).catch(() => {});
    return pending;
  }
  function check() {
    clearTimeout(timer);
    if (!done && !document.hidden && !isCovered() && inViewport) timer = setTimeout(record, 380);
  }
  if (typeof IntersectionObserver !== 'undefined') {
    observer = new IntersectionObserver(([entry]) => {
      inViewport = entry.isIntersecting && entry.intersectionRatio >= 0.22;
      check();
    }, {threshold: [0, 0.22]});
    observer.observe(node);
    document.addEventListener('visibilitychange', check);
  }
  return {record, check, stop() { done = true; stop(); }};
}

export const reasonOptions = [
  ['distance','Далеко'], ['age','Возраст'], ['breed','Порода'], ['activity','Активность'],
  ['size','Размер'], ['type','Вид питомца'], ['care','Особенности ухода'], ['other','Другое']
];

// Favorites are private to the signed-in user and do not send applications.
export function favoritesDialog({go, onClose, onChanged, onApplication}) {
  const list = h('div', {class:'favorite-list'}, h('p', {class:'muted'}, 'Загружаем избранное…'));
  const error = h('p', {class:'form-error', role:'alert'});
  const closeButton = h('button', {class:'icon-btn', type:'button', 'aria-label':'Закрыть избранное', onclick:close}, icon('x',18));
  const dialog = h('dialog', {class:'favorites-dialog', 'aria-label':'Избранное',
    oncancel:e=>{e.preventDefault();close();}, onclick:e=>{if(e.target===dialog)close();}},
    h('section', {class:'favorites-inner'},
      h('header', {class:'favorites-head'}, h('div', null, h('h2', null, 'Избранное'),
        h('p', {class:'muted'}, 'Владелец получит заявку, когда вы решите познакомиться.')), closeButton),
      error, list));
  let active = true, busy = false, items = [];
  function close(force = false) {
    if (!active || (busy && force !== true)) return;
    active = false;
    dialog.close?.();
    dialog.remove();
    onClose?.();
  }
  function visit(hash) {
    if (busy) return;
    close();
    go(hash);
  }
  async function change(pet, apply) {
    if (busy || !active) return;
    busy = true;
    error.textContent = '';
    closeButton.disabled = true;
    list.inert = true;
    list.setAttribute('aria-busy','true');
    try {
      const result = await (apply ? api.createAdoptionRequest(pet.id) : api.removeSavedPet(pet.id));
      if (!active) return;
      if (apply) {
        close(true);
        onApplication(pet, result);
      } else {
        items = items.filter(item => item.id !== pet.id);
        draw();
        onChanged(items.length);
      }
    } catch (e) {
      if (active) error.textContent = e.message;
    } finally {
      busy = false;
      closeButton.disabled = false;
      list.inert = false;
      list.setAttribute('aria-busy','false');
    }
  }
  function row(pet) {
    const open = () => visit('#/pet/' + pet.id);
    const apply = pet.request_status
      ? h('button',{class:'btn btn-soft btn-sm',onclick:()=>visit('#/requests')}, 'К заявкам')
      : pet.status !== 'available'
        ? h('span',{class:'chip-light'}, 'Уже нашёл дом')
        : h('button',{class:'btn btn-primary btn-sm favorite-apply',onclick:()=>change(pet,true)}, 'Хочу познакомиться');
    return h('article', {class:'favorite-row'},
      h('button', {class:'favorite-thumb', onclick:open, 'aria-label':'Открыть анкету '+pet.name}, petPhoto(photoUrl(pet.photos?.[0]))),
      h('div', {class:'favorite-copy'}, h('button', {class:'text-link pet-name', onclick:open}, pet.name),
        h('p', {class:'muted'}, petMeta(pet)),
        profileLink(pet.owner_id,pet.owner_name,photoUrl(pet.owner_avatar),visit,{showAvatar:false})),
      h('div', {class:'favorite-actions'}, apply,
        h('button',{class:'text-link favorite-remove', onclick:()=>change(pet,false)}, 'Убрать из избранного')));
  }
  function draw() {
    list.replaceChildren(...(items.length ? items.map(row) : [
      emptyState({title:'Здесь пока пусто', text:'Нажмите на закладку в анкете, чтобы вернуться к питомцу позже.',
        actions:[h('button',{class:'btn btn-soft',onclick:close}, 'Вернуться в ленту')]})]));
  }
  async function load() {
    try {
      const data = await api.favorites();
      if (!active) return;
      if (!Array.isArray(data)) throw new Error('Не удалось получить список');
      items = data;
      draw();
    } catch (e) {
      if (active) list.replaceChildren(emptyState({title:'Избранное недоступно', text:e.message,
        actions:[h('button',{class:'btn btn-primary',onclick:load}, 'Повторить')]}));
    }
  }
  document.getElementById('app').append(dialog);
  dialog.showModal();
  load();
  return () => close(true);
}
