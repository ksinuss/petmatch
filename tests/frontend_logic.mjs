// Minimal DOM adapter to exercise real page event handlers without Chromium.
// Not a visual/layout test. Run with Node 22+.
import assert from 'node:assert/strict';
class Element {
 constructor(tag){this.tagName=tag;this.children=[];this.parent=null;this.className='';this.listeners={};this.style={};this.dataset={};this.value='';this.disabled=false;this.hidden=false;this.id='';this._text='';this.classList={add:(x)=>{if(!this.classList.contains(x))this.className+=' '+x;},contains:x=>this.className.split(' ').includes(x),toggle:(x,on)=>{this.className=this.className.split(' ').filter(v=>v!==x).join(' ')+(on?' '+x:'');}};}
 append(...nodes){for(const node of nodes){node.parent=this;this.children.push(node);}}
 replaceChildren(...nodes){this.children=[];this._text='';this.append(...nodes);}
 remove(){if(this.parent)this.parent.children=this.parent.children.filter(x=>x!==this);}
 addEventListener(event,cb){(this.listeners[event]??=[]).push(cb);}
 setAttribute(k,v){this[k]=v;}
 removeAttribute(k){delete this[k];}
 contains(node){return node===this||this.nodes.includes(node);}
 focus(){}
 get textContent(){return this._text+this.children.map(n=>n.textContent).join('');}
 set textContent(v){this.children=[];this._text=String(v);}
 get scrollHeight(){return 100;}
 get nodes(){return this.children.flatMap(n=>[n,...n.nodes]);}
 querySelector(s){return this.nodes.find(n=>s[0]==='#'?n.id===s.slice(1):s[0]==='.'?n.classList.contains(s.slice(1)):n.tagName===s);}
 emit(event,props={}){for(const cb of this.listeners[event]||[])cb({target:this,preventDefault(){},...props});}
}
globalThis.Node=Element;
const root=new Element('root'),shell=new Element('div'),page=new Element('main'),toasts=new Element('div');
shell.id='app';toasts.id='toasts';page.id='view';root.append(shell,toasts);shell.append(page);
const documentEvents={};
globalThis.document={createElement:t=>new Element(t),createTextNode:t=>{const el=new Element('#text');el.textContent=t;return el;},getElementById:id=>root.querySelector('#'+id),
 addEventListener:(event,cb)=>(documentEvents[event]??=[]).push(cb),
 removeEventListener:(event,cb)=>{documentEvents[event]=(documentEvents[event]||[]).filter(f=>f!==cb);},
 emit:(event,props)=>{for(const cb of documentEvents[event]||[])cb(props);}
};
globalThis.localStorage={getItem:()=>JSON.stringify({token:'test',user:{id:1,display_name:'Анна',role:'user'}})};
const {api,session}=await import('../frontend/js/app/api.js');
const realFeed=api.feed;
const realRecommendations=api.recommendations;
const {FeedPage}=await import('../frontend/js/app/pages/feed.js');
const {RequestsPage}=await import('../frontend/js/app/pages/requests.js');
const {AssistantPage}=await import('../frontend/js/app/pages/assistant.js');
let goTo='',requests=[],owner=false;
const pet=(id,name,mode)=>({id,name,owner_id:2,owner_name:'Приют',adoption_mode:mode,type:'cat',age:0,details:{age_months:3,sex:'male'},photos:[],status:'available'});
const pets=[pet(1,'Котик','open'),pet(2,'Тишка','strict')];
api.feed=async()=>pets;
const {defaultFilters,filterPets,facets}=await import('../frontend/js/app/catalog-filters.js');
const recommendationResult=(items,summary={mode:'discovery',likes:0,skips:0,profile_signals:0},filters={})=>{
 const visible=filterPets(items,{...defaultFilters(),...filters});
 return {
  items:visible.slice(0,1).map(p=>({...p,recommendation:{rank_score:57,reasons:['Питомец доступен для знакомства'],warnings:['Совместимость с детьми нужно уточнить']}})),
  summary,method:'adaptive-hybrid-v2',total:visible.length,facets:facets(items,filters),favorites_count:0
 };
};
api.recommendations=async filters=>recommendationResult((await api.feed()).filter(p=>!requests.some(r=>r.pet_id===p.id)),undefined,filters);
api.swipe=api.createAdoptionRequest=async id=>{let p=pets.find(x=>x.id===id);let r=requests.find(x=>x.pet_id===id);if(!r){r={id,pet_id:id,pet_name:p.name,owner_id:2,user_id:1,owner_name:'Приют',user_name:'Анна',status:'new',adoption_mode:p.adoption_mode,match_id:p.adoption_mode==='open'?id:0,created_at:'2026-12-24 10:00:00'};requests.push(r);}return r;};
api.adoptionRequests=async()=>requests.map(r=>({...r,chat_available:r.status!=='declined'&&(r.adoption_mode==='open'||r.status==='approved')}));
let chatCalls=[];
api.requestChat=async id=>{chatCalls.push(id);const r=requests.find(x=>x.id===id);if(!r||r.status==='declined'||(r.adoption_mode==='strict'&&r.status!=='approved'))throw new Error('Недоступен');r.match_id=id;return {match_id:id,chat_available:true};};
api.updateRequestStatus=async(id,status)=>{const r=requests.find(x=>x.id===id);r.status=status;if(status==='approved')r.match_id=id;return r;};
api.aiSession=async()=>{throw Object.assign(new Error('legacy'),{status:404});};
api.aiChat=async()=>({answer:'Котята из каталога',provider:'catalog',pets});
const ctx={go:to=>{goTo=to;}};
const pause=()=>new Promise(r=>setTimeout(r,25));
const button=(node,label)=>node.nodes.find(n=>n.tagName==='button'&&n.textContent===label);
let cleanup=FeedPage(page,ctx);await pause();
assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,1);
assert(page.querySelector('.catalog-card').textContent.includes('Котик'));
button(page,'Хочу познакомиться').emit('click');await pause();
let overlay=shell.querySelector('.application-overlay');assert(overlay);
button(overlay,'Перейти в чат').emit('click');assert.equal(goTo,'#/chat/1');
button(page,'Хочу познакомиться').emit('click');await pause();
overlay=shell.querySelector('.application-overlay');assert(overlay&&!button(overlay,'Перейти в чат'));
button(overlay,'Мои заявки').emit('click');assert.equal(goTo,'#/requests');
cleanup();page.replaceChildren();
// Legacy open application without a match must still have a direct CTA.
requests[0].match_id=0;
cleanup=RequestsPage(page,ctx);await pause();assert(page.textContent.includes('Ожидаем подтверждения владельца.'));
assert(button(page,'Чат после подтверждения').disabled);
button(page,'Перейти в чат').emit('click');await pause();assert.equal(goTo,'#/chat/1/requests');assert.equal(requests[0].match_id,1);assert.deepEqual(chatCalls,[1]);
cleanup();page.replaceChildren();
globalThis.localStorage.getItem=()=>JSON.stringify({token:'owner',user:{id:2,display_name:'Приют',role:'shelter'}});
cleanup=RequestsPage(page,ctx);await pause();button(page,'Подтвердить заявку').emit('click');await pause();
assert.equal(requests[1].match_id,2);assert.equal(page.nodes.filter(n=>n.tagName==='button'&&n.textContent==='Перейти в чат').length,2);
const strictCard=page.nodes.find(n=>n.classList.contains('request-card')&&n.textContent.includes('Тишка'));button(strictCard,'Перейти в чат').emit('click');await pause();assert.equal(goTo,'#/chat/2/requests');assert.deepEqual(chatCalls,[1,2]);
cleanup();page.replaceChildren();
globalThis.localStorage.getItem=()=>JSON.stringify({token:'test',user:{id:1,display_name:'Анна',role:'user'}});
cleanup=RequestsPage(page,ctx);await pause();
const approvedCard=page.nodes.find(n=>n.classList.contains('request-card')&&n.textContent.includes('Тишка'));button(approvedCard,'Перейти в чат').emit('click');await pause();assert.equal(goTo,'#/chat/2/requests');assert.deepEqual(chatCalls,[1,2,2]);cleanup();page.replaceChildren();
cleanup=AssistantPage(page,ctx);await pause();page.querySelector('.ai-chat-input').value='Хочу котёнка';page.querySelector('.ai-chat-form').emit('submit');await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('ai-pet-card')).length,2);
button(page,'Хочу познакомиться').emit('click');await pause();assert(page.querySelector('.ai-confirm'));button(page,'Подтвердить заявку').emit('click');await pause();assert(button(shell.querySelector('.application-overlay'),'Перейти в чат'));
cleanup();page.replaceChildren();
cleanup=AssistantPage(page,ctx);await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('ai-pet-card')).length,2);cleanup();
console.log('PASS: direct request-to-chat clicks on both roles, legacy missing match, approval, AI cards (mock API, real JS handlers)');
shell.querySelector('.application-overlay')?.remove();page.replaceChildren();
const {AddPetPage}=await import('../frontend/js/app/pages/add.js');
const {ProfilePage}=await import('../frontend/js/app/pages/profile.js');
const {PetPage}=await import('../frontend/js/app/pages/pet.js');
const {UserPage}=await import('../frontend/js/app/pages/user.js');
const {ChatsPage}=await import('../frontend/js/app/pages/chats.js');
const {ChatPage}=await import('../frontend/js/app/pages/chat.js');
const {petFields}=await import('../frontend/js/app/form-schema.js');
const field=(name)=>page.nodes.find(n=>n.name===name&&['input','select','textarea'].includes(n.tagName));
const set=(name,value)=>{const n=field(name);assert(n,name);n.value=value;};
const click=(label)=>{const el=button(page,label);assert(el,label);el.emit('click');};
globalThis.FormData=class {
 constructor(form){this.data=new Map();if(form)for(const n of form.nodes){if(!n.name||n.disabled||!['input','select','textarea'].includes(n.tagName))continue;if(['checkbox','radio'].includes(n.type)&&!n.checked)continue;const value=n.tagName==='select'?(n.value||n.children.find(x=>x.selected)?.value||n.children[0]?.value||''):n.value;this.data.set(n.name,value??'');}}
 get(k){return this.data.get(k);} has(k){return this.data.has(k);} entries(){return this.data.entries();} append(k,v){this.data.set(k,v);}
};
const ownerAccount={id:2,display_name:'Приют',role:'shelter',email:'private@test',bio:'О приюте',location:'Москва',avatar_url:'/uploads/owner.png'};
const personAccount={id:1,display_name:'Анна',role:'user',email:'private2@test',bio:'Ищу питомца',location:'Москва',avatar_url:'/uploads/person.png'};
let current=ownerAccount,extra={},created=null,updated=null;
globalThis.localStorage.getItem=()=>JSON.stringify({token:'test',user:current});
api.me=async()=>current;api.updateMe=async data=>Object.assign(current,data);
api.profileDetails=async()=>extra;api.updateProfileDetails=async data=>{extra={...extra,...data};return extra;};
api.myPets=async()=>current.id===2?(created?[created]:pets):[];
api.user=async id=>({...(id===2?ownerAccount:personAccount),email:undefined,details:id===1?{occupation:extra.occupation,housing:extra.share_lifestyle==='yes'?extra.housing:undefined}: {organization_type:'Приют'}});
api.userPets=async id=>id===2?(created?[created]:pets):[];
let photos=[{id:1,url:'/assets/shelter/demo01.jpg'}];
api.userPhotos=async id=>id===2?photos:[];
api.uploadGalleryPhoto=async file=>{const p={id:photos.length+10,url:'/uploads/'+file.name};photos=[...photos,p];return p;};
api.removeGalleryPhoto=async id=>{photos=photos.filter(p=>p.id!==id);return {id};};
api.pet=async id=>id===99?created:pets.find(p=>p.id===id);
api.createPet=async data=>{created={...data,id:99,owner_id:2,owner_name:'Приют',owner_avatar:ownerAccount.avatar_url,status:'available',photos:[]};return created;};
api.updatePet=async(id,data)=>{assert.equal(id,99);updated=data;Object.assign(created,data);return created;};
api.matches=async()=>[{id:1,pet:{id:99,name:created?.name||'Котик',photo:''},partner:current.id===2?personAccount:ownerAccount,last_message:null}];
api.messages=async()=>[];
cleanup=AddPetPage(page,{...ctx,params:[]});await pause();
assert.equal(petFields.length,42);
for(const f of petFields)assert(field(f.key),'Missing create field '+f.key);
set('name','Барсик');set('type','rabbit');set('species','Домашний кролик');set('description','Очень добрый');set('coat','Короткая');set('toilet','Приучен к лотку');set('medication','По назначению');set('ideal_family','Спокойная семья');set('age',0);set('age_months',4);
page.querySelector('.pet-editor').emit('submit');await pause();
assert.equal(goTo,'#/pet/99');assert.equal(created.type,'rabbit');assert.equal(created.details.species,'Домашний кролик');assert.equal(created.details.toilet,'Приучен к лотку');assert.equal(created.details.medication,'По назначению');assert.equal(created.details.age_months,4);
cleanup();page.replaceChildren();
cleanup=AddPetPage(page,{...ctx,params:['99']});await pause();assert.equal(field('name').value,'Барсик');assert.equal(field('medication').value,'По назначению');set('medication','Не требуется');page.querySelector('.pet-editor').emit('submit');await pause();assert.equal(updated.details.medication,'Не требуется');
cleanup();page.replaceChildren();
cleanup=PetPage(page,{...ctx,params:['99']});await pause();assert(page.textContent.includes('Не требуется'));click('Редактировать анкету');assert.equal(goTo,'#/edit-pet/99');click('Приют');assert.equal(goTo,'#/user/2');
cleanup();page.replaceChildren();
cleanup=UserPage(page,{...ctx,params:['2']});await pause();assert(page.textContent.includes('Приют'),page.textContent);click('Барсик');assert.equal(goTo,'#/pet/99');assert(!page.textContent.includes('private@test'));
cleanup();page.replaceChildren();
cleanup=ProfilePage(page,{...ctx,logout:()=>{}});await pause();assert(field('organization_type'));assert(field('adoption_rules'));assert(field('public_adoption_process'));assert(field('public_contact'));click('Как видят другие');assert.equal(goTo,'#/user/2');click('Фотогалерея');assert(page.textContent.includes('1 из 8 фотографий'));
const galleryInput=page.nodes.find(n=>n['aria-label']==='Добавить фотографии приюта');assert(galleryInput);galleryInput.files=[{type:'image/png',size:200,name:'test.png'}];galleryInput.emit('change');await pause();assert.equal(photos.length,2);
const deletePhoto=page.nodes.find(n=>n['aria-label']==='Удалить фотографию 2');assert(deletePhoto);deletePhoto.emit('click');await pause();assert.equal(photos.length,1);
click('Мои питомцы (1)');click('Редактировать');assert.equal(goTo,'#/edit-pet/99');
cleanup();page.replaceChildren();
current=personAccount;
cleanup=ProfilePage(page,{...ctx,logout:()=>{}});await pause();
for(const name of ['occupation','interests','housing','time_alone','preferred_size','care_experience','private_notes','share_lifestyle'])assert(field(name),name);
set('preferred_type','Кошка');field('strict_type').checked=true;set('occupation','Студент');set('housing','Квартира');set('private_notes','Секрет');field('share_lifestyle').checked=true;page.querySelector('.profile-form').emit('submit');await pause();assert.equal(extra.strict_type,'yes');assert.equal(extra.share_lifestyle,'yes');assert.equal(extra.occupation,'Студент');assert.equal(extra.housing,'Квартира');assert.equal(extra.private_notes,'Секрет');
cleanup();page.replaceChildren();
cleanup=UserPage(page,{...ctx,params:['1']});await pause();assert(page.textContent.includes('Студент'));assert(page.textContent.includes('Квартира'));assert(!page.textContent.includes('Секрет'));assert(!page.textContent.includes('private2@test'));
cleanup();page.replaceChildren();
cleanup=RequestsPage(page,ctx);await pause();click('Приют');assert.equal(goTo,'#/user/2');click('Котик');assert.equal(goTo,'#/pet/1');
const requestAvatar=page.nodes.find(n=>n['aria-label']==='Открыть профиль Приют');assert(requestAvatar);requestAvatar.emit('click');assert.equal(goTo,'#/user/2');
cleanup();page.replaceChildren();
cleanup=ChatsPage(page,ctx);await pause();click('Приют');assert.equal(goTo,'#/user/2');click('Барсик');assert.equal(goTo,'#/pet/99');click('Открыть чат');assert.equal(goTo,'#/chat/1');
cleanup();page.replaceChildren();
cleanup=ChatPage(page,{...ctx,params:['1']});await pause();click('Приют');assert.equal(goTo,'#/user/2');click('Барсик');assert.equal(goTo,'#/pet/99');cleanup();
console.log('PASS: 42 extra pet fields, create/edit payloads, complete pet/user profiles, person visibility, clicking avatars/names and chat links (mock API, real JS)');
page.replaceChildren();
const {CATEGORIES}=await import('../frontend/js/app/categories.js');

assert.equal(CATEGORIES.length,19);
const sample=[
 {id:11,name:'Пончик',type:'rabbit',breed:'Карликовый',age:0,adoption_mode:'open',details:{age_months:4,sex:'male',size:'small',activity:'low',location:'Москва',children:'yes',vaccinated:'unknown'}},
 {id:12,name:'Кеша',type:'bird',breed:'Волнистый',age:2,adoption_mode:'strict',details:{sex:'male',location:'Казань',activity:'high'}},
 {id:13,name:'Сильва',type:'rabbit',breed:'Карликовый',age:2,adoption_mode:'strict',details:{sex:'female',location:'Москва',activity:'low',children:'no'}},
 {id:14,name:'Рик',type:'reptile',age:0,adoption_mode:'open',details:{age_months:0,location:'Москва'}},
];
assert.deepEqual(filterPets(sample,{...defaultFilters(),type:'rabbit',city:'Москва',age:'baby',sex:'male',children:'yes'}).map(x=>x.id),[11]);
assert.deepEqual(filterPets(sample,{...defaultFilters(),type:'bird',mode:'strict'}).map(x=>x.id),[12]);
assert.deepEqual(filterPets(sample,{...defaultFilters(),age:'unknown'}).map(x=>x.id),[14]);
assert.deepEqual(filterPets(sample,{...defaultFilters(),query:'карликовый москва',sort:'youngest'}).map(x=>x.id),[11,13]);
assert.deepEqual(filterPets(sample,{...defaultFilters(),vaccinated:'yes'}),[]);
api.feed=async()=>sample;
cleanup=FeedPage(page,ctx);await pause();
const control=key=>page.nodes.find(n=>n.dataset.filter===key);
const trigger=key=>control(key).querySelector('.filter-select-trigger');
const menu=key=>control(key).querySelector('.filter-select-menu');
const change=(key,value)=>{trigger(key).emit('click');assert(!menu(key).hidden,key);const option=menu(key).nodes.find(n=>n.dataset.value===value);assert(option,key+': '+value);option.emit('click');assert(menu(key).hidden);assert.equal(menu(key).nodes.find(n=>n.dataset.value===value)['aria-selected'],'true');};
trigger('city').emit('click');
assert.equal(menu('city').nodes.filter(n=>n.role==='option').length,3);
assert.equal(trigger('city')['aria-expanded'],'true');
trigger('city').emit('keydown',{key:'ArrowDown'});
trigger('city').emit('keydown',{key:'Enter'});await pause();
assert(menu('city').hidden);assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,1); // Казань
click('Сбросить');await pause();
trigger('city').emit('click');trigger('type').emit('click');assert(menu('city').hidden);
trigger('type').emit('keydown',{key:'Escape'});assert(menu('type').hidden);
trigger('city').emit('click');document.emit('pointerdown',{target:page});assert(menu('city').hidden);
trigger('city').emit('click');document.emit('focusin',{target:page});assert(menu('city').hidden);

change('type','rabbit');await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,1);assert(page.querySelector('.catalog-card').textContent.includes('Пончик'));
change('age','baby');await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,1);assert(page.textContent.includes('Пончик'));
click('Ещё фильтры');change('sex','female');await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,0);
click('Сбросить фильтры');await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,1);
change('mode','strict');await pause();assert.equal(page.nodes.filter(n=>n.classList.contains('catalog-card')).length,1);assert(page.querySelector('.catalog-card').textContent.includes('Кеша'));
click('Сбросить');await pause();cleanup();assert.equal(documentEvents.pointerdown.length,0);assert.equal(documentEvents.focusin.length,0);page.replaceChildren();
const {WelcomePage}=await import('../frontend/js/app/pages/welcome.js');
WelcomePage(page,ctx);assert(page.textContent.includes('Найдите друга.'));assert(page.nodes.find(n=>n.tagName==='img').src.endsWith('/assets/landing/together.jpg'));
click('Найти питомца');assert.equal(goTo,'#/auth/register');
click('Разместить анкету');assert.equal(goTo,'#/auth/register/shelter');
click('Войти');assert.equal(goTo,'#/auth/login');page.replaceChildren();
const {AuthPage}=await import('../frontend/js/app/pages/auth.js');
api.health=async()=>({demo:false});AuthPage(page,{...ctx,params:['register','shelter']});await pause();
assert.equal(button(page,'Я приют или хозяин')['aria-checked'],'true');page.replaceChildren();
console.log('PASS: custom dropdown click, keyboard, selected state, city facets, outside close, cleanup and welcome routes');
 // Real API adapter loads over the old 50 record limit and de-duplicates.
const urls=[];globalThis.fetch=async (url)=>{urls.push(url);const offset=Number(url.split('offset=')[1]);const rows=offset===0?Array.from({length:100},(_,i)=>({id:i+1})): [{id:101}];return {ok:true,text:async()=>JSON.stringify(rows)};};
const all=await realFeed();assert.equal(all.length,101);assert.equal(urls.length,2);
console.log('PASS: 19 categories, compound filters, no results/reset, paging over 100 items, shelter gallery upload/remove and public profiles');
// Cross-layer contracts: UI choices and fields must actually be supported by API.
const fs=await import('node:fs/promises');
const file=async path=>fs.readFile(new URL('../'+path,import.meta.url),'utf8');
const modelCategories=await file('backend/internal/model/categories.go');
const categoryIds=[...modelCategories.matchAll(/"([a-z_]+)"\s*:/g)].map(m=>m[1]).sort();
assert.deepEqual(CATEGORIES.map(c=>c.id).sort(),categoryIds);
const modelPet=await file('backend/internal/model/pet.go');
const modelKeys=new Set([...modelPet.matchAll(/json:"([a-z_]+)"/g)].map(m=>m[1]));
for(const field of petFields)assert(modelKeys.has(field.key),'Missing API field '+field.key);
const {publicShelter,shelterLifestyle}=await import('../frontend/js/app/form-schema.js');
const accountService=await file('backend/internal/service/account.go');
for(const field of [...publicShelter,...shelterLifestyle])assert(accountService.includes('"'+field.key+'"'),'Missing profile field '+field.key);
const seed=await file('backend/internal/seed/seed.go');
for(let i=1;i<=47;i++){const photo='assets/pets/demo'+String(i).padStart(2,'0')+'.jpg';assert(seed.includes(photo),'Missing seed '+photo);await fs.access(new URL('../frontend/'+photo,import.meta.url));}
for(let i=1;i<=4;i++){const photo='assets/shelter/demo'+String(i).padStart(2,'0')+'.jpg';assert(seed.includes(photo),'Missing seed '+photo);await fs.access(new URL('../frontend/'+photo,import.meta.url));}
console.log('PASS: frontend/backend schema contracts and 47 pet + 4 shelter photo files');
// Native agent API result: actual score UI, unknown values, comparison, shelter link,
// trace and explicit CTA. Simulate navigating away during the pending call.
page.replaceChildren();
const baseResult={
 answer:'Сравнил анкеты',provider:'openrouter',mode:'agent',model:'test-free',
 pets:[pets[0],pets[1]],comparison:true,confirmation_pet_id:1,
 compatibility:[{pet_id:1,score:75,coverage:50,factors:[{label:'Жильё',status:'match',reason:'Подходит квартира',weight:20},{label:'Опыт',status:'unknown',reason:'Нужно уточнить',weight:15}]},{pet_id:2,score:null,coverage:0,factors:[{label:'Опыт',status:'unknown',reason:'Не указан',weight:15}]}],
 tools:[{name:'get_recommendations',status:'ok',count:2},{name:'search_pets',status:'ok',count:2},{name:'compare_pets',status:'ok',count:2},{name:'prepare_adoption_request',status:'ok',count:1}],
 shelters:[{id:2,name:'Приют «Лапы»',role:'shelter',location:'Москва',details:{mission:'Помогаем животным'}}]
};
let resolveAgent,agentCalls=0,writeCalls=0,agentHistory=[];
api.aiChat=async history=>{agentCalls++;agentHistory=history;return new Promise(resolve=>{resolveAgent=resolve;});};
const originalApply=api.createAdoptionRequest;
api.createAdoptionRequest=async(...args)=>{writeCalls++;return originalApply(...args);};
globalThis.localStorage.getItem=()=>JSON.stringify({token:'testAI',user:personAccount});
cleanup=AssistantPage(page,ctx);await pause();
click('Подбери по моему профилю');
assert.equal(page.querySelector('.ai-chat-input').value,'Подбери по моему профилю');
assert.equal(agentCalls,0);
page.querySelector('.ai-chat-input').value='Сравни и подготовь заявку';page.querySelector('.ai-chat-form').emit('submit');await pause();
assert.equal(agentCalls,1);assert.equal(agentHistory.at(-1).role,'user');assert.equal(writeCalls,0);
cleanup();page.replaceChildren();cleanup=AssistantPage(page,ctx);
assert(page.querySelector('.ai-chat-input').disabled);
resolveAgent(baseResult);await pause();
assert.equal(page.nodes.filter(n=>n.classList.contains('ai-pet-card')).length,2);
assert(page.textContent.includes('75%'));assert(page.textContent.includes('Доступность данных: 50%'));assert(page.textContent.includes('Нет оценки'));
assert(page.textContent.includes('Сравнение анкет'));assert(page.textContent.includes('Действия агента'));assert(page.textContent.includes('Подбор по профилю и реакциям'));assert(page.textContent.includes('Приют «Лапы»'));assert.equal(writeCalls,0);
click('Открыть профиль');assert.equal(goTo,'#/user/2');
click('Подтвердить заявку');await pause();assert.equal(writeCalls,1);
shell.querySelector('.application-overlay')?.remove();cleanup();page.replaceChildren();
cleanup=AssistantPage(page,ctx);await pause();page.querySelector('.ai-chat-input').value='Покажи приют первого';page.querySelector('.ai-chat-form').emit('submit');await pause();
assert.deepEqual(agentHistory.at(-2).pet_ids,[1,2]);
resolveAgent({...baseResult,pets:[pets[0]],comparison:false,confirmation_pet_id:0});await pause();cleanup();page.replaceChildren();
console.log('PASS: agent score/coverage/unknown, comparison, tool trace, shelter link, prior IDs, confirmation-only write, pending route change');
// The feed itself is one recommendation deck; it never exposes an unranked mode.
const cards=()=>page.nodes.filter(n=>n.classList.contains('catalog-card'));
const shown=()=>cards()[0];
const deferred=()=>{let resolve,reject;const promise=new Promise((yes,no)=>{resolve=yes;reject=no;});return {promise,resolve,reject};};
const useAccount=token=>{globalThis.localStorage.getItem=()=>JSON.stringify({token,user:personAccount});};
const leaveFeed=()=>{cleanup();page.replaceChildren();shell.querySelector('.application-overlay')?.remove();};
const recSummary={mode:'profile',likes:2,skips:1,profile_signals:3,collaborative:false,message:'Подобрали по вашим условиям дома.'};
let recommendCalls=0,feedCalls=0,recordedSwipes=[];
api.feed=async()=>{feedCalls++;throw new Error('Unranked feed must not be used by the deck');};
api.recommendations=async filters=>{recommendCalls++;return recommendationResult(sample.slice().reverse(),recSummary,filters);};
api.swipe=async(id,isLike)=>{recordedSwipes.push({id,isLike});return {match_id:isLike?id:0,status:'new'};};
useAccount('single-feed-basics');cleanup=FeedPage(page,ctx);await pause();
assert.equal(recommendCalls,1);assert.equal(feedCalls,0);assert.equal(cards().length,1);
assert(shown().textContent.includes('Рик')); // First of the server-ranked list, not lowest id.
assert(!page.nodes.some(n=>n['aria-label']==='Лента: Для вас'||n['aria-label']==='Лента: Все питомцы'));
assert(!button(page,'По одной анкете'));assert(!button(page,'Все карточки'));assert(!control('sort'));
assert.equal(page.nodes.filter(n=>n.classList.contains('recommendation-insight')).length,1);
assert(!page.textContent.includes('57%'));assert(page.textContent.includes('Совместимость с детьми нужно уточнить'));
click('Мои предпочтения');assert.equal(goTo,'#/profile');
click('Что учтено');assert.equal(button(page,'Скрыть подробности')['aria-expanded'],'true');
assert(!page.querySelector('.recommendation-details').hidden);
change('type','rabbit');await pause();assert.equal(cards().length,1);assert(shown().textContent.includes('Сильва'));
assert.equal(recommendCalls,2);assert.equal(recordedSwipes.length,0); // Filters never record feedback.
change('age','baby');await pause();assert.equal(cards().length,1);assert(shown().textContent.includes('Пончик'));
leaveFeed();cleanup=FeedPage(page,ctx);await pause();
assert(shown().textContent.includes('Пончик')); // Filters survive visiting a profile.
assert.equal(menu('type').nodes.find(n=>n.dataset.value==='rabbit')['aria-selected'],'true');
leaveFeed();

// A dislike is one persisted action. No old next card flashes while ranking refreshes.
useAccount('single-feed-pending');recordedSwipes=[];recommendCalls=0;
const postGate=deferred(),rankGate=deferred();
api.recommendations=()=>{recommendCalls++;return recommendCalls===1?Promise.resolve(recommendationResult(sample.slice().reverse(),recSummary)):rankGate.promise;};
api.swipe=(id,isLike)=>{recordedSwipes.push({id,isLike});return postGate.promise;};
cleanup=FeedPage(page,ctx);await pause();
const pendingCard=shown(),skipButton=pendingCard.querySelector('.skip-btn'),likeButton=pendingCard.querySelector('.like-btn');
assert.equal(skipButton.textContent,'Не подходит');skipButton.emit('click');await pause();
assert.equal(shown().querySelector('.skip-btn').disabled,true);assert.equal(shown().querySelector('.like-btn').disabled,true);
for(const key of ['type','city','age','breed','sex'])assert.equal(trigger(key).disabled,true,'Filter must lock during POST: '+key);
assert.equal(field('query').disabled,true); // Native disabled controls prevent filter gestures during POST.
shown().querySelector('.like-btn').emit('click');shown().querySelector('.skip-btn').emit('click');likeButton.emit('click');skipButton.emit('click');await pause();assert.deepEqual(recordedSwipes,[{id:14,isLike:false}]);
postGate.resolve({match_id:0,status:'new'});await pause();
assert.equal(recommendCalls,2);assert.equal(cards().length,0); // Await fresh order, do not show old second id13.
rankGate.resolve(recommendationResult([sample[1],sample[2],sample[0],sample[3]],recSummary));await pause();
assert.equal(cards().length,1);assert(shown().textContent.includes('Кеша'));
for(const key of ['type','city','age'])assert.equal(trigger(key).disabled,false,'Filter restored after POST: '+key);
api.recommendations=async filters=>recommendationResult([sample[1],sample[2],sample[0]],recSummary,filters);
change('type','reptile');await pause();assert.equal(cards().length,0); // Server no longer lists the skipped pet.
click('Сбросить фильтры');await pause();assert(shown().textContent.includes('Кеша'));
// A like still creates the application and exposes the direct chat action.
api.recommendations=async()=>{recommendCalls++;return recommendationResult([sample[0],sample[2]],recSummary);};
api.swipe=async(id,isLike)=>{recordedSwipes.push({id,isLike});return {match_id:id,status:'new'};};
shown().querySelector('.like-btn').emit('click');await pause();
assert.deepEqual(recordedSwipes.at(-1),{id:12,isLike:true});assert(shown().textContent.includes('Пончик'));
const successDialog=shell.querySelector('.application-overlay');assert(successDialog);button(successDialog,'Перейти в чат').emit('click');assert.equal(goTo,'#/chat/12');
leaveFeed();

// A rejected mutation leaves the very same pet available, with an explicit error.
useAccount('single-feed-write-error');recordedSwipes=[];recommendCalls=0;
api.recommendations=async filters=>{recommendCalls++;return recommendationResult(sample.slice().reverse(),recSummary,filters);};
api.swipe=async(id,isLike)=>{recordedSwipes.push({id,isLike});throw new Error('Оценка не сохранена');};
cleanup=FeedPage(page,ctx);await pause();shown().querySelector('.skip-btn').emit('click');await pause();
assert.equal(cards().length,1);assert(shown().textContent.includes('Рик'));
assert(page.querySelector('.feed-action-error').textContent.includes('Оценка не сохранена'));
assert.equal(shown().querySelector('.skip-btn').disabled,false);assert.equal(shown().querySelector('.like-btn').disabled,false);
assert.equal(recommendCalls,1);assert.equal(recordedSwipes.length,1);
click('Обновить');await pause();assert.equal(cards().length,1);assert(shown().textContent.includes('Рик'));
assert(!page.querySelector('.feed-action-error'));assert.equal(recommendCalls,2);assert.equal(recordedSwipes.length,1);
leaveFeed();

// If the vote was saved but reranking fails, retry GET only, without replaying POST.
useAccount('single-feed-refresh-error');recordedSwipes=[];recommendCalls=0;
api.recommendations=async()=>{recommendCalls++;if(recommendCalls>1)throw new Error('Подбор временно недоступен');return recommendationResult(sample.slice().reverse(),recSummary);};
api.swipe=async(id,isLike)=>{recordedSwipes.push({id,isLike});return {match_id:0,status:'new'};};
cleanup=FeedPage(page,ctx);await pause();shown().querySelector('.skip-btn').emit('click');await pause();
assert.equal(cards().length,0);assert(button(page,'Повторить'));assert.equal(recordedSwipes.length,1);assert.equal(feedCalls,0);
api.recommendations=async()=>{recommendCalls++;return recommendationResult([sample[1],sample[2],sample[0],sample[3]],recSummary);};
click('Повторить');await pause();assert.equal(cards().length,1);assert(shown().textContent.includes('Кеша'));
assert.equal(recordedSwipes.length,1);assert.equal(recommendCalls,3);
leaveFeed();

// Late ranking responses after unmount never append stale cards to a new route.
useAccount('single-feed-unmounted');const lateRank=deferred();
api.recommendations=()=>lateRank.promise;
cleanup=FeedPage(page,ctx);await pause();leaveFeed();
lateRank.resolve(recommendationResult(sample));await pause();assert.equal(page.children.length,0);
assert.equal(documentEvents.pointerdown.length,0);assert.equal(documentEvents.focusin.length,0);

// Leaving and returning during a vote waits for that vote instead of submitting twice.
useAccount('single-feed-return-pending');recordedSwipes=[];recommendCalls=0;
const navigatingVote=deferred();
api.swipe=(id,isLike)=>{recordedSwipes.push({id,isLike});return navigatingVote.promise;};
api.recommendations=async()=>{recommendCalls++;return recommendationResult(recommendCalls===1?sample.slice().reverse():[sample[1],sample[0],sample[3]],recSummary);};
cleanup=FeedPage(page,ctx);await pause();shown().querySelector('.skip-btn').emit('click');await pause();
leaveFeed();cleanup=FeedPage(page,ctx);await pause();
assert.equal(recordedSwipes.length,1);assert(cards().length===0||shown().querySelector('.like-btn').disabled);
navigatingVote.resolve({match_id:0,status:'new'});await pause();await pause();
assert.equal(cards().length,1);assert(shown().textContent.includes('Кеша'));assert.equal(recordedSwipes.length,1);
leaveFeed();

// A failed initial load stays an error after a filter change, and never falls back.
useAccount('single-feed-initial-error');api.recommendations=async()=>{throw new Error('Временная ошибка подбора');};
cleanup=FeedPage(page,ctx);await pause();assert.equal(cards().length,0);assert(button(page,'Повторить'));
change('type','rabbit');await pause();assert(page.textContent.includes('Временная ошибка подбора'));assert(button(page,'Повторить'));assert.equal(feedCalls,0);
leaveFeed();
// A different account starts without the preceding account's category/age filters.
useAccount('single-feed-new-account');api.recommendations=async()=>recommendationResult(sample);
cleanup=FeedPage(page,ctx);await pause();assert.equal(cards().length,1);assert(shown().textContent.includes('Пончик'));
assert.equal(menu('type').nodes.find(n=>n.dataset.value==='')['aria-selected'],'true');
click('Заполнить профиль');assert.equal(goTo,'#/profile');leaveFeed();
console.log('PASS: unified single-card recommendations, profile-first server order, filters, likes/dislikes, blocking duplicate votes, fresh next-card ordering, failed-write recovery, GET-only retry, unmount/reentry guards and account isolation');
// Ignore superseded responses, even if the server responds out of order.
useAccount('filter-race');
const older = deferred(), newer = deferred();
api.recommendations=filters=>filters.type==='bird'?older.promise:filters.type==='rabbit'?newer.promise:Promise.resolve(recommendationResult(sample));
cleanup=FeedPage(page,ctx);await pause();
change('type','bird');change('type','rabbit');
newer.resolve(recommendationResult([sample[2]]));await pause();
older.resolve(recommendationResult([sample[1]]));await pause();
assert(shown().textContent.includes('Сильва'));leaveFeed();

// Single-card endpoint, active filters only. A large catalog never triggers extra downloads.
const recUrls=[];
globalThis.fetch=async (url,options)=>{
 recUrls.push({url,options});
 return {ok:true,text:async()=>JSON.stringify({items:[{id:2}],total:101,summary:recSummary,method:'adaptive-hybrid-v2'})};
};
const next=await realRecommendations({type:'cat',city:'Москва',query:'Мия & Я',sort:'recommended',age:''},2);
assert.equal(next.items.length,1);assert.equal(recUrls.length,1);assert.equal(next.summary.mode,'profile');
const path=new URL(recUrls[0].url,'http://localhost');
assert.equal(path.pathname,'/api/recommendations/next');
assert.deepEqual(Object.fromEntries(path.searchParams),{type:'cat',city:'Москва',query:'Мия & Я',restore:'2'});
await api.savePet(2);await api.favorites();await api.removeSavedPet(2);
await api.feedEvent('reason',2,'age');await api.feedEvent('reset');
assert.deepEqual(recUrls.slice(1).map(x=>[x.options.method,x.url]),[
 ['PUT','/api/favorites/2'],['GET','/api/favorites'],['DELETE','/api/favorites/2'],
 ['POST','/api/recommendations/event'],['POST','/api/recommendations/event']]);
assert.deepEqual(JSON.parse(recUrls[4].options.body),{kind:'reason',pet_id:2,reason:'age'});
assert.deepEqual(JSON.parse(recUrls[5].options.body),{kind:'reset'});
for(const body of [{items:[],total:'101'},{items:[],total:1},{items:[{id:1},{id:2}],total:2},{items:[{}],total:1},{items:null}]) {
 globalThis.fetch=async()=>({ok:true,text:async()=>JSON.stringify(body)});
 await assert.rejects(realRecommendations,/Некорректный ответ/);
}
console.log('PASS: late filters, single-card request, saved pets, private events, response validation');

// A session starts at revision zero. The server owns the history. Check
// optimistic concurrency, no automatic retry, and isolation on account changes.
useAccount('assistant-v5');
let revision=0,turns=[],calls=0;
api.aiSession=async()=>({revision,turns:turns.slice(),saved_ids:[],applied_ids:[]});
const sourceResult={
 answer:'Рекомендации по уходу',provider:'catalog',engine:'Справочник PetMatch',
 sources:[{title:'Памятка',url:'https://example.org/cat'},{title:'bad',url:'javascript:alert(123)'}],
 tools:[{name:'search_guides',status:'ok'}]
};
api.aiChat=async(messages,version)=>{
 calls++;
 assert.equal(messages.length,1);
 assert.equal(messages[0].role,'user');
 assert.equal(version,revision);
 const result={...sourceResult,revision:++revision};
 turns.push({text:messages[0].content,result});
 return result;
};
const submitMessage=text=>{
 page.querySelector('.ai-chat-input').value=text;
 page.querySelector('.ai-chat-form').emit('submit');
};
page.replaceChildren();
cleanup=AssistantPage(page,ctx);await pause();
submitMessage('Дом для кошки');
submitMessage('Повтор');
await pause();
assert.equal(calls,1);assert.equal(revision,1);
const links=page.querySelector('.ai-sources').nodes.filter(n=>n.tagName==='a');
assert.equal(links.length,1);assert.equal(links[0].href,'https://example.org/cat');
assert.match(links[0].rel,/noopener/);
assert.match(page.textContent,/Поиск в справочнике/);
api.aiChat=async(messages,version)=>{
 calls++;
 assert.equal(version,1);
 turns.push({text:'Вопрос из другой вкладки',result:{...sourceResult,revision:++revision}});
 throw Object.assign(new Error('stale'),{status:409});
};
submitMessage('Оставь в черновике');await pause();
assert.equal(calls,2);assert.equal(revision,2);
assert.match(page.textContent,/Вопрос из другой вкладки/);
assert.equal(page.querySelector('.ai-chat-input').value,'Оставь в черновике');
api.clearAiSession=async version=>{
 assert.equal(version,2);
 turns=[];return {revision:++revision};
};
click('Новый диалог');click('Отмена');assert.equal(revision,2);
click('Новый диалог');click('Начать заново');await pause();
assert.equal(revision,3);assert.equal(page.querySelector('.ai-chat-input').value,'');
assert(page.querySelector('.ai-start'));
const pendingAnswer=deferred();
api.aiChat=()=>pendingAnswer.promise;
submitMessage('Задержанный ответ');cleanup();page.replaceChildren();
useAccount('assistant-v5-other');
cleanup=AssistantPage(page,ctx);await pause();
pendingAnswer.resolve({...sourceResult,revision:4});await pause();
assert(page.querySelector('.ai-start'));assert.equal(page.querySelector('.ai-sources'),undefined);
cleanup();page.replaceChildren();
console.log('PASS: v5 AI revision zero, double send, verified URLs, tab conflict, preserved draft, confirmed reset and account change');
process.exit(0);
