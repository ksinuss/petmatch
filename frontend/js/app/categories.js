// Canonical category codes mirror backend/internal/model/categories.go.
export const CATEGORIES=[
 {id:'dog',label:'Собака',plural:'Собаки',group:'Домашние животные'},
 {id:'cat',label:'Кошка',plural:'Кошки',group:'Домашние животные'},
 {id:'rabbit',label:'Кролик',plural:'Кролики',group:'Мелкие животные'},
 {id:'guinea_pig',label:'Морская свинка',plural:'Морские свинки',group:'Мелкие животные'},
 {id:'hamster',label:'Хомяк',plural:'Хомяки',group:'Мелкие животные'},
 {id:'rat',label:'Крыса',plural:'Декоративные крысы',group:'Мелкие животные'},
 {id:'mouse',label:'Мышь',plural:'Декоративные мыши',group:'Мелкие животные'},
 {id:'chinchilla',label:'Шиншилла',plural:'Шиншиллы',group:'Мелкие животные'},
 {id:'degu',label:'Дегу',plural:'Дегу',group:'Мелкие животные'},
 {id:'ferret',label:'Хорёк',plural:'Хорьки',group:'Мелкие животные'},
 {id:'hedgehog',label:'Ёж',plural:'Домашние ежи',group:'Мелкие животные'},
 {id:'bird',label:'Птица',plural:'Птицы',group:'Птицы и аквариум'},
 {id:'fish',label:'Рыбка',plural:'Рыбки',group:'Птицы и аквариум'},
 {id:'turtle',label:'Черепаха',plural:'Черепахи',group:'Террариум'},
 {id:'reptile',label:'Рептилия',plural:'Рептилии (ящерицы, змеи)',group:'Террариум'},
 {id:'amphibian',label:'Земноводное',plural:'Земноводные',group:'Террариум'},
 {id:'invertebrate',label:'Беспозвоночное',plural:'Беспозвоночные',group:'Террариум'},
 {id:'mini_pig',label:'Мини-пиг',plural:'Мини-пиги',group:'Другие животные'},
 {id:'other',label:'Другой питомец',plural:'Другие питомцы',group:'Другие животные'},
];
export const CATEGORY_OPTIONS=CATEGORIES.map(c=>[c.id,c.label]);
export const CATEGORY_LABELS=CATEGORIES.map(c=>c.label);
export const category=id=>CATEGORIES.find(c=>c.id===id);
export const typeLabel=id=>category(id)?.label||'Питомец';
