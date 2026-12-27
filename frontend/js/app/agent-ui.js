import { h, icon } from './ui.js';
import { petMeta } from './pet-details.js';

const factorLabels={match:'Совпадает',partial:'Частично',conflict:'Есть сложность',unknown:'Неизвестно'};
const toolLabels={
 get_recommendations:'Подбор по профилю и реакциям',
 search_pets:'Поиск в каталоге',get_pet_details:'Чтение анкеты',
 get_shelter_profile:'Профиль владельца',calculate_compatibility:'Расчёт совместимости',
 compare_pets:'Сравнение питомцев',prepare_adoption_request:'Подготовка заявки',
 ask_clarification:'Уточнение пожеланий', choose_question:'Выбор уточняющего вопроса',
 get_favorites:'Поиск в избранном',search_guides:'Поиск в справочнике',retrieve_knowledge:'Поиск в справочнике', care_advice:'Рекомендации по уходу', search_knowledge:'Поиск в справочнике',
 semantic_search:'Поиск по смыслу', explain_recommendation:'Объяснение подбора',
 update_state:'Уточнение условий', validate_results:'Проверка условий', classify_intent:'Анализ запроса',
};
export function providerLabel(provider,mode,engine){
 const label={openrouter:'OpenRouter',ollama:'Ollama · локально'}[provider]||engine||'Локальный подбор';
 return mode==='partial'?label+' · частичный результат':label;
}

export function compatibilityPanel(match){
 if(!match)return null;
 const score=Number.isFinite(match.score)?Math.max(0,Math.min(100,match.score)):null;
 const factors=Array.isArray(match.factors)?match.factors:[];
 const coverage=Math.max(0,Math.min(100,Number(match.coverage)||0));
 if(!factors.length)return h('div',{class:'compatibility-empty'},icon('info',16),'Расскажите о жилье, графике и опыте, чтобы рассчитать совместимость.');
 const tone=score===null?'unknown':score>=75?'match':score>=45?'partial':'conflict';
 const fill=h('span',{class:'compatibility-progress-fill '+tone});fill.style.width=(score??0)+'%';
 return h('section',{class:'compatibility-panel'},
  h('div',{class:'compatibility-head'},h('div',null,h('strong',null,'Совпадение по факторам'),h('small',null,'Совпадение учитывает только известные условия. Полнота показывает долю их веса среди всех условий. Чем меньше данных, тем важнее уточнить детали у владельца.')),h('strong',{class:'compatibility-score '+tone},score===null?'Нет оценки':score+'%')),
  score!==null&&h('div',{class:'compatibility-progress',role:'progressbar','aria-label':'Совпадение по известным факторам','aria-valuemin':'0','aria-valuemax':'100','aria-valuenow':String(score)},fill),
  h('div',{class:'compatibility-coverage'},icon('info',14),'Доступность данных: '+coverage+'%'),
  h('details',{class:'compatibility-details'},h('summary',null,'Почему такой результат ('+factors.length+')'),
   h('div',{class:'compatibility-factors'},...factors.map(f=>h('div',{class:'compatibility-factor'},
    h('div',{class:'factor-heading'},h('strong',null,f.label),h('span',{class:'factor-status '+(factorLabels[f.status]?f.status:'unknown')},factorLabels[f.status]||'Неизвестно')),
    h('p',null,f.reason))))));
}

export function toolTrace(result){
 const {tools,model,mode,engine,intent_model,semantic_model,question_gain}=result;
 if(!Array.isArray(tools)||!tools.length)return null;
 return h('details',{class:'agent-trace'},
  h('summary',null,icon('check',16),'Действия агента',h('span',{class:'agent-trace-count'},String(tools.length))),
  engine&&h('p',{class:'agent-model-text'},engine),
  model&&h('p',{class:'agent-model-text'},'Языковая модель · '+model),
  intent_model&&h('p',{class:'agent-model-text'},'Распознавание запроса · '+intent_model),
  semantic_model&&h('p',{class:'agent-model-text'},'Смысловая близость анкет · '+semantic_model),
  question_gain>0&&h('p',{class:'agent-model-text'},'Вопрос выбран по тому, как хорошо ответы разделяют подходящие анкеты. Оценка информативности — '+question_gain.toLocaleString('ru-RU')+' бит.'),
  mode==='partial'&&h('p',{class:'agent-model-text'},'Показан проверенный результат завершённых инструментов.'),
  ...tools.map(t=>h('div',{class:'agent-tool-row'},h('span',{class:'agent-tool-icon '+(t.status==='ok'?'ok':'error')},icon(t.status==='ok'?'check':'x',14)),
    h('span',null,toolLabels[t.name]||'Инструмент'),h('small',null,t.status==='ok'?'Выполнено':'Не выполнено'))));
}

export function comparisonTable(pets,compatibility,go){
 if(!Array.isArray(pets)||pets.length<2)return null;
 const scores=new Map((compatibility||[]).map(m=>[m.pet_id,m]));
 const activity={low:'Спокойный',medium:'Умеренный',high:'Активный'};
 const rows=[
  ['Вид и возраст',p=>petMeta(p)],
  ['Город',p=>p.details?.location||'Не указан'],
  ['Активность',p=>activity[p.details?.activity]||'Не указана'],
  ['Остаётся один',p=>p.details?.alone||'Не указано'],
  ...[['Дети','children'],['Кошки','cats'],['Собаки','dogs']].map(([label,key])=>[label,p=>({yes:'Ладит',no:'Не ладит'}[p.details?.[key]]||'Уточните')]),
  ['Совпадение',p=>Number.isFinite(scores.get(p.id)?.score)?scores.get(p.id).score+'%':'Нет оценки'],
  ['Доступность данных',p=>scores.has(p.id)?scores.get(p.id).coverage+'%':'—'],
 ];
 return h('section',{class:'agent-comparison'},h('h3',null,'Сравнение анкет'),h('div',{class:'agent-comparison-scroll',tabIndex:0,'aria-label':'Таблица сравнения'},
  h('table',null,h('thead',null,h('tr',null,h('th',{scope:'col'},'Характеристика'),...pets.map(p=>h('th',{scope:'col'},go?h('button',{class:'text-link',onclick:()=>go('#/pet/'+p.id)},p.name):p.name)))),
  h('tbody',null,...rows.map(([label,read])=>{
    const values=pets.map(read);
    const different=new Set(values).size>1;
    return h('tr',{class:different?'comparison-different':''},
     h('th',{scope:'row'},label),...values.map(value=>h('td',null,value)));
  })))));
}

export function shelterCards(shelters,go){
 if(!Array.isArray(shelters)||!shelters.length)return null;
 return h('section',{class:'agent-shelters'},...shelters.map(s=>h('article',{class:'agent-shelter-card'},
  h('span',{class:'agent-shelter-icon'},icon('paw',24)),h('div',null,h('button',{class:'text-link pet-name',onclick:()=>go('#/user/'+s.id)},s.name),
   h('p',{class:'muted'},[s.role==='shelter'?'Приют / владелец':'Владелец',s.location].filter(Boolean).join(' · ')),
   (s.details?.mission||s.bio)&&h('p',{class:'agent-shelter-description'},s.details?.mission||s.bio),
   s.details?.public_adoption_process&&h('p',{class:'muted'},'Знакомство: '+s.details.public_adoption_process),
   h('button',{class:'btn btn-soft btn-sm',onclick:()=>go('#/user/'+s.id)},'Открыть профиль')))));
}
