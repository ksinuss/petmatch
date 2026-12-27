package seed

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
	"strings"
)

// The first 47 cards keep their owners and identifiers on upgrade.
// Additional fictional cards use local example photos of the same species.
var OwnerNames = []string{"Приют «Добрые лапы»", "Дом у парка", "Верный хвост", "Северное сияние", "Зелёный двор", "Друзья рядом", "Тёплый угол", "Второй шанс", "Алиса · частный владелец", "Михаил · частный владелец"}
var cities = []string{"Москва", "Санкт-Петербург", "Казань", "Москва", "Екатеринбург", "Новосибирск", "Санкт-Петербург", "Москва", "Казань", "Москва"}

func OwnerEmail(i int) string {
	if i == 0 {
		return DemoShelterEmail
	}
	return fmt.Sprintf("owner%d@petmatch.demo", i)
}

func extend(accounts *repository.AccountRepository, pets *repository.PetRepository, auth *service.AuthService, svc *service.PetService) error {
	ids := map[int]int{}
	existing := map[string]bool{}
	for i := 1; i < len(OwnerNames); i++ {
		address, err := accounts.DemoOwnerEmail(i)
		var a model.Account
		if errors.Is(err, sql.ErrNoRows) {
			address = OwnerEmail(i)
			if _, taken := accounts.GetAccountByEmail(address); taken == nil {
				address = "owner-" + strings.ToLower(rand.Text()) + "@petmatch.demo"
			} else if !errors.Is(taken, sql.ErrNoRows) {
				return taken
			}
			res, e := auth.Register(address, rand.Text(), "shelter", OwnerNames[i])
			if e != nil {
				return e
			}
			a = res.Account
			if e = accounts.TrackDemoOwner(i, a.ID); e != nil {
				return e
			}
			kind := "Приют"
			if i >= 8 {
				kind = "Частный владелец"
			}
			if e = accounts.Update(a.ID, OwnerNames[i], kind+" · "+cities[i]+". Знакомство с животными по предварительной договорённости.", cities[i]); e != nil {
				return e
			}
			if e = accounts.FillDemoProfile(a.ID, map[string]string{"organization_type": kind, "service_area": cities[i], "public_adoption_process": "Напишите в чат, чтобы выбрать время и место встречи.", "mission": "Помогаем животным найти подходящий дом.", "public_intro": "Демонстрационная страница PetMatch."}); e != nil {
				return e
			}
		} else if err != nil {
			return err
		}
		if a.ID == 0 {
			a, err = accounts.GetAccountByEmail(address)
			if err != nil {
				return err
			}
		}
		if a.Role != "shelter" {
			return fmt.Errorf("reserved demo owner has wrong role")
		}
		ids[i] = a.ID
		list, e := pets.GetPetsByOwner(a.ID)
		if e != nil {
			return e
		}
		for _, p := range list {
			existing[fmt.Sprint(a.ID, "/", p.Name, "/", p.Type)] = true
		}
	}
	names := strings.Fields("Айс Альма Арчи Ася Барни Белла Бублик Бусинка Вилли Веста Гоша Груша Дарси Дина Елисей Ева Жорж Жужа Зефир Зара Иней Искра Йоши Кира Кекс Кнопа Лис Лея Лучик Лили Макс Марта Моти Мира Норд Ника Оливер Оливка Пломбир Пеппа Ральф Роза Сириус Соня Тедди Тая Умка Уля Феликс Фея Хью Хлоя Цитрус Царапка Чарли Черри Шанс Шанти Эльф Эмма Юки Юна Ян Ягода Бисквит Бася Винни Варя Грей Герда Джой Джесси Жак Жасмин Зевс Звёздочка Ирбис Ириска Кузя Ксюша Латте Лапка Мартин Муся Нильс Нюша Оскар Орхидея Пако Плюшка Рио Рада Скай Сима Тим Тимка Фокс Флора Хэппи Хани Цезарь Циля Шерлок Шейла Эрик Элли Юпитер Яся Артур Аврора Бен Буся Валли Ваниль Гектор Габи Дымок Дымка Егор Ежевика Жук Жанна Зенит Злата Ивар Ива Крош Карамель Локи Лиса Мишка Мила Найс Ночка Орео Оля Патрик Панда Рокки Рута Снежок Софи Том Тина Урфин Ума Фунтик Фрося Чип Чита Шторм Шуша Эдди Эля Юджин Юла Яша Яна Пикс Бонита Василий Василиса Орех Корица Джек Глаша Каспер Молли Ромео Лайма Жюль Вишня Реми Джули Стич Фиби Трюфель Леди Амур Дейзи")
	// Stable per-species target counts, interleaved by round.
	targets := []struct {
		kind  string
		count int
	}{{"dog", 50}, {"cat", 50}, {"rabbit", 15}, {"bird", 15}, {"reptile", 10}, {"guinea_pig", 10}, {"hamster", 10}, {"rat", 8}, {"chinchilla", 8}, {"ferret", 8}, {"mouse", 4}, {"degu", 4}, {"hedgehog", 4}, {"fish", 4}, {"turtle", 4}, {"amphibian", 4}, {"invertebrate", 4}, {"mini_pig", 4}, {"other", 4}}
	templates := map[string][]extraDemo{}
	for i, p := range demoPets {
		templates[p.typ] = append(templates[p.typ], extraDemo{p, demoDetails(i, p)})
	}
	for _, p := range extraPets {
		templates[p.pet.typ] = append(templates[p.pet.typ], p)
	}
	n := 0
	for round := 0; round < 50; round++ {
		for j, target := range targets {
			group := templates[target.kind]
			if round >= target.count-len(group) {
				continue
			}
			base := group[round%len(group)]
			i := 1 + (round*5+j*4)%9
			if n >= len(names) {
				return fmt.Errorf("insufficient demo names")
			}
			name := names[n]
			sex := []string{"male", "female"}[n%2]
			n++
			if existing[fmt.Sprint(ids[i], "/", name, "/", target.kind)] {
				continue
			}
			d := extraDetails(base.details)
			d.Location = cities[i]
			d.Sex = sex
			age := (round*3+j)%7 + 1
			d.AgeMonths = 0
			if target.kind == "mouse" || target.kind == "rat" || target.kind == "hamster" {
				age = round % 2
			}
			if base.pet.age == 0 || round%5 == 1 {
				age = 0
			}
			if age == 0 {
				d.AgeMonths = 2 + (j+round)%9
			}
			mode := "open"
			if (round+j)%3 == 0 {
				mode = "strict"
			}
			trait := []string{"Ценит тишину и неспешное знакомство.", "С интересом изучает новые предметы.", "Любит движение и развивающие игры."}
			k := (j + round + round/3) % 3
			d.Activity = []string{"low", "medium", "high"}[k]
			d.Temperament = trait[k]
			d.History = "Учебная анкета. Фотография иллюстративная."
			context := []string{"Привыкает к новому месту постепенно.", "Лучше всего чувствует себя при постоянном распорядке дня.", "Быстро привыкает к знакомым голосам.", "Любит наблюдать за происходящим вокруг.", "В первые дни особенно важен тихий уголок."}
			desc := trait[k] + " " + context[(round+j*2)%len(context)]
			if j < 2 {
				d.Children = []string{"yes", "unknown", "yes", "no"}[round%4]
				d.Cats = []string{"unknown", "yes", "no"}[(round+j)%3]
				d.Dogs = []string{"yes", "no", "unknown", "yes"}[(round+j)%4]
				d.Vaccinated = []string{"yes", "unknown", "yes", "no"}[(round+j)%4]
				d.Alone = []string{"До 8 часов", "До 4 часов", "До 2 часов"}[k]
				if age == 0 {
					d.Alone = "До 2 часов"
					d.Size = "small"
				}
				if j == 0 {
					d.Walks = []string{"30 минут", "60 минут", "90 минут"}[k]
					desc += " На прогулке любит исследовать новые маршруты."
				} else {
					desc += " Дома предпочитает лежанку у окна."
				}
			} else if d.Habitat != "" {
				desc += " Условия содержания — " + strings.ToLower(d.Habitat) + "."
			}
			p, e := svc.CreatePet(model.Pet{OwnerID: ids[i], Name: name, Type: target.kind, Breed: base.pet.breed, Description: desc, Age: age, AdoptionMode: mode, Details: d})
			if e != nil {
				return e
			}
			if e = pets.AddPetPhoto(p.ID, base.pet.photo); e != nil {
				return e
			}
		}
	}
	return nil
}
