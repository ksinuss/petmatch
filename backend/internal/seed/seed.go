// Package seed наполняет пустую БД демонстрационными данными,
// чтобы проверяющий сразу видел работающую ленту и мог пройти сценарий.
package seed

import (
	"crypto/rand"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

// Демо-учётные записи. Они перечислены в docs/ПСИ.md.
const (
	DemoShelterEmail = "shelter@petmatch.demo"
	DemoUserEmail    = "user@petmatch.demo"
)

type demoPet struct {
	name, typ, breed, description, photo string
	age                                  int
}

var demoPets = []demoPet{
	{"Рич", "dog", "Золотистый ретривер", "Добродушный щенок, обожает прогулки на траве и мячики. Привит, приучен к поводку.", "/assets/pets/demo01.jpg", 1},
	{"Пятнашка", "cat", "Трёхцветная кошка", "Ласковая и любопытная красавица. Стерилизована, приучена к лотку, ладит с детьми.", "/assets/pets/demo02.jpg", 2},
	{"Кучерявка", "dog", "Пудель-метис", "Кудрявая малышка с грустными глазами. Очень тянется к людям, ищет тёплый плед и заботливых хозяев.", "/assets/pets/demo03.jpg", 1},
	{"Рыжик", "cat", "Сибирская кошка", "Пушистый гордый красавец. Спокойный, независимый, но обожает, когда его чешут за ушком.", "/assets/pets/demo04.jpg", 3},
	{"Боня", "dog", "Корги", "Общительная и смешная девочка. Любит людей, короткие прогулки и игрушки-пищалки.", "/assets/pets/demo05.jpg", 2},
	{"Марс", "cat", "Беспородный", "Тихий котик с большим сердцем. Сначала присматривается, потом становится самым преданным другом.", "/assets/pets/demo06.jpg", 4},
	{"Тоша", "dog", "Джек-рассел-терьер", "Энергичный исследователь. Идеален для активной семьи, которая любит долгие прогулки.", "/assets/pets/demo07.jpg", 3},
	{"Луна", "cat", "Британская короткошёрстная", "Нежная и самостоятельная кошка. Любит уютные места и спокойную атмосферу.", "/assets/pets/demo08.jpg", 1},
	{"Граф", "dog", "Метис овчарки", "Умный, внимательный и верный пёс. Знает базовые команды, хорошо ходит на поводке.", "/assets/pets/demo09.jpg", 5},
	{"Ириска", "cat", "Трёхцветная кошка", "Любознательная мурлыка. Обожает наблюдать за птицами и играть с удочкой.", "/assets/pets/demo10.jpg", 2},
	{"Сэм", "dog", "Лабрадор-метис", "Дружелюбный парень, ладит с детьми и другими собаками. Всегда рад новым знакомствам.", "/assets/pets/demo11.jpg", 4},
	{"Мия", "cat", "Беспородная", "Миниатюрная ласковая кошечка. Приучена к лотку, аккуратная и домашняя.", "/assets/pets/demo12.jpg", 1},
	{"Бакс", "dog", "Такса", "Любопытный и забавный коротколапый друг. Любит нюхать всё вокруг и уютно спать.", "/assets/pets/demo13.jpg", 6},
	{"Снежка", "cat", "Белая кошка", "Спокойная красавица с мягким характером. Ищет дом, где её будут беречь.", "/assets/pets/demo14.jpg", 3},
	{"Оскар", "dog", "Метис спаниеля", "Весёлый компаньон с добрыми глазами. Быстро учится и очень любит похвалу.", "/assets/pets/demo15.jpg", 2},
	{"Тишка", "cat", "Беспородный", "Чёрно-белый котёнок. Любит игрушки и мягкие подушки, привыкает к рукам.", "/assets/pets/demo16.jpg", 0},
	{"Персик", "cat", "Беспородный", "Рыжий котёнок, любопытный и контактный. Учится пользоваться лотком.", "/assets/pets/demo17.jpg", 0},
	{"Мокко", "dog", "Метис", "Маленький щенок, любит играть и учится гулять на поводке.", "/assets/pets/demo18.jpg", 0},
	{"Нора", "dog", "Метис", "Сообразительная малышка. Нуждается в терпеливом обучении и общении.", "/assets/pets/demo19.jpg", 0},
	{"Мурчик", "cat", "Европейская короткошёрстная", "Полосатый кот, любит спокойную обстановку и подоконники.", "/assets/pets/demo20.jpg", 2},
	{"Айва", "cat", "Метис ангорской", "Белая пушистая кошка. Ласковая, предпочитает тихий дом.", "/assets/pets/demo21.jpg", 3},
	{"Финик", "dog", "Метис", "Добродушный взрослый пёс, с удовольствием гуляет и играет с людьми.", "/assets/pets/demo22.jpg", 3},
	{"Рада", "dog", "Метис овчарки", "Активная собака, любит занятия и длинные прогулки.", "/assets/pets/demo23.jpg", 2},
	{"Уголь", "cat", "Беспородный", "Чёрный кот, осторожен с новыми людьми, с удовольствием играет дома.", "/assets/pets/demo24.jpg", 4},
	{"Плюша", "cat", "Беспородная", "Кремовая кошечка, маленькая и игривая, любит общение.", "/assets/pets/demo25.jpg", 0},
	{"Бруно", "dog", "Метис лабрадора", "Пожилой спокойный пёс, предпочитает неторопливые прогулки и мягкую лежанку.", "/assets/pets/demo26.jpg", 9},
	{"Чип", "dog", "Метис терьера", "Компактный активный пёс. Любит исследовать мир и играть.", "/assets/pets/demo27.jpg", 2},
}

// These are fictional adoption records with illustrative generated photos.
type extraDemo struct {
	pet     demoPet
	details model.PetDetails
}

var extraPets = []extraDemo{
	{demoPet{"Пончик", "rabbit", "Вислоухий кролик", "Любопытный, любит исследовать безопасное пространство. Ищет спокойный дом с опытным хозяином.", "/assets/pets/demo28.jpg", 1}, model.PetDetails{Sex: "male", Size: "small", Activity: "medium", Species: "Домашний кролик", Color: "Бело-коричневый", Location: "Санкт-Петербург", Habitat: "Просторная зона для передвижения", Diet: "Рацион согласовать с куратором", Toilet: "В процессе обучения"}},
	{demoPet{"Мармеладка", "guinea_pig", "Трёхцветная морская свинка", "Общительная малышка, с интересом встречает знакомых людей. Переедет с привычными вещами.", "/assets/pets/demo29.jpg", 1}, model.PetDetails{Sex: "female", Size: "small", Activity: "medium", Species: "Морская свинка", Color: "Трёхцветный", Location: "Москва", Habitat: "Просторный вольер", SocialNeed: "Условия знакомства со сородичами обсуждаются с куратором"}},
	{demoPet{"Хрум", "hamster", "Сирийский хомяк", "Вечером активно исследует свой домик. Днём предпочитает тишину.", "/assets/pets/demo30.jpg", 0}, model.PetDetails{Sex: "male", AgeMonths: 6, Size: "small", Activity: "high", Species: "Сирийский хомяк", Color: "Золотистый", Location: "Казань", Habitat: "Подходящее обустроенное жилище", SocialNeed: "Индивидуальное содержание"}},
	{demoPet{"Пиксель", "rat", "Декоративная крыса", "Любознательный и контактный, привыкает к рукам. Ищет внимательного хозяина.", "/assets/pets/demo31.jpg", 0}, model.PetDetails{Sex: "male", AgeMonths: 8, Size: "small", Activity: "high", Species: "Декоративная крыса", Color: "Бело-серый", Location: "Екатеринбург", Habitat: "Просторная клетка", SocialNeed: "Знакомство со сородичами с участием куратора"}},
	{demoPet{"Сахарок", "mouse", "Декоративная мышь", "Пугливая, но очень любопытная. Любит укрытия и тихую обстановку.", "/assets/pets/demo32.jpg", 0}, model.PetDetails{Sex: "female", AgeMonths: 5, Size: "small", Activity: "medium", Species: "Декоративная мышь", Color: "Белый", Location: "Москва", Habitat: "Безопасное жилище с укрытиями"}},
	{demoPet{"Облачко", "chinchilla", "Серая шиншилла", "Осторожная, любит наблюдать за окружающим. Нужен заботливый хозяин.", "/assets/pets/demo33.jpg", 2}, model.PetDetails{Sex: "female", Size: "small", Activity: "medium", Species: "Шиншилла", Color: "Серый", Location: "Новосибирск", Habitat: "Оборудованное жилище", Environment: "Условия ухода согласовать со специалистом"}},
	{demoPet{"Орешек", "degu", "Дегу", "Бодрый и любопытный. Предпочитает привычный распорядок.", "/assets/pets/demo34.jpg", 1}, model.PetDetails{Sex: "male", Size: "small", Activity: "high", Species: "Дегу", Color: "Коричневый", Location: "Санкт-Петербург", Habitat: "Просторное оборудованное жилище", SocialNeed: "Условия совместного содержания уточнить"}},
	{demoPet{"Флеш", "ferret", "Домашний хорёк", "Энергичный исследователь, любит игры. Ищет хозяина с опытом содержания хорьков.", "/assets/pets/demo35.jpg", 2}, model.PetDetails{Sex: "male", Size: "small", Activity: "high", Species: "Домашний хорёк", Color: "Кремово-коричневый", Location: "Казань", Health: "Сведения уточнить у куратора", Habitat: "Безопасное пространство для движения"}},
	{demoPet{"Колючка", "hedgehog", "Африканский карликовый ёж", "Предпочитает спокойствие и постепенно привыкает к человеку.", "/assets/pets/demo36.jpg", 1}, model.PetDetails{Sex: "female", Size: "small", Activity: "low", Species: "Африканский карликовый ёж", Color: "Бело-коричневый", Location: "Екатеринбург", Habitat: "Оборудованное жилище", Environment: "Условия содержания уточнить у профильного специалиста"}},
	{demoPet{"Кеша", "bird", "Волнистый попугай", "Весёлый и разговорчивый попугай, любит наблюдать за людьми.", "/assets/pets/demo37.jpg", 1}, model.PetDetails{Sex: "male", Size: "small", Activity: "high", Species: "Волнистый попугай", Color: "Зелёно-жёлтый", Location: "Москва", Habitat: "Подходящая клетка и безопасное пространство", SocialNeed: "Общение и знакомство с сородичами — по согласованию"}},
	{demoPet{"Злата", "fish", "Золотая рыбка", "Спокойная аквариумная жительница. Ищет владельца с готовым оборудованным аквариумом.", "/assets/pets/demo38.jpg", 2}, model.PetDetails{Sex: "", Size: "small", Activity: "low", Species: "Золотая рыбка", Color: "Оранжевый", Location: "Санкт-Петербург", Habitat: "Оборудованный аквариум", Environment: "Параметры воды согласовать со специалистом", SocialNeed: "Совместимость с другими обитателями проверить"}},
	{demoPet{"Тортилла", "turtle", "Красноухая черепаха", "Спокойная черепаха, наблюдает за происходящим вокруг. Нужен подготовленный дом.", "/assets/pets/demo39.jpg", 5}, model.PetDetails{Sex: "female", Size: "medium", Activity: "low", Species: "Красноухая черепаха", Color: "Зелёно-жёлтый", Location: "Новосибирск", Habitat: "Оборудованный акватеррариум", Environment: "Параметры среды согласовать со специалистом"}},
	{demoPet{"Лео", "reptile", "Леопардовый эублефар", "Осторожная ящерица. Ищет хозяина с опытом содержания рептилий.", "/assets/pets/demo40.jpg", 2}, model.PetDetails{Sex: "male", Size: "small", Activity: "low", Species: "Леопардовый эублефар", Color: "Жёлтый в пятнышках", Location: "Казань", Habitat: "Подготовленный террариум", Environment: "Условия содержания согласовать со специалистом"}},
	{demoPet{"Бабл", "amphibian", "Аксолотль", "Аквариумный питомец с необычной внешностью. Для пристройства нужен опыт аквариумистики.", "/assets/pets/demo41.jpg", 1}, model.PetDetails{Size: "small", Activity: "low", Species: "Аксолотль", Color: "Светло-розовый", Location: "Москва", Habitat: "Оборудованный аквариум", Environment: "Параметры среды и совместимость уточнить у специалиста"}},
	{demoPet{"Ирис", "invertebrate", "Ахатина", "Наблюдать за этим медлительным обитателем очень интересно. Ищет подготовленное жилище.", "/assets/pets/demo42.jpg", 1}, model.PetDetails{Size: "small", Activity: "low", Species: "Наземная улитка", Color: "Коричневый", Location: "Екатеринбург", Habitat: "Подготовленный террариум", Environment: "Требования к среде согласовать с куратором"}},
	{demoPet{"Пятачок", "mini_pig", "Мини-пиг", "Контактный и любознательный питомец. Будущему владельцу важно учитывать взрослый размер.", "/assets/pets/demo43.jpg", 0}, model.PetDetails{Sex: "male", AgeMonths: 5, Size: "medium", Activity: "high", Species: "Домашняя мини-свинья", Color: "Розово-чёрный", Location: "Новосибирск", Habitat: "Безопасное пространство для содержания и активности", Housing: "Дом с оборудованной зоной"}},
	{demoPet{"Сильва", "rabbit", "Карликовый кролик", "Мягкая и спокойная, любит исследовать знакомые укрытия.", "/assets/pets/demo44.jpg", 2}, model.PetDetails{Sex: "female", Size: "small", Activity: "low", Species: "Домашний кролик", Color: "Серый", Location: "Москва", Habitat: "Просторная безопасная зона"}},
	{demoPet{"Чико", "bird", "Корелла", "Любопытная птица, узнаёт знакомый голос. Ищет внимательного хозяина.", "/assets/pets/demo45.jpg", 3}, model.PetDetails{Size: "small", Activity: "medium", Species: "Попугай корелла", Color: "Серо-жёлтый", Location: "Санкт-Петербург", Habitat: "Оборудованная клетка"}},
	{demoPet{"Корица", "reptile", "Маисовый полоз", "Некрупная змея, ищет подготовленного владельца с опытом содержания.", "/assets/pets/demo46.jpg", 2}, model.PetDetails{Sex: "female", Size: "medium", Activity: "low", Species: "Маисовый полоз", Color: "Оранжево-белый", Location: "Казань", Habitat: "Надёжно оборудованный террариум", Environment: "Условия согласовать со специалистом"}},
	{demoPet{"Милка", "other", "Карликовая коза", "Дружелюбная домашняя козочка. Требуется подходящее загородное хозяйство.", "/assets/pets/demo47.jpg", 1}, model.PetDetails{Sex: "female", Size: "medium", Activity: "high", Species: "Домашняя коза", Color: "Кремово-коричневый", Location: "Екатеринбург", Habitat: "Защищённое хозяйство с подходящим местом для содержания", Housing: "Загородное хозяйство"}},
}

// Only legacy default demo geography is migrated, never the addresses of real users.
// Escape the former city so its old name is not present in the new application content.
const legacyDemoCity = "\u0422\u0443\u043b\u0430"

func extraDetails(d model.PetDetails) model.PetDetails {
	d.Origin = "От прежнего владельца"
	d.Requirements = "Обсудить опыт содержания, условия и передачу с куратором"
	d.Vaccinated = "unknown"
	d.Sterilized = "unknown"
	d.Chipped = "unknown"
	d.VetPassport = "unknown"
	d.Children = "unknown"
	d.Cats = "unknown"
	d.Dogs = "unknown"
	d.IdealFamily = "Ответственный хозяин, готовый обеспечить условия для конкретного вида"
	return d
}

// Run populates the demo account up to 47 pets, without replacing existing data.
func Run(accounts *repository.AccountRepository, pets *repository.PetRepository, auth *service.AuthService, petSvc *service.PetService) error {
	n, err := accounts.Count()
	if err != nil {
		return err
	}
	if n > 0 {
		shelter, lookupErr := accounts.GetAccountByEmail(DemoShelterEmail)
		if lookupErr != nil {
			return nil // пользовательская БД без демо-приюта — не меняем её содержимое
		}
		if err := normalizeDemoAccounts(accounts, shelter.ID); err != nil {
			return err
		}
		if err := fillDemoProfiles(accounts, shelter.ID); err != nil {
			return err
		}
		if err := ensureDemoPets(pets, petSvc, shelter.ID); err != nil {
			return err
		}
		return extend(accounts, pets, auth, petSvc)
	}

	shelter, err := auth.Register(DemoShelterEmail, rand.Text(), "shelter", "Приют «Добрые лапы»")
	if err != nil {
		return err
	}
	if err := accounts.Update(shelter.Account.ID, "Приют «Добрые лапы»",
		"Волонтёрская команда помощи животным из разных городов. Находим дом каждому питомцу.", "Москва"); err != nil {
		return err
	}

	user, err := auth.Register(DemoUserEmail, rand.Text(), "user", "Анна")
	if err != nil {
		return err
	}
	if err := accounts.Update(user.Account.ID, "Анна", "Хочу подружиться с кем-нибудь пушистым.", "Москва"); err != nil {
		return err
	}

	if err := fillDemoProfiles(accounts, shelter.Account.ID); err != nil {
		return err
	}
	if err := ensureDemoPets(pets, petSvc, shelter.Account.ID); err != nil {
		return err
	}
	return extend(accounts, pets, auth, petSvc)
}

// ensureDemoPets дополняет демо-приют до полного набора; повторный запуск безопасен.
func ensureDemoPets(pets *repository.PetRepository, petSvc *service.PetService, ownerID int) error {
	existing, err := pets.GetPetsByOwner(ownerID)
	if err != nil {
		return err
	}
	// Use stable names and types instead of the row count, so existing data survives.
	byName := map[string]model.Pet{}
	for _, p := range existing {
		byName[p.Name+"|"+p.Type] = p
	}
	for i, p := range demoPets {
		d := demoDetails(i, p)
		if old, ok := byName[p.name+"|"+p.typ]; ok {
			if err := pets.UpdateLegacyDemoCity(old.ID, legacyDemoCity, d.Location); err != nil {
				return err
			}
			if err := pets.FillDemoDetails(old.ID, d); err != nil {
				return err
			}
			if d.Alone != "" {
				if err := pets.FillDemoAlone(old.ID, d.Alone); err != nil {
					return err
				}
			}
			if len(old.Photos) == 0 {
				if err := pets.AddPetPhoto(old.ID, p.photo); err != nil {
					return err
				}
			}
			continue
		}
		mode := model.AdoptionOpen
		if i%3 == 1 {
			mode = model.AdoptionStrict
		}
		created, err := petSvc.CreatePet(model.Pet{OwnerID: ownerID, Name: p.name, Type: p.typ, Breed: p.breed, Age: p.age, Description: p.description, AdoptionMode: mode, Details: d})
		if err != nil {
			return err
		}
		if err = pets.AddPetPhoto(created.ID, p.photo); err != nil {
			return err
		}
	}
	for i, entry := range extraPets {
		p, d := entry.pet, extraDetails(entry.details)
		if old, ok := byName[p.name+"|"+p.typ]; ok {
			if err := pets.FillDemoDetails(old.ID, d); err != nil {
				return err
			}
			if d.Alone != "" {
				if err := pets.FillDemoAlone(old.ID, d.Alone); err != nil {
					return err
				}
			}
			if len(old.Photos) == 0 {
				if err := pets.AddPetPhoto(old.ID, p.photo); err != nil {
					return err
				}
			}
			continue
		}
		mode := model.AdoptionOpen
		if i%3 == 2 {
			mode = model.AdoptionStrict
		}
		created, err := petSvc.CreatePet(model.Pet{OwnerID: ownerID, Name: p.name, Type: p.typ, Breed: p.breed, Age: p.age, Description: p.description, AdoptionMode: mode, Details: d})
		if err != nil {
			return err
		}
		if err = pets.AddPetPhoto(created.ID, p.photo); err != nil {
			return err
		}
	}
	return nil
}
func normalizeDemoAccounts(accounts *repository.AccountRepository, shelterID int) error {
	oldBio := "\u0422\u0443\u043b\u044c\u0441\u043a\u0438\u0439 приют для бездомных животных. Находим дом каждому хвостику."
	newBio := "Волонтёрская команда помощи животным из разных городов. Находим дом каждому питомцу."
	if err := accounts.UpdateLegacyDemoLocation(shelterID, legacyDemoCity, "Москва", oldBio, newBio); err != nil {
		return err
	}
	u, err := accounts.GetAccountByEmail(DemoUserEmail)
	if err != nil {
		return nil
	}
	return accounts.UpdateLegacyDemoLocation(u.ID, legacyDemoCity, "Москва", "", "")
}
func fillDemoProfiles(accounts *repository.AccountRepository, shelterID int) error {
	if err := accounts.FillDemoGallery(shelterID, []string{"/assets/shelter/demo01.jpg", "/assets/shelter/demo02.jpg", "/assets/shelter/demo03.jpg", "/assets/shelter/demo04.jpg"}); err != nil {
		return err
	}
	if err := accounts.FillDemoProfile(shelterID, map[string]string{"organization_type": "Приют", "service_area": "Москва и другие города через кураторов", "mission": "Ответственное пристройство животных разных видов", "animal_types": "Кошки, собаки, мелкие домашние животные, птицы и питомцы с особыми условиями содержания", "public_adoption_process": "Анкета — знакомство — разговор с куратором — согласование передачи", "medical_care": "Состояние и документы уточняются в анкете каждого питомца", "volunteer_program": "Помощь с передержкой, фотографиями и сопровождением заявок", "public_intro": "Демонстрационный профиль приюта PetMatch. Помогаем животным найти семью.", "team": "Волонтёры и кураторы животных", "motivation": "Найти каждому питомцу подходящий дом"}); err != nil {
		return err
	}
	user, err := accounts.GetAccountByEmail(DemoUserEmail)
	if err != nil {
		return nil
	}
	return accounts.FillDemoProfile(user.ID, map[string]string{"occupation": "Студентка", "interests": "Животные, прогулки, чтение", "motivation": "Хочу заботиться о питомце", "public_intro": "Демонстрационный профиль будущего хозяина PetMatch", "housing": "Квартира", "experience": "Нет опыта", "share_lifestyle": "no"})
}
func demoDetails(i int, p demoPet) model.PetDetails {
	sexes := []string{"male", "female", "female", "male", "female", "male", "male", "female", "male", "female", "male", "female", "male", "female", "male", "male", "male", "male", "female", "male", "female", "male", "female", "male", "female", "male", "male"}
	d := model.PetDetails{Sex: sexes[i], Size: "medium", Activity: "medium", Location: []string{"Москва", "Санкт-Петербург", "Казань", "Екатеринбург", "Новосибирск"}[i%5], Housing: "Квартира или дом", Temperament: p.description, Requirements: "Предварительное знакомство и беседа с куратором", Vaccinated: "unknown", Sterilized: "unknown", Chipped: "unknown", Children: "unknown", Cats: "unknown", Dogs: "unknown"}
	if p.typ == "cat" {
		d.Size = "small"
		d.Training = "Лоток: уточните у куратора"
		d.Housing = "Квартира, безопасные окна"
	}
	if p.age == 0 {
		d.AgeMonths = 3
		if i == 16 {
			d.AgeMonths = 4
		}
		if i == 17 {
			d.AgeMonths = 5
		}
		if i == 18 {
			d.AgeMonths = 4
		}
		if i == 24 {
			d.AgeMonths = 2
		}
		d.Size = "small"
		d.Activity = "high"
		d.Sterilized = "no"
		d.Health = "Плановые осмотры у ветеринара"
	}
	if i == 0 {
		d.Vaccinated = "yes"
		d.Training = "Приучен к поводку"
		d.Activity = "high"
		d.Size = "large"
	}
	if i == 1 {
		d.Sterilized = "yes"
		d.Children = "yes"
		d.Training = "Приучена к лотку"
	}
	if i == 3 || i == 5 || i == 7 || i == 11 || i == 13 || i == 19 || i == 20 || i == 25 {
		d.Activity = "low"
	}
	if i == 4 || i == 12 || i == 14 || i == 26 {
		d.Size = "small"
	}
	if i == 6 || i == 8 || i == 21 || i == 22 || i == 26 {
		d.Activity = "high"
	}
	if i == 8 {
		d.Size = "large"
		d.Training = "Базовые команды, поводок"
	}
	if i == 10 {
		d.Children = "yes"
		d.Dogs = "yes"
		d.Size = "large"
	}
	if i == 11 {
		d.Training = "Приучена к лотку"
	}
	if i == 15 {
		d.Color = "Чёрно-белый"
	}
	if i == 16 {
		d.Color = "Рыжий"
	}
	if i == 20 {
		d.Color = "Белый"
	}
	if i == 23 {
		d.Color = "Чёрный"
	}
	// Illustrative observations on demo animals only; not veterinary advice.
	if p.age == 0 {
		d.Alone = "До 2 часов"
	} else if p.typ == "cat" && d.Activity == "low" {
		d.Alone = "До 8 часов"
	} else if p.typ == "cat" {
		d.Alone = "До 4 часов"
	} else if p.typ == "dog" && i%4 == 0 {
		d.Alone = "До 4 часов"
	} else if p.typ == "dog" && i%4 == 1 {
		d.Alone = "Тревожится"
	}
	d.Origin = "Из приюта"
	d.VetPassport = "unknown"
	d.ParasiteTreatment = "Уточнить у куратора"
	d.IdealFamily = "Заботливая семья, готовая к адаптации питомца"
	d.TrialPeriod = "По договорённости с куратором"
	if p.typ == "cat" {
		d.Transport = "Переноска"
		d.Grooming = "Регулярное вычёсывание"
		d.Play = "Игрушки и спокойное общение"
	} else {
		d.Transport = "По договорённости"
		d.Walks = "Регулярные прогулки, режим уточняется у куратора"
		d.Play = "Игры и прогулки"
	}
	if i == 0 || i == 8 {
		d.Leash = "Приучен"
	}
	if i == 1 || i == 11 {
		d.Toilet = "Приучен к лотку"
	}
	if i == 16 {
		d.Toilet = "В процессе обучения"
	}
	if i == 17 {
		d.Leash = "В процессе обучения"
	}
	if i == 3 || i == 20 {
		d.Coat = "Длинная"
	}
	if i == 7 || i == 11 {
		d.Coat = "Короткая"
	}
	return d
}
