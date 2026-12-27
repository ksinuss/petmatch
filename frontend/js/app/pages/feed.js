import { h, icon, emptyState, toast } from '../ui.js';
import { api, session } from '../api.js';
import { petTile, showApplicationResult } from '../pet-details.js';
import { CATEGORIES } from '../categories.js';
import { filterSelect } from '../filter-select.js';
import { defaultFilters, activeCount } from '../catalog-filters.js';
import { watchPet, favoritesDialog, reasonOptions } from '../feed-actions.js';
import { recommendationInsight } from '../recommendation-ui.js';

const yesno = [['', 'Любое'], ['yes', 'Да'], ['no', 'Нет'], ['unknown', 'Неизвестно']];
const newSession = token => ({token, filters: defaultFilters(), expanded: false, inFlight: null});
// Keep the same filters and a pending choice while visiting a pet/user profile.
// A different login always gets its own state.
let saved = newSession(null);

export function FeedPage(container, {go}) {
  if (saved.token !== session.token) saved = newSession(session.token);
  const state = saved, filters = state.filters;
  filters.sort = 'recommended';
  let alive = true, loading = true, loadId = 0, writing = false, choiceSaved = false;
  let expanded = state.expanded, page, closeOverlay, watcher, typing, restoreId;

  const savedCount = h('span', {class:'favorites-count', hidden:true});
  const favorites = h('button', {class:'btn btn-outline favorites-trigger', type:'button', onclick:openFavorites},
    icon('bookmark', 18), 'Избранное', savedCount);
  const feedback = h('section', {class:'feed-feedback', 'aria-label':'Последний пропуск', hidden:true});
  const errorBox = h('div', {'aria-live':'assertive'});
  const deck = h('div', {class: 'catalog-grid single-catalog feed-deck', 'aria-label': 'Анкета питомца', 'aria-busy': 'true'});
  const notice = h('section', {class: 'feed-personal-note', 'aria-label': 'Как подобраны анкеты'});
  const status = h('span', {class: 'recommendation-status', 'aria-live': 'polite'});
  const count = h('span', {class: 'catalog-count', 'aria-live': 'polite'}, 'Загрузка…');
  const active = h('span', {class: 'filter-counter'}, '');
  const controls = {};
  const closeFilters = () => Object.values(controls).forEach(control => control.close());
  const onOutside = event => {
    for (const control of Object.values(controls)) if (!control.root.contains(event.target)) control.close();
  };
  document.addEventListener?.('pointerdown', onOutside);
  document.addEventListener?.('focusin', onOutside);
  globalThis.window?.addEventListener('resize', closeFilters);

  function select(key, label, options, callback) {
    const control = filterSelect({key, label, options, value: filters[key], onOpen: closeFilters, onChange: value => {
      if (writing) { control.setValue(filters[key]); return; }
      filters[key] = value;
      callback?.();
      load();
    }});
    controls[key] = control;
    return control.root;
  }
  function refreshFacets({breeds, cities} = {}) {
    breeds ||= [];
    cities ||= [];
    const values = (items, selected, empty) => [['', empty], ...[...new Set([...items, ...(selected ? [selected] : [])])].map(value => [value, value])];
    // Keep an active filter when its last card has just been evaluated.
    controls.breed.setOptions(values(breeds, filters.breed, 'Любая порода'), filters.breed);
    controls.city.setOptions(values(cities, filters.city, 'Все города'), filters.city);
  }
  function categoryChanged() {
    filters.breed = '';
    controls.breed.setValue('');
    // Changing category should keep the selected city.
    controls.breed.setOptions([['', 'Любая порода']], '');
  }
  const mainFilters = h('div', {class: 'feed-main-filters'},
    select('type', 'Категория', [['', 'Все категории'], ...CATEGORIES.map(c => [c.id, c.plural])], categoryChanged),
    select('city', 'Город', [['', 'Все города']]),
    select('age', 'Возраст', [['', 'Любой возраст'], ['baby', 'До 6 месяцев'], ['young', '6–11 месяцев'], ['adult', '1–3 года'], ['mature', '4–7 лет'], ['senior', 'От 8 лет'], ['unknown', 'Не указан']]));
  const search = h('input', {class: 'catalog-search', type: 'search', name: 'query', maxLength:200, value: filters.query, placeholder: 'Кличка, порода, вид или город', 'aria-label': 'Поиск питомца', oninput: event => {
    if (writing) { search.value = filters.query; return; }
    filters.query = event.target.value;
    load(180);
  }});
  const more = h('div', {class: 'catalog-more-filters', hidden: !expanded},
    h('div', {class: 'catalog-search-row'}, icon('search', 18), search),
    h('div', {class: 'catalog-filter-grid'},
      select('breed', 'Порода / разновидность', [['', 'Любая порода']]),
      select('sex', 'Пол', [['', 'Любой пол'], ['male', 'Мальчик / самец'], ['female', 'Девочка / самка'], ['unknown', 'Неизвестно']]),
      select('size', 'Размер', [['', 'Любой'], ['small', 'Небольшой'], ['medium', 'Средний'], ['large', 'Крупный'], ['unknown', 'Не указан']]),
      select('activity', 'Активность', [['', 'Любая'], ['low', 'Спокойный'], ['medium', 'Умеренный'], ['high', 'Активный'], ['unknown', 'Не указана']]),
      select('mode', 'Режим заявки', [['', 'Любой'], ['open', 'Чат сразу'], ['strict', 'С подтверждением']]),
      select('vaccinated', 'Прививки', yesno), select('sterilized', 'Стерилизация', yesno),
      select('children', 'Ладит с детьми', yesno), select('cats', 'Ладит с кошками', yesno), select('dogs', 'Ладит с собаками', yesno)));
  const detailsBtn = h('button', {class: 'btn btn-soft btn-sm', type: 'button', 'aria-expanded': String(expanded), onclick: () => {
    closeFilters();
    expanded = !expanded;
    state.expanded = expanded;
    more.hidden = !expanded;
    detailsBtn.textContent = expanded ? 'Скрыть дополнительные' : 'Ещё фильтры';
    detailsBtn.setAttribute('aria-expanded', String(expanded));
  }}, expanded ? 'Скрыть дополнительные' : 'Ещё фильтры');
  const reset = h('button', {class: 'text-link', type: 'button', onclick: resetFilters}, 'Сбросить');
  const refresh = h('button', {class: 'text-link', type: 'button', onclick: () => load()}, icon('refresh', 16), 'Обновить');

  const filterToggle = h('button', {class:'mobile-filters', type:'button', 'aria-expanded':'false', onclick:()=>{
    state.mobileOpen = !state.mobileOpen;
    closeFilters();
    filterToggle.setAttribute('aria-expanded', String(state.mobileOpen));
    filterPanel.classList.toggle('show-filters',state.mobileOpen);
  }}, icon('filters',17),'Фильтры',icon('chevronDown',15));
  filterToggle.setAttribute('aria-expanded',String(Boolean(state.mobileOpen)));
  const filterPanel = h('section', {class:'surface catalog-filter-panel feed-filter-panel'+(state.mobileOpen?' show-filters':''), 'aria-label':'Фильтры питомцев'},
    h('div', {class:'catalog-filter-heading'}, h('h2',null,'Фильтры'), filterToggle, active,
      h('div', {class:'feed-filter-actions'}, reset,detailsBtn)),
    mainFilters,more);

  container.append(
    h('header', {class: 'topbar feed-topbar'}, h('h1', {class: 'topbar-title'}, 'Лента питомцев'),
      h('div',{class:'feed-toolbar'}, favorites, h('button', {class: 'btn btn-soft', onclick: () => go('#/assistant')}, icon('sparkles', 18), 'AI-подбор'))),
    h('section', {class: 'page catalog-page swipe-feed-page'},
      notice,
      filterPanel,
      h('div', {class: 'results-line feed-results'}, count, h('div', {class: 'result-actions'}, status, refresh)),
      deck, errorBox, feedback));

  function resetFilters() {
    if (writing) return;
    Object.assign(filters, defaultFilters());
    search.value = '';
    for (const [key, control] of Object.entries(controls)) control.setValue(filters[key]);
    load();
  }

  function drawNotice(summary) {
    const ready = summary?.profile_signals > 0;
    const text = ready ? 'Учитываем ваш профиль и реакции.' : 'Учитываем ваши лайки и пропуски.';
    notice.replaceChildren(
      h('span', {class:'feed-personal-mark'}, icon('sparkles',18)),
      h('div', {class:'feed-personal-copy'}, h('p', null, text)),
      h('button', {class:'text-link recommendation-profile', type:'button', onclick:()=>go('#/profile')},
        ready ? 'Мои предпочтения' : 'Заполнить профиль'));
  }
  function resume() {
    closeOverlay = null;
    if (alive) watcher?.check();
  }
  function application(pet, result) {
    closeOverlay = showApplicationResult(pet, result, go, resume);
  }
  function setCount(n) {
    savedCount.hidden = !n;
    savedCount.textContent = String(n || 0);
  }
  function openFavorites() {
    if (writing || closeOverlay) return;
    closeFilters();
    closeOverlay = favoritesDialog({
      go, onClose:resume,
      onChanged:n=>{setCount(n); load();},
      onApplication:(pet,result)=>{application(pet,result); load();}
    });
    watcher?.check();
  }
  function updateControls() {
    const n = activeCount(filters);
    active.textContent = n ? 'Выбрано: ' + n : '';
    reset.disabled = !n || writing;
    refresh.disabled = loading || writing;
    favorites.disabled = search.disabled = writing;
    for (const control of Object.values(controls)) control.button.disabled = writing;
    feedback.inert = writing;
    deck.setAttribute('aria-busy', String(loading || writing));
  }
  function showLoading() {
    count.textContent = choiceSaved ? 'Выбор сохранён' : 'Загружаем анкеты…';
    status.textContent = '';
    deck.replaceChildren(h('div', {class:'feed-loading', role:'status'},
      h('div', {class:'feed-loading-photo'}),
      h('div', {class:'feed-loading-copy'}, h('span', {class:'feed-loading-line'}), h('span', {class:'feed-loading-line short'}),
        h('p', {class:'muted'}, choiceSaved ? 'Учитываем ваш выбор…' : 'Ищем подходящую анкету…'))));
  }
  // Filter/search changes supersede earlier responses. Never interpolate a
  // second pet from a stale local copy, even while the ranking is refreshed.
  function load(delay = 0) {
    if (!alive || writing) return;
    const id = ++loadId;
    clearTimeout(typing);
    watcher?.stop();
    watcher = null;
    page = null;
    loading = true;
    feedback.hidden = true;
    errorBox.replaceChildren();
    updateControls();
    showLoading();
    if (delay) typing = setTimeout(()=>readPage(id), delay);
    else readPage(id);
  }
  async function readPage(id) {
    try {
      // A choice submitted before a route change must finish before this
      // account reads the next ranking. Do not re-submit the choice.
      if (state.inFlight) await state.inFlight.catch(()=>{});
      if (!alive || id !== loadId) return;
      const data = await api.recommendations({...filters}, restoreId);
      if (!alive || id !== loadId) return;
      page = data;
      if (restoreId && restoreId !== page.items[0]?.id) toast('Пропуск отменён. Проверьте выбранные фильтры.');
      restoreId = null;
      choiceSaved = false;
      refreshFacets(page.facets);
      drawNotice(page.summary);
      setCount(page.favorites_count ?? page.summary?.favorites);
      draw();
    } catch (error) {
      if (!alive || id !== loadId) return;
      count.textContent = choiceSaved ? 'Выбор сохранён' : 'Лента недоступна';
      const text = (choiceSaved ? 'Выбор сохранён. Не удалось подобрать следующую анкету. ' : '') + error.message;
      deck.replaceChildren(emptyState({title:'Не удалось загрузить ленту', text,
        actions:[h('button', {class:'btn btn-primary', type:'button', onclick:()=>load()}, 'Повторить')]}));
    } finally {
      if (alive && id === loadId) {
        loading = false;
        updateControls();
      }
    }
  }
  function drawFeedback(last) {
    feedback.hidden = !last;
    feedback.replaceChildren();
    if (!last) return;
    const currentReason = reasonOptions.find(([code])=>code === last.reason)?.[1];
    const options = h('div',{class:'feed-reasons', hidden:true},
      ...reasonOptions.map(([code,label])=>h('button',{class:'skip-reason', type:'button',
        'aria-pressed':String(code===last.reason), dataset:{reason:code},
        onclick:()=>submit('reason',last,code)},label)));
    const toggle = h('button',{class:'text-link feed-reason-btn', type:'button', 'aria-expanded':'false', onclick:()=>{
      options.hidden = !options.hidden;
      toggle.setAttribute('aria-expanded',String(!options.hidden));
    }}, currentReason ? 'Причина · ' + currentReason : 'Указать причину', icon('chevronDown',15));
    feedback.append(
      h('div',{class:'feedback-row'},
        h('span',{class:'last-skip'},'Пропущено · ',h('strong',null,last.name)),
        h('div',{class:'feedback-actions'}, toggle,
          h('button',{class:'text-link undo-skip',type:'button',onclick:()=>submit('undo',last)},icon('undo',16),'Отменить пропуск'))),
      options);
  }
  function draw() {
    const pet = page.items[0];
    drawFeedback(page.last_skip);
    count.textContent = 'Осталось по фильтрам: ' + page.total;
    if (!pet) {
      const filtered = activeCount(filters) > 0;
      deck.replaceChildren(emptyState({title:'Питомцы не найдены',
        text: filtered ? 'Проверьте фильтры и ограничение вида питомца в профиле.' : 'Подходящие анкеты пока закончились. Проверьте предпочтения или обновите ленту позже.',
        actions:[
          h('button',{class:'btn btn-primary', type:'button', onclick:filtered ? resetFilters : ()=>load()}, filtered ? 'Сбросить фильтры' : 'Обновить ленту'),
          h('button',{class:'btn btn-outline', type:'button', onclick:()=>go('#/profile')},'Изменить профиль')].filter(Boolean)}));
      return;
    }
    const card = petTile(pet, {go, insight:recommendationInsight(pet.recommendation), skipLabel:'Не подходит',
      bookmark:h('button',{class:'icon-btn save-pet', type:'button', title:'Сохранить без заявки', 'aria-label':'В избранное',
        onclick:()=>submit('save',pet)},icon('bookmark',19)),
      action:h('button',{class:'btn btn-primary like-btn', type:'button', onclick:()=>submit('like',pet)},icon('heartFill',18),'Хочу познакомиться'),
      skip:()=>submit('skip',pet)});
    card.setAttribute('data-pet-id',String(pet.id));
    deck.replaceChildren(card);
    watcher = watchPet(card,pet,'impression',()=>Boolean(closeOverlay));
  }
  async function submit(action, pet, reason) {
    if (!alive || writing || loading || state.inFlight || !page || closeOverlay) return;
    const feedbackAction = action === 'reason' || action === 'undo';
    // Ignore detached controls and fast double-clicks, including across reloads.
    if (pet !== (feedbackAction ? page.last_skip : page.items[0])) return;
    writing = true;
    updateControls();
    errorBox.replaceChildren();
    status.textContent = 'Сохраняем ваш выбор…';
    const buttons = ['.like-btn','.skip-btn','.save-pet'].map(name=>deck.querySelector(name)).filter(Boolean);
    for (const button of buttons) button.disabled = true;
    if (!feedbackAction) watcher?.record();
    const flight = Promise.resolve().then(()=>{
      if (feedbackAction) return api.feedEvent(action,pet.id,reason);
      if (action === 'save') return api.savePet(pet.id);
      return api.swipe(pet.id,action === 'like');
    });
    state.inFlight = flight;
    let reload = false;
    try {
      const result = await flight;
      if (!alive) return;
      choiceSaved = reload = true;
      if (action === 'undo') restoreId = pet.id;
      if (action === 'like') application(pet,result);
      if (action === 'save') toast('Сохранено в избранном без заявки','success');
      if (action === 'reason') toast('Учтём причину пропуска','success');
    } catch (error) {
      if (!alive) return;
      if (error.status === 404 || error.status === 409) {
        reload = true;
        toast(error.message,'error');
      } else {
        errorBox.replaceChildren(h('p',{class:'feed-action-error',role:'alert'},'Не удалось сохранить выбор. ' + error.message));
      }
    } finally {
      if (state.inFlight === flight) state.inFlight = null;
      if (alive) {
        writing = false;
        status.textContent = '';
        for (const button of buttons) button.disabled = false;
        if (reload) load();
        else updateControls();
      }
    }
  }
  drawNotice();
  load();
  return () => {
    alive = false;
    ++loadId;
    clearTimeout(typing);
    watcher?.stop();
    closeFilters();
    document.removeEventListener?.('pointerdown', onOutside);
    document.removeEventListener?.('focusin', onOutside);
    globalThis.window?.removeEventListener('resize', closeFilters);
    closeOverlay?.();
  };
}
