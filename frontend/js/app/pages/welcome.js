import { h, icon } from '../ui.js';

export function WelcomePage(container, { go }) {
  const signup = () => go('#/auth/register');
  const login = () => go('#/auth/login');
  const shelter = () => go('#/auth/register/shelter');
  const benefit = (symbol, title, text) => h('article', { class: 'landing-benefit' },
    h('span', { class: 'landing-benefit-icon' }, icon(symbol, 23)),
    h('div', null, h('h2', null, title), h('p', null, text))
  );

  container.append(h('section', { class: 'landing', 'aria-label': 'PetMatch' },
    h('header', { class: 'landing-header' },
      h('a', { class: 'nav-brand landing-brand', href: '#/welcome', 'aria-label': 'PetMatch — главная' },
        h('span', { class: 'brand-mark' }, icon('paw', 25)), h('strong', null, 'PetMatch')),
      h('div', { class: 'landing-header-actions' },
        h('button', { class: 'btn btn-outline landing-login', onclick: login }, 'Войти'),
        h('button', { class: 'btn btn-primary landing-register', onclick: signup }, 'Регистрация'))
    ),
    h('div', { class: 'landing-main' },
      h('div', { class: 'landing-hero' },
        h('div', { class: 'landing-copy' },
          h('h1', null, 'Найдите друга.', h('span', null, 'Подарите дом.')),
          h('p', { class: 'landing-lead' }, 'PetMatch помогает питомцам из приютов и от ответственных владельцев найти семью. Выберите того, кто подходит именно вам.'),
          h('div', { class: 'landing-actions' },
            h('button', { class: 'btn btn-primary btn-lg', onclick: signup }, 'Найти питомца', icon('arrowRight', 19)),
            h('button', { class: 'btn btn-outline btn-lg', onclick: shelter }, 'Разместить анкету')
          )
        ),
        h('div', { class: 'landing-visual' },
          h('img', { src: '/assets/landing/together.jpg', alt: 'Собака и кошка на уютном диване', fetchPriority: 'high' })
        )
      ),
      h('section', { class: 'landing-benefits', 'aria-label': 'Возможности PetMatch' },
        benefit('search', 'Каталог и фильтры', 'Подробные анкеты и фильтры по виду, возрасту и характеру.'),
        benefit('sparkles', 'Персональный AI-подбор', 'Расскажите о себе — помощник предложит подходящих питомцев.'),
        benefit('chat', 'Прямое знакомство', 'Отправляйте заявки и общайтесь с владельцами в чате.')
      )
    )
  ));
}
