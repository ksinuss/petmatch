import { h, icon, toast, petPhoto, timeLabel, dayLabel, emptyState, profileLink } from '../ui.js';
import { api, session, photoUrl } from '../api.js';

export function ChatPage(container, { params, go }) {
  const matchId = parseInt(params[0], 10);
  const backRoute=params[1]==='requests'?'#/requests':'#/chats';
  const backLabel=params[1]==='requests'?'К заявкам':'К списку диалогов';
  const me = session.user?.id;
  let alive = true;
  let messages = [];
  let lastKey = '';

  const header = h('header', { class: 'chat-head' },
    h('button', { class: 'icon-btn', onclick: () => go(backRoute), 'aria-label': backLabel }, icon('back')),
    h('div', { class: 'chat-head-main' }, h('strong', null, 'Диалог')),
  );
  const log = h('div', { class: 'log', role: 'log', 'aria-live': 'polite' });
  const input = h('textarea', { rows: 1, maxLength: 1000, placeholder: 'Напишите сообщение…', 'aria-label': 'Сообщение' });
  const sendBtn = h('button', { class: 'send', type: 'submit', 'aria-label': 'Отправить' }, icon('send', 22));
  const composer = h('form', { class: 'composer', onsubmit: send }, input, sendBtn);

  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); composer.requestSubmit(); }
  });
  input.addEventListener('input', () => {
    input.style.height = 'auto';
    input.style.height = Math.min(input.scrollHeight, 120) + 'px';
  });

  container.append(h('section', { class: 'chat' }, header, log, composer));

  async function init() {
    try {
      const matches = await api.matches();
      const m = matches.find((x) => x.id === matchId);
      if (!m) throw Object.assign(new Error('Такого диалога нет или он вам недоступен.'), { status: 404 });
      if(!alive)return;
      header.replaceChildren(
        h('button', { class: 'icon-btn', onclick: () => go(backRoute), 'aria-label': backLabel }, icon('back')),
        h('div', { class: 'chat-head-main' },
          profileLink(m.partner.id,m.partner.display_name,photoUrl(m.partner.avatar_url),go,{size:'medium'}),
        ),
        h('div',{class:'chat-pet-link'},h('button',{class:'avatar-link',onclick:()=>go('#/pet/'+m.pet.id),'aria-label':'Открыть анкету '+m.pet.name},petPhoto(photoUrl(m.pet.photo),'avatar avatar-sm')),h('button',{class:'text-link',onclick:()=>go('#/pet/'+m.pet.id)},m.pet.name)),

      );
      await refresh(true);
      input.focus({ preventScroll: true });
    } catch (err) {
      composer.hidden = true;
      log.replaceChildren(emptyState({
        title: 'Диалог не открылся',
        text: err.message,
        actions: [h('button', { class: 'btn btn-primary', onclick: () => go(backRoute) }, backRoute==='#/requests'?'К заявкам':'К диалогам')],
      }));
    }
  }

  async function refresh(force = false) {
    try {
      messages = await api.messages(matchId);
    } catch (err) {
      if (force) throw err;
      if(alive && (err.status===404||err.status===403)){composer.hidden=true;log.replaceChildren(emptyState({title:'Чат больше недоступен',text:'Проверьте статус заявки.',actions:[h('button',{class:'btn btn-soft',onclick:()=>go('#/requests')},'К заявкам')]}));}
      return; // фоновое обновление: молча пробуем снова на следующем тике
    }
    if (alive) draw(force);
  }

  function draw(forceScroll) {
    const key = messages.map((m) => m.id).join(',');
    if (key === lastKey && !forceScroll) return;
    lastKey = key;

    const nearBottom = log.scrollHeight - log.scrollTop - log.clientHeight < 80;
    if (!messages.length) {
      log.replaceChildren(h('p', { class: 'log-hint' }, 'Вы совпали! Поздоровайтесь и расскажите, почему хотите подружиться.'));
      return;
    }
    const nodes = [];
    let day = '';
    for (const m of messages) {
      const d = dayLabel(m.created_at);
      if (d !== day) { day = d; nodes.push(h('div', { class: 'day' }, d)); }
      const mine = m.sender_id === me;
      nodes.push(h('div', { class: 'bubble ' + (mine ? 'mine' : 'theirs') },
        h('p', null, m.text),
        h('time', null, timeLabel(m.created_at)),
      ));
    }
    log.replaceChildren(...nodes);
    if (forceScroll || nearBottom) log.scrollTop = log.scrollHeight;
  }

  async function send(e) {
    e.preventDefault();
    const text = input.value.trim();
    if (!text || sendBtn.disabled) return;
    sendBtn.disabled = true;
    try {
      const msg = await api.send(matchId, text);
      input.value = '';
      input.style.height = 'auto';
      if (!messages.some((m) => m.id === msg.id)) messages.push(msg);
      lastKey = '';
      draw(true);
    } catch (err) {
      toast(err.message, 'error'); // текст остаётся в поле, можно отправить повторно
    } finally {
      sendBtn.disabled = false;
      input.focus();
    }
  }

  init();
  const timer = setInterval(() => refresh(false), 3000);
  return () => { alive = false; clearInterval(timer); };
}
