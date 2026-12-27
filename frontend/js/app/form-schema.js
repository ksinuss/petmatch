import {CATEGORY_LABELS} from "./categories.js";
// One schema is used for the pet editor and pet profile; labels match the API JSON.
const choices=(...items)=>items.map(x=>typeof x==='string'?[x,x]:x);
const unknown=[['yes','Да'],['no','Нет'],['unknown','Неизвестно']];
const f=(key,label,type='text',options=null,placeholder='')=>({key,label,type,options,placeholder});
export const petSections=[
 {title:'Внешность и происхождение',fields:[
  f('sex','Пол','select',choices(['male','Мальчик'],['female','Девочка'])),
  f('size','Размер','select',choices(['small','Небольшой'],['medium','Средний'],['large','Крупный'])),
  f('species','Вид / разновидность','text',null,'Например, волнистый попугай или декоративная крыса'),f('weight','Вес, кг','text',null,'Например, 8,5'),f('color','Окрас'),f('coat','Тип шерсти','select',choices('Короткая','Длинная','Средняя','Без шерсти','Другая')),
  f('origin','Откуда питомец','select',choices('Из приюта','Найден на улице','От прежнего владельца','Родился в семье','Другое')),f('location','Город / район')]},
 {title:'Характер и поведение',fields:[
  f('activity','Уровень активности','select',choices(['low','Спокойный'],['medium','Умеренный'],['high','Активный'])),
  f('temperament','Темперамент','area',null,'Ласковый, осторожный, игривый…'),f('strangers','Отношение к незнакомым людям','select',choices('Дружелюбный','Осторожный','Боится','Нужна адаптация')),
  f('noise','Реакция на шум','select',choices('Спокойная','Пугается','Нужна адаптация')),
  f('alone','Как остаётся один дома','select',choices('Спокойно','До 2 часов','До 4 часов','До 8 часов','Тревожится','Не проверяли')),
  f('play','Любимые игры и занятия','area'),f('training','Команды и навыки','area'),
  f('toilet','Туалет / лоток','select',choices('Приучен к лотку','Только на улице','Пелёнка','В процессе обучения','Не проверяли')),
  f('leash','Поведение на поводке','select',choices('Приучен','В процессе обучения','Тянет поводок','Не проверяли','Не актуально'))]},
 {title:'Здоровье и документы',fields:[
  f('vaccinated','Прививки','select',unknown),f('sterilized','Стерилизация / кастрация','select',unknown),
  f('neutering_date','Дата или период стерилизации','text',null,'Например, октябрь 2026'),
  f('chipped','Чипирование','select',unknown),f('vet_passport','Ветеринарный паспорт','select',unknown),
  f('parasite_treatment','Обработка от паразитов','text',null,'Дата последней обработки, если известна'),
  f('health','Здоровье и диагнозы','area'),f('medication','Лекарства и ограничения','area'),f('special_care','Особый уход / реабилитация','area')]},
 {title:'Совместимость и быт',fields:[
  f('children','Ладит с детьми','select',unknown),f('cats','Ладит с кошками','select',unknown),f('dogs','Ладит с собаками','select',unknown),
  f('housing','Подходящие условия содержания','area'),f('diet','Питание и рацион','area'),f('walks','Режим прогулок','text',null,'Например, 2 раза в день'),
  f('grooming','Уход за шерстью и гигиена','area'),f('transport','Поездки и переноска','area')]},
 {title:'Среда и особенности содержания',fields:[f('habitat','Жилище / вольер / аквариум','area'),f('environment','Особые условия среды','area',null,'Уточните необходимые условия у куратора'),f('social_need','Общество своего вида','area')]},
 {title:'История и будущее',fields:[
  f('history','История питомца','area'),f('ideal_family','Какую семью ищет питомец','area'),f('requirements','Условия передачи','area'),f('adoption_fee','Условия оплаты / безвозмездно','text'),f('trial_period','Испытательный период','text')]}
];
export const petFields=petSections.flatMap(s=>s.fields);
export const publicCommon=[
 f('age_group','Возрастная группа','select',choices('18–24','25–34','35–44','45–54','55+','Не хочу указывать')),
 f('occupation','Род занятий'),f('interests','Интересы и увлечения','area'),f('motivation','Почему хочу помогать животным','area'),f('volunteer_experience','Опыт волонтёрства','area'),f('public_intro','Что ещё важно знать обо мне','area')];
export const shelterIdentity=[
 f('organization_type','Тип организации','select',choices('Приют','Волонтёрская команда','Передержка','Частный владелец')),
 f('organization_since','С какого года помогаете животным'),f('service_area','Города / регионы работы'),f('public_address','Адрес или район приюта (если публичный)'),
 f('mission','Миссия и история','area'),f('team','Команда и кураторы','area'),f('animals_helped','Опыт пристройства / результаты','area'),
 f('animal_types','С какими животными работаете','area'),f('capacity','Вместимость и условия содержания','area')];
export const shelterAdoption=[
 f('public_visiting_hours','Часы посещения'),f('meeting_policy','Как договориться о знакомстве','area'),
 f('public_adoption_process','Этапы пристройства','area'),f('public_requirements','Требования к будущему дому','area'),
 f('medical_care','Ветеринарное сопровождение','area'),f('post_adoption_support','Поддержка после пристройства','area')];
export const shelterSupport=[
 f('volunteer_program','Как стать волонтёром','area'),f('ways_to_help','Как можно помочь приюту','area'),
 f('public_contact','Официальные публичные контакты','area',null,'Например, рабочая почта приюта — не личные данные'),
 f('official_website','Официальный сайт'),f('website_description','Социальные сети / дополнительная информация')];
export const publicShelter=[...shelterIdentity,...shelterAdoption,...shelterSupport];
export const lifestyleCommon=[
 f('housing','Тип жилья','select',choices('Квартира','Частный дом','Другое')),
 f('experience','Опыт с питомцами','select',choices('Нет опыта','Был питомец','Есть опыт ухода')),
 f('schedule','Режим дня','select',choices('Часто дома','Работаю вне дома','Гибридный график')),
 f('activity','Активность','select',choices('Спокойная','Умеренная','Высокая')),
 f('children','Дети','select',choices('Нет','Есть')),f('other_pets','Другие питомцы','area'),
 f('time_alone','Сколько питомец будет один дома','select',choices('Почти никогда','До 2 часов','2–4 часа','4–8 часов','Более 8 часов')),
 f('walk_time','Время на прогулки','select',choices('Не актуально','До часа в день','1–2 часа','Более 2 часов')),
 f('household_agreement','Все члены семьи согласны','select',choices('Да','Нет','Обсуждаем','Живу один / одна')),
 f('home_preparation','Готовность жилья','area',null,'Сетки на окнах, место для сна, безопасность'),
 f('care_experience','Опыт ухода за питомцами','area'),f('handling_experience','Опыт воспитания и адаптации','area'),
 f('adoption_timeline','Когда готов взять питомца','select',choices('Сейчас','В ближайший месяц','Через несколько месяцев','Пока изучаю'))];
export const preferenceFields=[
 f('preferred_type','Вид питомца','select',choices(...CATEGORY_LABELS,'Не определился')),
 f('preferred_sex','Предпочитаемый пол','select',choices('Мальчик','Девочка','Не важно')),
 f('preferred_age','Возраст питомца','select',choices('До года','1–3 года','Взрослый','Не важно')),
 f('preferred_size','Предпочитаемый размер','select',choices('Небольшой','Средний','Крупный','Не важно')),
 f('about_adoption','Пожелания к характеру и привычкам','area')];
export const shelterLifestyle=[
 f('organization','О приюте и команде','area'),f('visiting_hours','Время для визитов'),f('adoption_rules','Правила пристройства','area'),f('area_description','Условия содержания животных','area'),
 f('followup','Сопровождение после пристройства','area'),f('support','Помощь новым хозяевам','area')];
export const fieldValue=(field,value)=>field.options?.find(([key])=>key===value)?.[1]||value;
