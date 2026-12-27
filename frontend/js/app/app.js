import { session, photoUrl } from './api.js';
import { h, icon,accountAvatar } from './ui.js';
import { WelcomePage } from './pages/welcome.js';
import { AuthPage } from './pages/auth.js';
import { PetPage } from './pages/pet.js';
import { FeedPage } from './pages/feed.js';
import { AddPetPage } from './pages/add.js';
import { ChatsPage } from './pages/chats.js';
import { ChatPage } from './pages/chat.js';
import { ProfilePage } from './pages/profile.js';
import { UserPage } from './pages/user.js';
import { AssistantPage } from './pages/assistant.js';
import { RequestsPage } from './pages/requests.js';
import { AnalyticsPage } from './pages/analytics.js';

// Маршруты: hash-роутер, без перезагрузок страницы.
const ROUTES = {
  welcome: { page: WelcomePage, public: true },
  auth: { page: AuthPage, public: true },
  feed: { page: FeedPage, tab: 'feed' },
  add: { page: AddPetPage, tab: 'add' },
  'edit-pet': { page: AddPetPage, tab:'profile' },
  user: {page:UserPage,tab:'profile'},
  chats: { page: ChatsPage, tab: 'chats' },
  chat: { page: ChatPage, tab: 'chats' },
  pet: { page: PetPage, tab: 'feed' },
  profile: { page: ProfilePage, tab: 'profile' },
  assistant: { page: AssistantPage, tab: 'assistant' },
  requests: { page: RequestsPage, tab: 'requests' },
  analytics: { page: AnalyticsPage, tab: 'analytics' },
};

const TABS = [
  { id: 'feed', label: 'Питомцы', icon: 'paw', href: '#/feed' },
  { id: 'assistant', label: 'AI-подбор', icon: 'sparkles', href: '#/assistant' },
  { id: 'add', label: 'Добавить', icon: 'plus', href: '#/add' },
  { id: 'chats', label: 'Чаты', icon: 'chat', href: '#/chats' },
  { id: 'requests', label: 'Заявки', icon: 'clipboard', href: '#/requests' },
  { id: 'analytics', label: 'Аналитика', icon: 'chart', href: '#/analytics' },
  { id: 'profile', label: 'Профиль', icon: 'user', href: '#/profile' },
];

const view = document.getElementById('view');
const tabs = document.getElementById('tabs');
let cleanup = null;

function go(hash) {
  if (location.hash === hash) render();
  else location.hash = hash;
}

function logout() {
  session.clear();
  go('#/welcome');
}

function drawTabs(active) {
  tabs.hidden = !active;
  if (!active) return;
  const role = session.user?.role;
  const visibleTabs = TABS.filter(t => !(t.id === 'analytics' && role !== 'shelter') && !(t.id === 'add' && role !== 'shelter'));
  const logo=h('a',{class:'nav-brand',href:'#/feed','aria-label':'PetMatch — каталог'},h('span',{class:'brand-mark'},icon('paw',25)),h('strong',null,'PetMatch'));
  const profile=h('a',{class:'nav-account',href:'#/profile'},accountAvatar(photoUrl(session.user?.avatar_url),session.user?.display_name,'nav-avatar'),h('div',null,h('strong',null,session.user?.display_name||'Аккаунт'),h('small',null,role==='shelter'?'Приют / владелец':'Будущий хозяин')));
  tabs.replaceChildren(logo,h('div',{class:'nav-links'},...visibleTabs.map((t) =>
    h('a', { href: t.href, class: 'tab' + (t.id === active ? ' on' : ''), 'aria-current': t.id === active ? 'page' : null },
      icon(t.icon, 20), h('span', null, t.label)))),profile);
}

function render() {
  if (typeof cleanup === 'function') cleanup();
  cleanup = null;

  const [name = '', ...params] = location.hash.replace(/^#\/?/, '').split('/');
  const authed = !!session.token;
  let route = ROUTES[name];

  // Гостя ведём на приветствие, а вошедшего — сразу в ленту.
  if (!route || (!route.public && !authed)) {
    return go(authed ? '#/feed' : '#/welcome');
  }
  if (route.public && authed) return go('#/feed');

  view.replaceChildren();
  view.scrollTop = 0;
  view.dataset.page = name;
  document.getElementById('app').classList.toggle('authenticated',!route.public);
  drawTabs(route.tab);
  cleanup = route.page(view, { params, go, logout });
}

window.addEventListener('hashchange', render);
window.addEventListener('pm:logout', () => go('#/welcome'));
window.addEventListener('pm:profile-updated',()=>drawTabs('profile'));
render();
