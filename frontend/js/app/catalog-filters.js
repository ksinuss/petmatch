import {category,typeLabel} from './categories.js';
export const defaultFilters=()=>({query:'',type:'',breed:'',city:'',age:'',sex:'',size:'',activity:'',mode:'',vaccinated:'',sterilized:'',children:'',cats:'',dogs:'',sort:'recommended'});
const norm=value=>String(value??'').trim().toLocaleLowerCase('ru').replaceAll('ё','е');
export const ageMonths=p=>Number(p.age||0)*12+Number(p.details?.age_months||0);
const ages={baby:[1,5],young:[6,11],adult:[12,47],mature:[48,95],senior:[96,Infinity]};
const matchesValue=(value,selected)=>!selected||(selected==='unknown'?(!value||value==='unknown'):value===selected);
export function filterPets(pets,f){
 const words=norm(f.query).split(/\s+/).filter(Boolean);
 const result=pets.filter(p=>{
  const d=p.details||{};
  if(f.type&&p.type!==f.type||f.breed&&norm(p.breed)!==norm(f.breed)||f.city&&norm(d.location)!==norm(f.city)||f.mode&&p.adoption_mode!==f.mode)return false;
  const age=ageMonths(p);
  if(f.age==='unknown'&&age!==0)return false;
  if(ages[f.age]&&(age<ages[f.age][0]||age>ages[f.age][1]))return false;
  for(const key of ['sex','size','activity','vaccinated','sterilized','children','cats','dogs'])if(!matchesValue(d[key],f[key]))return false;
  if(words.length){
   const searchable=norm([p.name,p.breed,d.species,d.location,p.owner_name,p.description,typeLabel(p.type),category(p.type)?.plural].join(' '));
   if(words.some(word=>!searchable.includes(word)))return false;
  }
  return true;
 });
 const ageSort=(a,b,direction)=>{const x=ageMonths(a),y=ageMonths(b);if(!x&&!y)return 0;if(!x)return 1;if(!y)return -1;return direction*(x-y);};
 if(f.sort==='youngest')result.sort((a,b)=>ageSort(a,b,1));
 else if(f.sort==='oldest')result.sort((a,b)=>ageSort(a,b,-1));
 else if(f.sort==='newest')result.sort((a,b)=>b.id-a.id);
 else if(f.sort==='name')result.sort((a,b)=>a.name.localeCompare(b.name,'ru'));
 return result;
}
export function facets(pets,filters){
 const uniq=values=>[...new Map(values.filter(v=>String(v||'').trim()).map(v=>[norm(v),String(v).trim()])).values()].sort((a,b)=>a.localeCompare(b,'ru'));
 const typePets=pets.filter(p=>!filters.type||p.type===filters.type);
 return {breeds:uniq(typePets.map(p=>p.breed)),cities:uniq(typePets.map(p=>p.details?.location))};
}
export function activeCount(f){return Object.entries(f).filter(([k,v])=>k!=='sort'&&String(v).trim()).length;}
