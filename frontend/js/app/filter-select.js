// Select-only combobox shared by the catalogue filters.
// No native select popup: one visual style across desktop browsers and touch devices.
import { h, icon } from './ui.js';

export function filterSelect({ key, label, options, value, onChange, onOpen }) {
  const id = 'filter-' + key;
  let items = options, selected = value, highlighted = 0, opened = false;
  let typed = '', lastTyped = 0;
  let rows = [];
  const text = h('span', { class: 'filter-select-value', id: id + '-value' });
  const button = h('button', {
    class: 'filter-select-trigger', type: 'button', name: key, role: 'combobox',
    'aria-labelledby': id + '-label ' + id + '-value', 'aria-haspopup': 'listbox',
    'aria-controls': id + '-options', 'aria-expanded': 'false',
    onclick: () => opened ? close() : open(),
    onkeydown: handleKey,
  }, text, icon('chevronDown', 17));
  const menu = h('div', { class: 'filter-select-menu', id: id + '-options', role: 'listbox',
    'aria-labelledby': id + '-label', hidden: true });
  const root = h('div', { class: 'field filter-select', dataset: { filter: key } },
    h('span', { id: id + '-label', class: 'filter-select-label' }, label), button, menu);

  function sync() {
    text.textContent = items.find(([v]) => v === selected)?.[1] ?? items[0]?.[1] ?? '';
    root.classList.toggle('has-selection', selected !== '' && key !== 'sort');
    rows = items.map(([v, title], index) => h('div', {
      id: id + '-option-' + index, class: 'filter-option',
      role: 'option', 'aria-selected': String(v === selected), dataset: { value: v },
      // Keep focus on the combobox; clicking a row commits the choice.
      onpointerdown: e => { if (e.pointerType === 'mouse') e.preventDefault(); },
      onmousedown: e => e.preventDefault(),
      onclick: () => choose(index),
    }, h('span', null, title), icon('check', 16)));
    menu.replaceChildren(...rows);
    if (items.length <= 1) menu.append(h('p', { class: 'filter-option-hint', role: 'presentation' },
      key === 'city' ? 'Других городов в доступных анкетах пока нет.' : 'Других вариантов пока нет.'));
  }

  function position() {
    const rect = button.getBoundingClientRect?.();
    if (!rect) return;
    const viewport = root.closest?.('.view')?.getBoundingClientRect();
    const below = Math.min(window.innerHeight, viewport?.bottom ?? window.innerHeight) - rect.bottom - 12;
    const above = rect.top - Math.max(0, viewport?.top ?? 0) - 12;
    const up = below < 220 && above > below;
    root.classList.toggle('opens-up', up);
    menu.style.maxHeight = Math.max(74, Math.min(290, up ? above : below)) + 'px';
  }

  function highlight(index, scroll = true) {
    highlighted = Math.max(0, Math.min(items.length - 1, index));
    rows.forEach((row, i) => row.classList.toggle('is-highlighted', i === highlighted));
    const option = rows[highlighted];
    if (opened && option) {
      button.setAttribute('aria-activedescendant', option.id);
      if (scroll && Number.isFinite(option.offsetTop)) {
        const top = option.offsetTop, bottom = top + option.offsetHeight;
        if (top < menu.scrollTop) menu.scrollTop = top;
        else if (bottom > menu.scrollTop + menu.clientHeight) menu.scrollTop = bottom - menu.clientHeight;
      }
    }
  }

  function open() {
    onOpen?.();
    opened = true;
    root.classList.toggle('is-open', true);
    button.setAttribute('aria-expanded', 'true');
    menu.hidden = false;
    position();
    highlight(Math.max(0, items.findIndex(([v]) => v === selected)));
  }

  function close() {
    if (!opened) return;
    opened = false;
    menu.hidden = true;
    root.classList.toggle('is-open', false);
    button.setAttribute('aria-expanded', 'false');
    button.removeAttribute?.('aria-activedescendant');
    typed = '';
  }

  function choose(index) {
    if (!items[index]) return;
    const next = items[index][0];
    close();
    selected = next;
    sync();
    button.focus();
    onChange?.(next);
  }

  function handleKey(e) {
    const k = e.key;
    if (k === 'Escape' && opened) { e.preventDefault(); close(); return; }
    if (k === 'Tab') { close(); return; }
    if (k === 'ArrowDown' || k === 'ArrowUp') {
      e.preventDefault();
      if (!opened) open();
      else highlight(highlighted + (k === 'ArrowDown' ? 1 : -1));
      return;
    }
    if (k === 'Enter' || k === ' ') {
      e.preventDefault();
      if (opened) choose(highlighted); else open();
      return;
    }
    if (k === 'Home' || k === 'End') {
      e.preventDefault();
      if (!opened) open();
      highlight(k === 'Home' ? 0 : items.length - 1);
      return;
    }
    if (k?.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      if (!opened) open();
      const now = Date.now();
      typed = now - lastTyped > 650 ? k : typed + k;
      lastTyped = now;
      const normalize = s => s.toLocaleLowerCase('ru').replaceAll('ё', 'е');
      const index = items.findIndex(([, name]) => normalize(name).startsWith(normalize(typed)));
      if (index >= 0) highlight(index);
    }
  }

  sync();
  return {
    root, button, menu, close,
    setValue(next) { selected = next; sync(); if (opened) highlight(items.findIndex(([v]) => v === selected)); },
    setOptions(next, value) { items = next; selected = value; sync(); if (opened) { position(); highlight(items.findIndex(([v]) => v === selected)); } },
  };
}
