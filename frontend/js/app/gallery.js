import {h,icon,toast} from './ui.js';
import {api,photoUrl} from './api.js';
// Each gallery tile opens the original photo. Removal is a separate button.
export function galleryGrid(photos,{onOpen,onRemove}={}){
 return h('div',{class:'shelter-gallery-grid'},...photos.map((p,i)=>h('article',{class:'gallery-tile'},
  h('button',{class:'gallery-image-button',type:'button','aria-label':'Открыть фотографию '+(i+1),onclick:()=>onOpen?.(p)},h('img',{src:photoUrl(p.url),alt:'Фотография приюта '+(i+1),loading:'lazy'})),
  onRemove&&h('button',{class:'gallery-remove',type:'button',onclick:()=>onRemove(p),'aria-label':'Удалить фотографию '+(i+1)},icon('x',17)))));
}
export function photoViewer(photo){
 const close=()=>overlay.remove();
 const overlay=h('div',{class:'application-overlay gallery-overlay',onclick:e=>{if(e.target===overlay)close();}},
  h('section',{role:'dialog','aria-modal':'true','aria-label':'Фотография приюта',class:'gallery-viewer'},
   h('button',{class:'gallery-close','aria-label':'Закрыть фотографию',onclick:close},icon('x',22)),
   h('img',{src:photoUrl(photo.url),alt:'Фотография приюта'})));
 document.getElementById('app').append(overlay);overlay.querySelector('button')?.focus();return close;
}
export function galleryEditor(initial,onOpen){
 let photos=[...initial],busy=false;
 const list=h('div',{class:'gallery-editor-list'}),status=h('p',{class:'muted'});
 const file=h('input',{type:'file',multiple:true,accept:'image/jpeg,image/png,image/webp',hidden:true,'aria-label':'Добавить фотографии приюта'});
 const upload=h('button',{class:'btn btn-primary',type:'button',onclick:()=>file.click()},icon('camera',18),'Добавить фото');
 const panel=h('section',{class:'surface form-section gallery-editor'},h('div',{class:'gallery-editor-head'},h('div',null,h('h2',null,'Фотогалерея приюта'),status),upload),h('p',{class:'form-section-desc'},'До 8 фотографий JPEG, PNG или WebP, до 5 МБ каждая. Галерея видна посетителям профиля.'),file,list);
 function draw(){
  status.textContent=photos.length+' из 8 фотографий';
  upload.disabled=busy||photos.length>=8;
  list.replaceChildren(photos.length?galleryGrid(photos,{onOpen,onRemove:remove}):h('div',{class:'empty-profile-pets'},'Добавьте фотографии помещений, команды и питомцев.'));
 }
 async function remove(p){
  if(busy)return;busy=true;draw();
  try{await api.removeGalleryPhoto(p.id);photos=photos.filter(x=>x.id!==p.id);toast('Фотография удалена из галереи','success');}
  catch(e){toast(e.message,'error');}finally{busy=false;draw();}
 }
 file.addEventListener('change',async()=>{
  if(busy)return;const files=[...file.files];file.value='';
  if(!files.length)return;
  if(files.length+photos.length>8){toast('Максимум 8 фотографий','error');return;}
  if(files.some(f=>!/^image\/(jpeg|png|webp)$/.test(f.type)||f.size>5*1024*1024)){toast('Выберите JPEG, PNG или WebP до 5 МБ','error');return;}
  busy=true;draw();let uploaded=0;
  try{for(const f of files){photos.push(await api.uploadGalleryPhoto(f));uploaded++;}toast('Фотографии добавлены','success');}
  catch(e){toast((uploaded?'Некоторые фотографии добавлены. ':'')+e.message,'error');}finally{busy=false;draw();}
 });
 draw();return panel;
}
