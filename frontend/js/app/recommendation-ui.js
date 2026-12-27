import { h, icon, toast } from './ui.js';
import { compatibilityPanel } from './agent-ui.js';
import { api } from './api.js';

const cleanList=value=>Array.isArray(value)?value.filter(v=>typeof v==='string'&&v.trim()):[];

// Render structured server explanations as text, never as HTML.
// Ranking is an ordering index, so it is deliberately not shown as a probability.
export function recommendationInsight(value){
 if(!value)return null;
 const reasons=cleanList(value.reasons),warnings=cleanList(value.warnings);
 if(!reasons.length&&!warnings.length)return null;
 const labels={profile:'Ваши пожелания',long:'Вся история',recent:'Недавний выбор',community:'Люди с похожими лайками'};
 const components=Object.entries(labels).filter(([key])=>Number.isFinite(value.components?.[key]));
 const more=h('div',{class:'recommendation-details',hidden:true},
  reasons.length>1&&h('ul',null,...reasons.slice(1).map(text=>h('li',null,text))),
  warnings.length>1&&h('ul',{class:'recommendation-notes'},...warnings.slice(1).map(text=>h('li',null,text))),
  value.exploration && h('p',{class:'exploration-note'},'При выборе лента учла и разнообразие уже просмотренных анкет.'),
  components.length>0&&h('div',{class:'ranking-components'},
    ...components.map(([key,label])=>h('p',null,label,h('strong',null,value.components[key]+' / 100'))),
    h('p',{class:'recommendation-footnote'},'Чем выше балл, тем ближе анкета к вашим интересам по этому признаку.')),
  value.compatibility?.factors?.length>0 && compatibilityPanel(value.compatibility),
  h('p',{class:'recommendation-footnote'},'Условия знакомства уточняйте у владельца.'));
 const toggle=h('button',{class:'recommendation-more',type:'button','aria-expanded':'false',onclick:()=>{
  more.hidden=!more.hidden;toggle.setAttribute('aria-expanded',String(!more.hidden));
  toggle.textContent=more.hidden?'Что учтено':'Скрыть подробности';
 }},'Что учтено');
 return h('section',{class:'recommendation-insight','aria-label':'Почему питомец в подборке'},
  reasons.length>0&&h('p',{class:'recommendation-reason'},icon('sparkles',15),h('span',null,reasons[0])),
  warnings.length>0&&h('p',{class:'recommendation-warning'},icon('info',15),h('span',null,warnings[0])),
  toggle,more);
}

// This section is private and is never part of the public profile.
export function interestPanel() {
  const box = h('div',{class:'insights-body'});
  const metrics = [['impressions','Показы'],['views','Открытия'],['favorites','Закладки'],['likes','Лайки'],['skips','Пропуски']];
  const panel = h('details',{class:'surface feed-insights', ontoggle:()=>{
    if (panel.open && !loaded) load();
  }}, h('summary',null,icon('chart',18),'Как лента учитывает мой выбор',icon('chevronDown',16)), box);
  let loaded = false, busy = false;

  function interest(row) {
    const score = Math.max(0, Math.min(100, Number(row.percent)||0));
    const fill = h('span');
    fill.style.width = score + '%';
    return h('div',{class:'interest-row'},
      h('div',null,h('strong',null,row.label),h('small',null,'Лайки · '+row.likes+'   Пропуски · '+row.skips)),
      h('div',{class:'interest-meter','aria-hidden':'true'},fill),
      h('strong',null,score+' / 100'));
  }
  async function load() {
    if (busy) return;
    busy = true;
    box.replaceChildren(h('p',{class:'muted'},'Загружаем историю…'));
    try {
      const {summary} = await api.recommendations();
      const interests = Array.isArray(summary.interests) ? summary.interests : [];
      const reset = h('button',{class:'text-link insights-reset',type:'button',onclick:()=>{
        confirm.hidden=false; reset.hidden=true;
      }},icon('undo',16),'Сбросить историю подбора');
      const confirm = h('div',{class:'insights-confirmation', hidden:true},
        h('p',null,'Лента забудет прошлые реакции и просмотры. Пропущенные анкеты смогут появиться снова. Профиль, избранное, заявки и чаты сохранятся.'),
        h('div',null,h('button',{class:'btn btn-primary btn-sm insights-confirm',type:'button',onclick:async()=>{
          if (busy) return;
          busy = confirm.inert = true;
          try {
            await api.feedEvent('reset');
          } catch (e) {
            toast(e.message,'error');
            return;
          } finally {
            busy = confirm.inert = false;
          }
          if (panel.isConnected) {
            toast('История подбора сброшена','success');
            loaded = false;
            load();
          }
        }},'Сбросить историю'),
        h('button',{class:'btn btn-soft btn-sm',type:'button',onclick:()=>{reset.hidden=false;confirm.hidden=true;}},'Отмена')));
      box.replaceChildren(
        h('p',{class:'muted'},'После последнего сброса. Для каждого питомца учитывается одно главное действие. Например, лайк заменяет открытие анкеты.'),
        h('div',{class:'insight-stats'},...metrics.map(([key,label])=>h('div',null,h('strong',null,summary[key]||0),h('span',null,label)))),
        interests.length ? h('div',{class:'interest-list'},
          h('h3',null,'Интересы по вашим оценкам'),
          h('p',{class:'muted'},'Лайки повышают балл, пропуски снижают. Пока оценок мало, балл остаётся ближе к 50.'),
          ...interests.slice(0,6).map(interest),
          interests.length>6 && h('details',{class:'interest-more'},
            h('summary',null,'Остальные характеристики ('+(interests.length-6)+')'),
            ...interests.slice(6).map(interest))) :
          h('p',{class:'muted'},'Здесь появятся ваши предпочтения по виду, возрасту, полу, размеру и активности питомцев.'),
        reset,confirm);
      loaded = true;
    } catch (e) {
      box.replaceChildren(h('p',{class:'form-error',role:'alert'},e.message),
        h('button',{class:'text-link',type:'button',onclick:load},'Повторить'));
    } finally {
      busy = false;
    }
  }
  return panel;
}
