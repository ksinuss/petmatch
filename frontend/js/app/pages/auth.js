import { h, icon } from '../ui.js';
import { api, session } from '../api.js';

const DEMO = [
  { label: 'Войти как пользователь', role: 'user' },
  { label: 'Войти как приют', role: 'shelter' },
];


export function AuthPage(container, { params, go }) {
  let mode = params[0] === 'login' ? 'login' : 'register';
  let role = mode === 'register' && params[1] === 'shelter' ? 'shelter' : 'user';
  const root = h('section', { class: 'auth' });
  container.append(root);

  // Быстрый вход показываем только если сервер запущен с демо-данными.
  let demo = false, demoBlock, owners = [];
  function ownerSelector() {
    if (owners.length < 2) return null;
    const select = h('select', {name:'demo_owner', 'aria-label':'Другой владелец'},
      ...owners.slice(1).map((name, i) => h('option', {value:String(i+1)}, name)));
    return h('details', {class:'demo-owners'}, h('summary', null, 'Другие владельцы'),
      h('div', {class:'demo-account-row'},
        h('label', {class:'field'}, select),
        h('button', {class:'btn btn-soft', type:'button', onclick:()=>demoLogin('shelter', Number(select.value))}, 'Войти в аккаунт')));
  }
  const healthNotice = h('div', {class:'auth-health', role:'status'});
  async function checkServer() {
    healthNotice.hidden = true;
    try {
      const hl = await api.health();
      demo = !!hl?.demo;
      owners = demo && Array.isArray(hl.demo_owners) ? hl.demo_owners : [];
      if (demoBlock) {
        demoBlock.hidden = !demo;
        const selector = ownerSelector();
        if (selector) demoBlock.append(selector);
      }
    } catch {
      healthNotice.replaceChildren(
        h('span', null, 'Сервер пока недоступен. Проверьте подключение и повторите попытку.'),
        h('button', {class:'btn btn-soft',type:'button',onclick:checkServer}, 'Проверить связь')
      );
      healthNotice.hidden = false;
    }
  }

  async function submit(form, btn, errorBox) {
    const f = new FormData(form);
    const email = String(f.get('email') || '').trim();
    const password = String(f.get('password') || '');
    const name = String(f.get('name') || '').trim();

    const problem = validate({ email, password, name });
    if (problem) { errorBox.textContent = problem; return; }

    errorBox.textContent = '';
    btn.disabled = true;
    const label = btn.textContent;
    btn.textContent = 'Подождите…';
    try {
      const res = mode === 'login'
        ? await api.login(email, password)
        : await api.register({ email, password, display_name: name, role });
      session.save(res.token, res.user);
      go(res.user?.role === 'shelter' ? '#/profile' : '#/feed');
    } catch (err) {
      errorBox.textContent = err.message;
      btn.disabled = false;
      btn.textContent = label;
    }
  }

  function validate({ email, password, name }) {
    if (!email.includes('@') || !email.includes('.')) return 'Введите email в формате name@example.com';
    if (mode === 'register' && !name) return role === 'shelter' ? 'Укажите название приюта или ваше имя' : 'Укажите, как вас зовут';
    if (mode === 'register' && password.length < 6) return 'Пароль должен быть не короче 6 символов';
    if (!password) return 'Введите пароль';
    return '';
  }

  async function demoLogin(role, owner) {
    if (demoBlock.inert) return;
    demoBlock.inert = true;
    try {
      const res = await api.demo(role, owner);
      session.save(res.token, res.user);
      go(res.user?.role === 'shelter' ? '#/profile' : '#/feed');
    } catch (err) {
      demoBlock.inert = false;
      root.querySelector('.form-error').textContent = err.message;
    }
  }

  function draw() {
    const errorBox = h('p', { class: 'form-error', role: 'alert' });
    const submitBtn = h('button', { class: 'btn btn-primary btn-block', type: 'submit' },
      mode === 'login' ? 'Войти' : 'Создать аккаунт');

    const form = h('form', { class: 'form', novalidate: true, onsubmit: (e) => { e.preventDefault(); submit(form, submitBtn, errorBox); } },
      mode === 'register' && h('div', { class: 'seg', role: 'radiogroup', 'aria-label': 'Кто вы' },
        segButton('user', 'Хочу взять питомца'),
        segButton('shelter', 'Я приют или хозяин'),
      ),
      mode === 'register' && field('name', role === 'shelter' ? 'Название приюта или имя' : 'Как вас зовут', 'text', 'name', role === 'shelter' ? 'Приют «Добрые лапы»' : 'Анна'),
      field('email', 'Email', 'email', 'email', 'name@example.com'),
      field('password', 'Пароль', 'password', mode === 'login' ? 'current-password' : 'new-password', mode === 'login' ? '' : 'Не короче 6 символов'),
      errorBox,
      submitBtn,
    );

    demoBlock = h('div', { class: 'demo', hidden: !demo },
      h('p', null, 'Демо-режим: готовые аккаунты для проверки'),
      h('div', { class: 'demo-row' }, DEMO.map((d) =>
        h('button', { class: 'btn btn-soft', type: 'button', onclick: () => demoLogin(d.role) }, d.label))),
      ownerSelector(),
    );
    root.replaceChildren(
      h('button', { class: 'icon-btn auth-back', onclick: () => go('#/welcome'), 'aria-label': 'Назад' }, icon('back')),
      h('div', { class: 'auth-head' },
        h('div', { class: 'brand' }, icon('paw', 26), h('span', null, 'PetMatch')),
        h('h1', null, mode === 'login' ? 'С возвращением' : 'Создайте аккаунт'),
        h('p', null, mode === 'login' ? 'Войдите, чтобы продолжить листать анкеты и переписываться.' : 'Это займёт минуту — и можно искать друга.'),
      ),
      h('div', { class: 'tabs-lite', role: 'tablist' },
        tabButton('register', 'Регистрация'),
        tabButton('login', 'Вход'),
      ),
      healthNotice,
      form,
      demoBlock,
    );
  }

  function segButton(value, text) {
    return h('button', {
      type: 'button', role: 'radio', 'aria-checked': String(role === value),
      class: 'seg-btn' + (role === value ? ' on' : ''),
      onclick: () => { role = value; draw(); },
    }, text);
  }

  function tabButton(value, text) {
    return h('button', {
      type: 'button', role: 'tab', 'aria-selected': String(mode === value),
      class: 'tab-lite' + (mode === value ? ' on' : ''),
      onclick: () => { mode = value; draw(); },
    }, text);
  }

  function field(name, label, type, autocomplete, placeholder) {
    return h('label', { class: 'field' },
      h('span', null, label),
      h('input', { name, type, autocomplete, placeholder, required: true, maxLength: name === 'name' ? 60 : 120 }),
    );
  }

  draw();
  checkServer();
}
