import { h, petPhoto, emptyState, icon, timeLabel, profileLink } from '../ui.js';
import { api, session, photoUrl } from '../api.js';

export function ChatsPage(container, { go }) {
  const list = h('div', { class: 'chat-list' });
  container.append(
    h('header', { class: 'topbar' }, h('h1', { class: 'topbar-title' }, 'Сообщения')),
    h('section', { class: 'page page-flush' }, list),
  );

  let alive = true;
  let first = true;
  let previous = null;

  async function load() {
    try {
      const matches = await api.matches();
      const key=JSON.stringify(matches);
      if (alive && previous!==key) { previous=key; draw(matches); }
    } catch (err) {
      if (alive && first) {
        list.replaceChildren(emptyState({
          title: 'Сообщения не загрузились',
          text: err.message,
          actions: [h('button', { class: 'btn btn-primary', onclick: load }, icon('refresh', 18), 'Повторить')],
        }));
      }
    }
    first = false;
  }

  function draw(matches) {
    if (!matches.length) {
      list.replaceChildren(emptyState({
        title: 'Пока нет диалогов',
        text: 'Диалог появляется, когда питомец вам понравился. Загляните в ленту и поставьте лайк.',
        actions: [h('button', { class: 'btn btn-primary', onclick: () => go('#/feed') }, 'Открыть ленту')],
      }));
      return;
    }
    const me = session.user?.id;
    list.replaceChildren(...matches.map((m) => {
      const last = m.last_message;
      const preview = last ? (last.sender_id === me ? 'Вы: ' : '') + last.text : 'Напишите первым';
      return h('article', { class: 'chat-item' },
        h('button',{class:'avatar-link',onclick:()=>go('#/pet/'+m.pet.id),'aria-label':'Открыть анкету '+m.pet.name},petPhoto(photoUrl(m.pet.photo),'avatar')),
        h('div', { class: 'chat-item-main' },
          h('div', { class: 'chat-item-top' },
            profileLink(m.partner.id,m.partner.display_name,photoUrl(m.partner.avatar_url),go),
            last && h('time', null, timeLabel(last.created_at)),
          ),
          h('button', { class: 'text-link chat-item-pet',onclick:()=>go('#/pet/'+m.pet.id) }, m.pet.name),
          h('button',{class:'chat-preview',onclick:()=>go('#/chat/'+m.id)},preview),
        ),
        h('button',{class:'btn btn-soft chat-open',onclick:()=>go('#/chat/'+m.id)},icon('chat',16),'Открыть чат')
      );
    }));
  }

  load();
  const timer = setInterval(load, 5000);
  return () => { alive = false; clearInterval(timer); };
}
