import {h, icon, petPhoto, profileLink} from './ui.js';
import {photoUrl} from './api.js';
import {petMeta, labels} from './pet-details.js';
import {compatibilityPanel, comparisonTable, shelterCards, toolTrace, providerLabel} from './agent-ui.js';
import {petsOf} from './agent-session.js';

const ordinal = ['первый','второй','третий','четвёртый'];
const list = value => Array.isArray(value) ? value : [];

function evidence(result,pet,match) {
  const reasons = list(result.reasons?.[pet.id]);
  const warnings = list(result.warnings?.[pet.id]);
  const factors = list(match?.factors);
  const known = Number.isFinite(match?.score);
  const subtitle = reasons[0] || factors.find(f=>f.status==='match')?.reason || pet.description;
  const hasDetails = reasons.length > 1 || factors.length > 0 || known || warnings.length > 1;
  return h('div',{class:'ai-evidence'},
    subtitle && h('p',{class:'ai-evidence-summary'},subtitle),
    warnings.length>0 && h('p',{class:'ai-warning'},icon('info',15),warnings[0]),
    hasDetails && h('details',{class:'ai-evidence-more'},
      h('summary',null,
        known ? h('span',{class:'ai-score-line'},
          h('span',null,'Совпадение '+match.score+'%'),
          Number.isFinite(match.coverage) && h('span',null,'Полнота данных '+match.coverage+'%')) : 'Почему в подборке',
        icon('chevronDown',15)),
      ...reasons.slice(1).map(why=>h('p',null,why)),
      ...warnings.slice(1).map(why=>h('p',{class:'ai-warning'},icon('info',15),why)),
      (known || factors.length > 0) && compatibilityPanel(match)));
}

function petCard(pet, index, result, controls, latest) {
  const {go, state, onSave, onApply, onAsk} = controls;
  const open = ()=>go('#/pet/'+pet.id);
  const sent = state.applied.has(pet.id);
  const saved = state.saved.has(pet.id);
  const prepared = result.confirmation_pet_id===pet.id && latest;
  const unavailable = pet.status && pet.status!=='available';
  const line = [pet.details?.location,labels.activity[pet.details?.activity]].filter(Boolean).join(' · ');
  const match = list(result.compatibility).find(x=>x.pet_id===pet.id);
  const chat = pet.adoption_mode==='strict' ? 'Чат после одобрения' : 'Чат сразу';
  const button = sent ?
    h('button',{class:'btn btn-soft',type:'button',onclick:()=>go('#/requests')},icon('check',16),'Мои заявки') :
    unavailable ? h('span',{class:'muted'},'Анкета недоступна') :
    h('button',{class:'btn btn-primary',type:'button',onclick:()=>onApply(pet,prepared)},
      prepared?'Подтвердить заявку':'Хочу познакомиться');

  return h('article',{class:'ai-pet-card',dataset:{pet:pet.id}},
    h('div',{class:'ai-pet-summary'},
      h('button',{class:'ai-pet-picture',type:'button','aria-label':'Открыть анкету '+pet.name,onclick:open},
        petPhoto(photoUrl(pet.photos?.[0]),'ai-pet-photo'),h('span',{class:'ai-pet-number'},String(index+1))),
      h('div',{class:'ai-pet-info'},
        h('button',{class:'text-link pet-name',type:'button',onclick:open},pet.name),
        h('p',null,petMeta(pet)),line&&h('p',null,line),
        h('div',{class:'pet-owner-line'},profileLink(pet.owner_id,pet.owner_name,photoUrl(pet.owner_avatar),go,{showAvatar:false}))),
      !unavailable && (!sent || saved) && h('button',{type:'button',class:'ai-bookmark',
        'aria-label':(saved?'Убрать из избранного · ':'В избранное · ')+pet.name,
        title:saved?'Убрать из избранного':'Сохранить без заявки',
        'aria-pressed':String(saved),onclick:()=>onSave(pet)},icon(saved?'bookmarkFill':'bookmark',19))),
    evidence(result,pet,match),
    prepared && !sent && h('p',{class:'agent-confirm-note'},'Владелец получит заявку после подтверждения. '+chat+'.'),
    h('div',{class:'ai-pet-links'},
      h('button',{type:'button',class:'text-link',onclick:open},'Вся анкета',icon('arrowRight',14)),
      latest && !sent && !unavailable && ordinal[index] && h('button',{type:'button',class:'text-link',
        disabled:!!state.busy,onclick:()=>onAsk('Почему '+ordinal[index]+'?')},icon('sparkles',14),'Объяснить выбор')),
    h('div',{class:'ai-pet-actions'},button,!sent && !unavailable && !prepared && h('span',null,chat)));
}

function careSources(sources) {
  const items = [];
  for (const source of list(sources)) {
    let url;
    try { url = new URL(source.url); } catch { continue; }
    if (!['https:','http:'].includes(url.protocol) || url.username || url.password) continue;
    items.push(h('a',{href:url.href,target:'_blank',rel:'noopener noreferrer'},source.title || url.hostname,icon('arrowRight',14)));
  }
  return items.length>0 && h('div',{class:'ai-sources'},h('strong',null,'Источники'),...items);
}

export function agentReply(result, controls, latest) {
  const pets = petsOf(result);
  return h('article',{class:'ai-message from-agent'},
    h('header',{class:'ai-message-label'},
      h('span',{class:'ai-mark'},icon('sparkles',15)),
      h('strong',null,'PetMatch AI'),
      h('span',{class:'ai-source'},providerLabel(result.provider,result.mode,result.engine))),
    h('p',{class:'ai-message-text'},result.answer),
    result.comparison && comparisonTable(pets,result.compatibility,controls.go),
    shelterCards(result.shelters,controls.go),
    pets.length > 0 && h('div',{class:'ai-pet-grid'},
      ...pets.map((pet,index)=>petCard(pet,index,result,controls,latest))),
    careSources(result.sources),
    toolTrace(result));
}

export function startPanel(draft) {
  const starters = [
    ['sparkles','Подбери по моему профилю'],
    ['bookmark','Покажи из избранного'],
    ['search','Ищу спокойную собаку'],
    ['paw','Как подготовить дом к появлению кошки?']
  ];
  return h('div',{class:'ai-start'},
    h('div',{class:'ai-start-art','aria-hidden':'true'},
      ...['16','01','28'].map(id=>h('img',{src:'assets/pets/demo'+id+'.jpg',alt:''}))),
    h('h2',null,'Кого вы хотите найти?'),
    h('p',null,'Расскажите о своём ритме жизни и пожеланиях. Помогу выбрать питомца, сравнить анкеты и подготовиться к знакомству.'),
    h('div',{class:'ai-start-ideas'},...starters.map(([key,label])=>
      h('button',{type:'button',class:'ai-idea',onclick:()=>draft(label)},
        h('span',{class:'ai-icon'},icon(key,18)),h('span',null,label),icon('arrowRight',16)))));
}
