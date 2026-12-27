import {h,icon,toast,petPhoto,emptyState} from '../ui.js';
import {api,session,photoUrl} from '../api.js';
import {CATEGORY_OPTIONS} from '../categories.js';
import {petSections,petFields} from '../form-schema.js';
export const inputField=(name,label,opts={})=>h('label',{class:'field'},h('span',null,label),h('input',{name,type:'text',maxLength:500,...opts}));
export const selectField=(name,label,values,current='')=>h('label',{class:'field'},h('span',null,label),h('select',{name},...values.map(([value,text])=>h('option',{value,selected:value===current},text))));
export const area=(name,label,placeholder='',value='',maxLength=500)=>h('label',{class:'field'},h('span',null,label),h('textarea',{name,rows:3,maxLength,placeholder,value}));
export function schemaField(field,values={}){
 const {key,label,type,options,placeholder}=field, value=values[key]??'';
 if(type==='select'){
  const opts=[['','Не указано'],...options];
  if(value&&!opts.some(([k])=>k===value))opts.push([value,value]);
  return selectField(key,label,opts,value);
 }
 return type==='area'?area(key,label,placeholder,value):inputField(key,label,{value,placeholder});
}
export const sections=(title,desc,...fields)=>h('section',{class:'form-section surface'},h('h2',null,title),desc&&h('p',{class:'form-section-desc'},desc),h('div',{class:'form-grid'},...fields));
export function AddPetPage(container,{go,params=[]}){
 const editId=Number(params[0]||0);
 let files=[],urls=[],alive=true,busy=false;
 const page=h('section',{class:'page editor-page'},h('p',{class:'muted'},'Загрузка анкеты…'));
 container.append(h('header',{class:'topbar'},h('h1',{class:'topbar-title'},editId?'Редактирование анкеты':'Новая анкета'),h('button',{class:'btn btn-soft',onclick:()=>go(editId?'#/pet/'+editId:'#/profile')},'Отмена')),page);
 async function load(){
  try{
   const p=editId?await api.pet(editId):{details:{},photos:[]};
   if(!alive)return;
   if(editId&&p.owner_id!==session.user?.id){page.replaceChildren(emptyState({title:'Анкета не ваша',actions:[h('button',{class:'btn btn-primary',onclick:()=>go('#/pet/'+editId)},'Посмотреть анкету')]}));return;}
   draw(p);
  }catch(e){if(alive)page.replaceChildren(emptyState({title:'Не удалось загрузить анкету',text:e.message,actions:[h('button',{class:'btn btn-soft',onclick:load},'Повторить')]}));}
 }
 function draw(p){
  const existing=p.photos||[],d=p.details||{};
  const fileInput=h('input',{type:'file',multiple:true,accept:'image/jpeg,image/png,image/webp',hidden:true});
  const photos=h('div',{class:'upload-previews'});
  const drop=h('button',{type:'button',class:'drop upload-drop',onclick:()=>fileInput.click()},icon('camera',32),h('strong',null,'Добавить фотографии'),h('small',null,'До 5 фотографий · JPEG, PNG, WebP · до 5 МБ'));
  const errors=h('p',{class:'form-error',role:'alert'});
  const submit=h('button',{class:'btn btn-primary btn-lg',type:'submit'},editId?'Сохранить изменения':'Опубликовать анкету');
  fileInput.addEventListener('change',()=>{
   const selected=[...fileInput.files];
   if(selected.some(f=>!/^image\/(jpeg|png|webp)$/.test(f.type)||f.size>5*1024*1024)){toast('Выберите изображения до 5 МБ','error');return;}
   if(existing.length+files.length+selected.length>5){toast('Максимум 5 фотографий','error');return;}
   files.push(...selected);fileInput.value='';drawPhotos();
  });
  function drawPhotos(){
   urls.forEach(URL.revokeObjectURL);urls=files.map(f=>URL.createObjectURL(f));
   photos.replaceChildren(...existing.map((url,i)=>h('div',{class:'preview-tile'},petPhoto(photoUrl(url),'existing-preview'),i===0&&h('span',{class:'photo-badge'},'Обложка'))),
    ...urls.map((url,i)=>h('div',{class:'preview-tile'},h('img',{src:url,alt:'Новое фото '+(i+1)}),h('button',{type:'button',class:'remove-photo',onclick:()=>{files.splice(i,1);drawPhotos();},'aria-label':'Удалить новое фото'},icon('x',17)))));
   drop.disabled=existing.length+files.length>=5;
  }
  drawPhotos();
  const modeOption=(v,title,desc)=>h('label',{class:'mode-option'},h('input',{type:'radio',name:'adoption_mode',value:v,checked:(p.adoption_mode||'open')===v}),h('div',null,h('strong',null,title),h('p',null,desc)));
  const form=h('form',{class:'pet-editor',onsubmit:save},
   sections('Фотографии','Первое фото станет обложкой.',h('div',{class:'span-all'},drop,fileInput,photos)),
   sections('Основная информация','Обязательные поля отмечены звёздочкой.',
    inputField('name','Кличка *',{required:true,maxLength:50,placeholder:'Например, Бруно',value:p.name||''}),
    selectField('type','Категория *',CATEGORY_OPTIONS,p.type||'dog'),
    inputField('breed','Порода / разновидность',{maxLength:60,value:p.breed||''}),
    inputField('age','Возраст, полных лет *',{type:'number',min:0,max:150,value:p.age??1,required:true}),
    inputField('age_months','Дополнительно, месяцев *',{type:'number',min:0,max:11,value:d.age_months??0,required:true}),
    h('div',{class:'span-all'},area('description','Описание питомца','Расскажите о его характере, любимых занятиях и будущем доме.',p.description||'',1000))),
   ...petSections.map(s=>sections(s.title,null,...s.fields.map(f=>schemaField(f,d)))),
   sections('Режим пристройства','Режим применяется к новым заявкам.',
     h('div',{class:'mode-options span-all'},modeOption('open','Обычный режим','Лайк или заявка сразу открывает чат.'),modeOption('strict','Защищённый режим','Сначала подтверждаете заявку, затем открывается чат.'))),
   h('div',{class:'editor-footer'},errors,submit));
  const nav=h('div',{class:'editor-section-nav','aria-label':'Разделы анкеты'},...Array.from(form.children).filter(el=>el.classList.contains('form-section')).map(el=>h('button',{class:'filter-pill',type:'button',onclick:()=>el.scrollIntoView({block:'start',behavior:'smooth'})},el.querySelector('h2').textContent)));
  page.replaceChildren(h('div',{class:'section-intro'},h('h2',null,editId?p.name:'Расскажите о питомце'),h('p',null,'Подробная анкета помогает будущим хозяевам выбрать подходящего друга. Неизвестные сведения можно оставить пустыми.')),nav,form);
  async function save(e){
   e.preventDefault();if(busy)return;busy=true;submit.disabled=true;submit.textContent='Сохраняем…';errors.textContent='';
   const f=new FormData(form),value=k=>String(f.get(k)||'').trim();
   const details=Object.fromEntries(petFields.map(({key})=>[key,value(key)]));details.age_months=Number(value('age_months'));
   const payload={name:value('name'),type:value('type'),breed:value('breed'),age:Number(value('age')),description:value('description'),adoption_mode:value('adoption_mode'),details};
   try{
    const pet=editId?await api.updatePet(editId,payload):await api.createPet(payload);
    let failed=0;for(const file of files){try{await api.uploadPhoto(pet.id,file);}catch{failed++;}}
    toast(failed?'Анкета сохранена, но не все фото загрузились.':'Анкета сохранена!',failed?'error':'success');
    if(alive)go('#/pet/'+pet.id);
   }catch(err){if(alive)errors.textContent=err.message;}finally{busy=false;submit.disabled=false;submit.textContent=editId?'Сохранить изменения':'Опубликовать анкету';}
  }
 }
 load();return()=>{alive=false;urls.forEach(URL.revokeObjectURL);};
}
