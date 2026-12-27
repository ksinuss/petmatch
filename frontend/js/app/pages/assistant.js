import {h, icon, toast} from '../ui.js';
import {api} from '../api.js';
import {showApplicationResult} from '../pet-details.js';
import {agentReply, startPanel} from '../agent-cards.js';
import {conversationForAccount, petsOf} from '../agent-session.js';

const priorities = ['scope','type','city','breed','sex','age','size','activity','children','dogs','cats'];
const keyOrder = key => priorities.includes(key) ? priorities.indexOf(key) : priorities.length;
const clearPrefix = 'Убрать условие: ';
const pendingLabel = {load:'Открываю переписку…',ask:'Проверяю условия и ищу ответ…',reset:'Начинаю новый диалог…'};

function userText(text, previous) {
  if (!text.startsWith(clearPrefix)) return text;
  const label = previous?.constraints?.[text.slice(clearPrefix.length)];
  return label ? 'Убрать условие «'+label+'»' : 'Убрать условие поиска';
}

export function AssistantPage(container,{go}) {
  const state = conversationForAccount();
  let alive = true, close;
  const active = ()=>alive && state.current;
  const transcript = h('div',{class:'ai-chat-feed',tabIndex:0,'aria-label':'Сообщения'});
  const notice = h('div',{class:'ai-status',role:'status'});
  const filters = h('div',{class:'ai-conditions'});
  const suggestions = h('div',{class:'ai-suggestions'});
  const box = h('textarea',{
    class:'ai-chat-input',rows:1,maxLength:1200,'aria-label':'Ваше сообщение',required:true,
    oninput:()=>{state.draft=box.value; resize();},
    onkeydown:e=>{
      if (e.key==='Enter' && !e.shiftKey && !e.isComposing && !state.busy) {
        e.preventDefault();
        form.requestSubmit();
      }
    }
  });
  const send = h('button',{class:'btn btn-primary ai-send',type:'submit','aria-label':'Отправить'},
    h('span',null,'Отправить'),icon('send',18));
  const form = h('form',{class:'ai-chat-form',onsubmit:e=>{
    e.preventDefault();
    if (state.writing || !active() || state.busy) return;
    if (!box.value.trim()) { box.focus(); return; }
    state.ask(box.value);
  }},box,send);
  const reset = h('button',{class:'btn btn-outline',type:'button',onclick:()=>askReset()},icon('plus',17),'Новый диалог');
  const controls = {go,state,onAsk:quick,onApply:askApplication,onSave:save};
  const intro = h('header',{class:'topbar ai-topbar'},
    h('h1',{class:'topbar-title'},'AI-подбор'),reset);
  const privacy = h('details',{class:'ai-privacy'},
    h('summary',null,icon('info',14),'Как используются данные'),
    h('p',null,'В аккаунте хранятся 12 последних вопросов и ответов. «Новый диалог» очистит переписку. Для подбора по профилю сервер сам проверяет ваши условия.'),
    h('p',null,'Если включён OpenRouter, ему могут передаваться текст сообщений и результаты инструментов. Не отправляйте контакты, пароли и личные заметки. В общих демоаккаунтах другие посетители видят диалог.'));
  container.append(intro,h('section',{class:'page ai-page'},
    h('section',{class:'ai-chat-panel'},filters,transcript,notice,
      h('div',{class:'ai-composer'},suggestions,form,
        h('div',{class:'ai-disclaimer'},h('span',null,'Не указывайте личные данные в чате.'),privacy)))));

  function resize() {
    box.style.height = 'auto';
    box.style.height = Math.min(115,Math.max(42,box.scrollHeight))+'px';
  }
  function draft(text) {
    if (!active() || state.busy || state.writing) return;
    box.value = state.draft = text;
    resize();
    box.focus();
  }
  function quick(text) {
    if (!active() || state.busy || state.writing) return;
    privacy.open = false;
    state.ask(text,true);
  }

  function drawFilters(last) {
    const chips = Object.entries(last?.constraints||{}).filter(([,label])=>!!label)
      .sort(([a],[b])=>keyOrder(a)-keyOrder(b));
    filters.hidden = chips.length===0;
    filters.replaceChildren(
      h('strong',null,icon('filters',16),'Ваши условия'),
      h('div',{class:'ai-chip-list'},...chips.map(([key,label])=>
        h('button',{class:'ai-condition',type:'button',title:'Убрать условие «'+label+'»',
          disabled:!!state.busy || state.needsSync,'aria-label':'Убрать условие «'+label+'»',
          onclick:()=>quick(clearPrefix+key)},label,icon('x',13)))));
  }

  function drawSuggestions(last) {
    const options = new Set(Array.isArray(last?.suggestions) ? last.suggestions.filter(Boolean) : []);
    if (last && !options.size && petsOf(last).length) {
      options.add('Покажи ещё');
      if (petsOf(last).length>1) options.add('Сравни первых двух');
    }
    suggestions.hidden = state.needsSync || !!state.busy || options.size===0;
    const ordered = [...options];
    if (last?.question_gain > 0) {
      // Put the direct answers first, especially when only a few fit on mobile.
      const followup = text=>['Покажи ещё','Сравни первых двух'].includes(text);
      ordered.sort((a,b)=>Number(followup(a))-Number(followup(b)));
    }
    suggestions.scrollLeft = suggestions.scrollTop = 0;
    suggestions.replaceChildren(...ordered.map(text=>
      h('button',{class:'ai-suggestion',type:'button',onclick:()=>quick(text)},userText(text,last))));
  }

  function drawMessages(reason) {
    const oldTop = transcript.scrollTop || 0;
    const oldHeight = transcript.scrollHeight;
    const start = Math.max(0,state.turns.length-state.show);
    transcript.replaceChildren();
    if (!state.turns.length && !state.pending && !state.busy && !state.needsSync) {
      transcript.append(startPanel(draft));
    }
    if (start>0) transcript.append(h('button',{class:'text-link ai-show-older',type:'button',onclick:()=>{
      state.show+=5;
      drawMessages('older');
    }},'Предыдущие сообщения'));
    let anchor;
    const user = (text,last)=>h('p',{class:'ai-message from-user'},userText(text,last));
    state.turns.slice(start).forEach(({text,result},i)=>{
      const latest = start+i===state.turns.length-1;
      anchor = user(text,state.turns[start+i-1]?.result);
      transcript.append(anchor,agentReply(result,controls,latest));
    });
    if (state.pending) transcript.append(user(state.pending,state.latest));
    if (reason==='older') transcript.scrollTop = oldTop+transcript.scrollHeight-oldHeight;
    else if (reason==='edit') transcript.scrollTop = oldTop;
    else if (reason==='load' && state.scroll!==null) transcript.scrollTop = state.scroll;
    else if (state.pending) transcript.scrollTop = transcript.scrollHeight;
    // Start at the new answer, not the bottom of a long grid of results.
    else if (anchor) transcript.scrollTop = Math.max(0,anchor.offsetTop-15);
    else transcript.scrollTop = 0;
  }

  function updateControls() {
    const disabled = !!state.busy || state.needsSync || state.writing;
    send.disabled = box.disabled = reset.disabled = disabled;
    transcript.inert = !!state.busy || state.writing || state.needsSync;
    filters.inert = suggestions.inert = disabled;
    reset.hidden = !state.turns.length && !state.pending;
    const compact = globalThis.matchMedia?.('(max-width: 600px)').matches;
    if (state.turns.length) box.placeholder = compact ? 'Уточните пожелания' : 'Уточните пожелания или спросите о питомце';
    else box.placeholder = compact ? 'Напишите сообщение' : 'Например, ищу спокойную кошку в Москве';
  }

  function draw(reason) {
    if (!active()) return;
    notice.replaceChildren();
    notice.hidden = !state.busy && !state.error;
    if (state.busy) notice.append(h('div',{class:'ai-typing'},
      h('span'),h('span'),h('span'),pendingLabel[state.busy]));
    else if (state.error) notice.append(h('div',{class:'ai-error'},state.error,
      state.needsSync && h('button',{class:'text-link',type:'button',onclick:()=>state.load()},'Обновить диалог')));
    updateControls();
    drawFilters(state.latest);
    drawSuggestions(state.latest);
    if (box.value !== state.draft) box.value = state.draft;
    resize();
    if (reason!=='start' || !state.turns.length) drawMessages(reason);
    if (reason==='answer' && !state.needsSync && globalThis.matchMedia?.('(pointer:fine)').matches)
      box.focus({preventScroll:true});
  }

  function confirm(title,description,label,act) {
    if (state.busy || state.writing || !active()) return;
    close?.();
    const modal = h('dialog',{class:'ai-confirm','aria-label':title,oncancel:e=>{e.preventDefault();dismiss();}},
      h('h2',null,title),h('p',null,description),
      h('div',null,h('button',{class:'btn btn-soft',type:'button',onclick:()=>dismiss()},'Отмена'),
        h('button',{class:'btn btn-primary',type:'button',onclick:()=>{dismiss();act();}},label)));
    function dismiss() {
      modal.close?.();
      modal.remove();
      close = null;
    }
    close = dismiss;
    container.append(modal);
    modal.showModal?.();
  }
  function askReset() {
    confirm('Начать новый диалог?','История переписки и условия поиска будут удалены. Профиль, избранное и заявки сохранятся.',
      'Начать заново',()=>state.reset());
  }
  function askApplication(pet,prepared) {
    if (prepared) { apply(pet); return; }
    confirm('Отправить заявку на знакомство?',
      [pet.name,pet.owner_name].filter(Boolean).join(' · ')+'. '+
        (pet.adoption_mode==='strict'?'Чат станет доступен после подтверждения владельцем.':'После отправки вы сможете написать владельцу в чат.'),
      'Подтвердить заявку',()=>apply(pet));
  }
  async function apply(pet) {
    if (state.writing || !active() || state.busy || state.applied.has(pet.id)) return;
    state.writing = true;
    updateControls();
    try {
      const result = await api.createAdoptionRequest(pet.id,'Заявка через PetMatch AI');
      state.applied.add(pet.id);
      if (active()) {
        draw('edit');
        close = showApplicationResult(pet,result,go);
      }
    } catch (e) {
      if (active()) toast(e.message,'error');
    } finally {
      state.writing = false;
      if (active()) updateControls();
      else if (state.notify && state.current) state.load();
    }
  }
  async function save(pet) {
    if (state.writing || !active() || state.busy) return;
    state.writing = true;
    updateControls();
    const remove = state.saved.has(pet.id);
    try {
      if (remove) await api.removeSavedPet(pet.id);
      else await api.savePet(pet.id);
      if (remove) state.saved.delete(pet.id);
      else state.saved.add(pet.id);
      if (active()) {
        draw('edit');
        toast(remove?'Убрано из избранного':'Сохранено в избранном без заявки','success');
      }
    } catch (e) {
      if (active()) toast(e.message,'error');
    } finally {
      state.writing = false;
      if (active()) updateControls();
      else if (state.notify && state.current) state.load();
    }
  }

  // A sign-in change in another tab must not leave the previous account's
  // transcript onscreen. Reload so the in-memory session is replaced too.
  function accountChanged(event) {
    if (event.key === null || (event.key === 'petmatch.session' && (!event.newValue || !state.current)))
      globalThis.location.reload();
  }
  globalThis.addEventListener?.('storage',accountChanged);
  state.notify = draw;
  if (state.busy || state.writing) draw('ask');
  else state.load();
  return ()=>{
    globalThis.removeEventListener?.('storage',accountChanged);
    state.scroll = transcript.scrollTop || 0;
    alive = false;
    if (state.notify===draw) state.notify=null;
    close?.();
  };
}
