import {h,icon,toast,petPhoto,roleLabel,emptyState,accountAvatar} from '../ui.js';
import {api,session,photoUrl} from '../api.js';
import {interestPanel} from '../recommendation-ui.js';
import {petMeta} from '../pet-details.js';
import {inputField,area,schemaField,sections} from './add.js';
import {galleryEditor,photoViewer} from '../gallery.js';
import {publicCommon,shelterIdentity,shelterAdoption,shelterSupport,lifestyleCommon,preferenceFields,shelterLifestyle} from '../form-schema.js';
export function ProfilePage(container,{go,logout}){
 let alive=true,activePanel="details",closePhoto=null;
 const page=h('section',{class:'page profile-page'},h('p',{class:'muted'},'Загрузка профиля…'));
 container.append(h('header',{class:'topbar'},h('h1',{class:'topbar-title'},'Мой профиль'),h('button',{class:'btn btn-soft',onclick:logout},icon('logout',18),'Выйти')),page);
 async function load(){try{
  const [me,details,pets,requests,matches]=await Promise.all([api.me(),api.profileDetails(),api.myPets(),api.adoptionRequests(),api.matches()]);
  const gallery=me.role==="shelter"?await api.userPhotos(me.id):[];
  if(!alive)return;session.save(session.token,me);draw(me,details||{},pets,requests,matches,gallery);
 }catch(e){if(alive)page.replaceChildren(emptyState({title:'Не удалось загрузить профиль',text:e.message,actions:[h('button',{class:'btn btn-primary',onclick:load},'Повторить')]}));}}
 function draw(me,d,pets,requests,matches,gallery){
  const shelter=me.role==='shelter';
  const base=sections('Основная информация','Имя, город, описание и фотографию смогут увидеть другие пользователи.',
   inputField('display_name',shelter?'Название приюта или имя *':'Имя *',{required:true,maxLength:60,value:me.display_name}),
   inputField('location','Город',{maxLength:80,value:me.location||''}),
   h('label',{class:'field'},h('span',null,'Email (только для вас)'),h('input',{value:me.email||'',disabled:true})),
   area('bio','О себе или приюте','Расскажите о себе',me.bio||''));
  const publicFields=shelter?[
   sections('О приюте','Эти поля будут видны посетителям профиля.',...shelterIdentity.map(f=>schemaField(f,d))),
   sections('Знакомство и пристройство','Публичная информация о процедуре передачи животных.',...shelterAdoption.map(f=>schemaField(f,d))),
   sections('Помощь и контакты','Указывайте только публичные рабочие контакты организации.',...shelterSupport.map(f=>schemaField(f,d))),
  ]:[sections('Публичная анкета','Эти необязательные сведения будут видны в вашем профиле.',...publicCommon.map(f=>schemaField(f,d)))];
  const living=sections(shelter?'Информация для пристройства':'Образ жизни и опыт','По умолчанию эти сведения видны только вам. Можно разрешить их показ ниже.',...(shelter?shelterLifestyle:lifestyleCommon).map(f=>schemaField(f,d)));
  const preferences=!shelter&&sections('Какого питомца ищу','Лента автоматически учитывает сохранённые пожелания и условия вашего дома. Для подбора не нужно открывать эти сведения другим пользователям.',...preferenceFields.map(f=>schemaField(f,d)),
   h('label',{class:'visibility-toggle span-all'},h('input',{type:'checkbox',name:'strict_type',value:'yes',checked:d.strict_type==='yes'}),
     h('div',null,h('strong',null,'Показывать только выбранный вид'),h('p',null,'Сначала выберите вид питомца выше. Без этой отметки в ленте иногда встречаются и другие виды.'))));
  const visibility=sections('Видимость анкеты',null,h('label',{class:'visibility-toggle span-all'},h('input',{type:'checkbox',name:'share_lifestyle',value:'yes',checked:d.share_lifestyle==='yes'}),h('div',null,h('strong',null,'Показывать заполненные сведения об условиях и предпочтениях'),h('p',null,'Разрешаю другим пользователям видеть заполненные поля образа жизни / пристройства. Email и личные заметки не публикуются.'))),h('div',{class:'span-all'},area('private_notes','Личные заметки (только для вас)','Например, вопросы для будущего знакомства',d.private_notes||'')));
  const err=h('p',{class:'form-error',role:'alert'});
  const save=h('button',{class:'btn btn-primary btn-lg',type:'submit'},'Сохранить профиль');
  const form=h('form',{class:'profile-form',onsubmit:async e=>{
   e.preventDefault();save.disabled=true;err.textContent='';
   const f=new FormData(form),v=k=>String(f.get(k)||'').trim();const extra={};for(const [k,value] of f.entries()){if(!['display_name','location','bio'].includes(k))extra[k]=String(value).trim();}extra.share_lifestyle=f.has('share_lifestyle')?'yes':'no';
   if(!shelter){
    const typeChosen=extra.preferred_type && extra.preferred_type!=='Не определился';
    if(f.has('strict_type')&&!typeChosen){
     err.textContent='Чтобы ограничить ленту, выберите вид питомца в разделе «Какого питомца ищу».';
     save.disabled=false;
     return;
    }
    extra.strict_type=f.has('strict_type')?'yes':'no';
   }
   try{const updated=await api.updateMe({display_name:v('display_name'),location:v('location'),bio:v('bio')});await api.updateProfileDetails(extra);session.save(session.token,updated);globalThis.window?.dispatchEvent(new Event('pm:profile-updated'));toast('Профиль сохранён','success');await load();}
   catch(e){err.textContent=e.message;}finally{save.disabled=false;}
  }},interestPanel(),base,...publicFields,living,preferences,visibility,h('div',{class:'editor-footer'},err,save));
  const stats=h('div',{class:'profile-stats'},
   h('button',{class:'surface profile-stat',onclick:()=>go('#/requests')},h('strong',null,requests.length),h('span',null,'Заявок')),
   h('button',{class:'surface profile-stat',onclick:()=>go('#/chats')},h('strong',null,matches.length),h('span',null,'Диалогов')),
   h('button',{class:'surface profile-stat',onclick:()=>switchPanel('pets')},h('strong',null,pets.length),h('span',null,'Мои анкеты питомцев')));
  const manage=h('div',{class:'owned-grid'},...pets.map(p=>{
   const mode=h('select',{class:'status-select','aria-label':'Режим для '+p.name},h('option',{value:'open',selected:p.adoption_mode==='open'},'Обычный'),h('option',{value:'strict',selected:p.adoption_mode==='strict'},'Защищённый'));
   mode.addEventListener('change',async()=>{mode.disabled=true;try{await api.petMode(p.id,mode.value);p.adoption_mode=mode.value;toast('Режим изменён для новых заявок','success');}catch(e){mode.value=p.adoption_mode;toast(e.message,'error');}finally{mode.disabled=false;}});
   return h('article',{class:'surface owned-card'},h('button',{class:'owned-photo-button',onclick:()=>go('#/pet/'+p.id),'aria-label':'Открыть анкету '+p.name},petPhoto(photoUrl(p.photos?.[0]),'owned-photo')),h('div',{class:'owned-body'},h('button',{class:'text-link pet-name',onclick:()=>go('#/pet/'+p.id)},p.name),h('p',{class:'muted'},petMeta(p)),h('p',{class:'muted'},p.status==='available'?'Ищет дом':'Пристроен'),h('label',{class:'field'},h('span',null,'Режим новых заявок'),mode),h('button',{class:'btn btn-soft',onclick:()=>go('#/edit-pet/'+p.id)},'Редактировать')));
  }));
  const avatarControl=h('input',{type:'file',accept:'image/jpeg,image/png,image/webp',hidden:true,'aria-label':'Загрузить аватар'});
  const avatarBox=h('button',{class:'avatar-link',type:'button',onclick:()=>go('#/user/'+me.id),'aria-label':'Открыть мой публичный профиль'},accountAvatar(photoUrl(me.avatar_url),me.display_name,'profile-avatar'));
  const changeAvatar=h('button',{type:'button',class:'btn btn-soft btn-sm',onclick:()=>avatarControl.click()},icon('camera',16),'Изменить фото');
  avatarControl.addEventListener('change',async()=>{
   const file=avatarControl.files?.[0];if(!file)return;
   if(!/^image\/(jpeg|png|webp)$/.test(file.type)||file.size>5*1024*1024){toast('Выберите JPEG, PNG или WebP до 5 МБ','error');return;}
   changeAvatar.disabled=true;
   try{const result=await api.uploadAvatar(file);me.avatar_url=result.avatar_url;session.save(session.token,me);globalThis.window?.dispatchEvent(new Event('pm:profile-updated'));avatarBox.replaceChildren(accountAvatar(photoUrl(me.avatar_url),me.display_name,'profile-avatar'));toast('Фото обновлено','success');}
   catch(e){toast(e.message,'error');}finally{changeAvatar.disabled=false;avatarControl.value='';}
  });
  const petPanel=h('section',{class:'profile-panel'},
    h('div',{class:'section-head profile-pets-head'},h('h2',null,'Мои анкеты питомцев'),h('button',{class:'btn btn-primary',onclick:()=>go('#/add')},icon('plus',18),'Добавить')),
    pets.length?manage:emptyState({title:'Анкет пока нет',text:'Если хотите найти дом питомцу, опубликуйте его анкету.',actions:[h('button',{class:'btn btn-soft',onclick:()=>go('#/add')},'Создать анкету')]}));
  const galleryPanel=shelter?galleryEditor(gallery,p=>{closePhoto?.();closePhoto=photoViewer(p);}):null;
  const buttons=h('div',{class:'filter-pills profile-panels','aria-label':'Разделы профиля'});
  function switchPanel(next){
   activePanel=next;form.hidden=next!=='details';petPanel.hidden=next!=='pets';if(galleryPanel)galleryPanel.hidden=next!=='gallery';
   buttons.replaceChildren(...[['details',shelter?'Анкета приюта':'Моя анкета'],['pets','Мои питомцы ('+pets.length+')'],...(shelter?[['gallery','Фотогалерея']]:[])].map(([key,label])=>h('button',{class:'filter-pill'+(next===key?' active':''),'aria-pressed':String(next===key),onclick:()=>switchPanel(key)},label)));
  }
  switchPanel(activePanel);
  page.replaceChildren(h('div',{class:'profile-hero surface'},avatarBox,h('div',{class:'profile-identity'},h('h2',null,h('button',{class:'text-link',onclick:()=>go('#/user/'+me.id)},me.display_name)),h('p',null,roleLabel(me.role)),me.location&&h('p',{class:'pet-owner-line'},icon('pin',16),me.location)),h('div',{class:'profile-hero-actions'},avatarControl,changeAvatar,h('button',{class:'btn btn-outline btn-sm',onclick:()=>go('#/user/'+me.id)},'Как видят другие'))),stats,buttons,form,petPanel,...(galleryPanel?[galleryPanel]:[]));
 }
 load();return()=>{alive=false;closePhoto?.();};
}
