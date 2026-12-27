package service

import (
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type PetRepository interface {
	SetMode(owner, id int, mode string) error
	CreatePet(p model.Pet) (int, error)
	UpdatePet(p model.Pet) error
	GetPetByID(id int) (model.Pet, error)
	GetPetsByOwner(ownerID int) ([]model.Pet, error)
	GetFeed(userID, limit, offset int) ([]model.Pet, error)
}

type PetService struct {
	repo PetRepository
}

func NewPetService(r PetRepository) *PetService {
	return &PetService{repo: r}
}

func validatePet(p *model.Pet) error {
	p.Name = strings.TrimSpace(p.Name)
	p.Breed = strings.TrimSpace(p.Breed)
	p.Description = strings.TrimSpace(p.Description)
	if p.AdoptionMode == "" {
		p.AdoptionMode = model.AdoptionOpen
	}

	if p.Details.AgeMonths < 0 || p.Details.AgeMonths > 11 {
		return invalid("Месяцы возраста: от 0 до 11")
	}
	if p.Details.Sex != "" && p.Details.Sex != "male" && p.Details.Sex != "female" {
		return invalid("Некорректный пол")
	}
	for _, v := range []string{p.Details.Size, p.Details.Weight, p.Details.Color, p.Details.Activity, p.Details.Temperament, p.Details.Vaccinated, p.Details.Sterilized, p.Details.Chipped, p.Details.Health, p.Details.Children, p.Details.Cats, p.Details.Dogs, p.Details.Training, p.Details.Housing, p.Details.Diet, p.Details.History, p.Details.Location, p.Details.Requirements, p.Details.NeuteringDate, p.Details.Coat, p.Details.Origin, p.Details.Toilet, p.Details.Leash, p.Details.Alone, p.Details.Strangers, p.Details.Noise, p.Details.Grooming, p.Details.Walks, p.Details.Play, p.Details.Medication, p.Details.VetPassport, p.Details.ParasiteTreatment, p.Details.SpecialCare, p.Details.Transport, p.Details.AdoptionFee, p.Details.TrialPeriod, p.Details.IdealFamily, p.Details.Species, p.Details.Habitat, p.Details.Environment, p.Details.SocialNeed} {
		if runeLen(v) > 500 {
			return invalid("Дополнительное поле: максимум 500 символов")
		}
	}
	switch {
	case p.Name == "":
		return invalid("Укажите кличку питомца")
	case runeLen(p.Name) > 50:
		return invalid("Кличка слишком длинная (максимум 50 символов)")
	case !model.IsPetCategory(p.Type):
		return invalid("Выберите допустимую категорию питомца")
	case p.Age < 0 || p.Age > 150:
		return invalid("Возраст должен быть от 0 до 150 лет")
	case runeLen(p.Breed) > 60:
		return invalid("Порода слишком длинная (максимум 60 символов)")
	case runeLen(p.Description) > 1000:
		return invalid("Описание слишком длинное (максимум 1000 символов)")
	case p.AdoptionMode != model.AdoptionOpen && p.AdoptionMode != model.AdoptionStrict:
		return invalid("adoption_mode: open или strict")
	}

	return nil
}

func (s *PetService) CreatePet(p model.Pet) (model.Pet, error) {
	if err := validatePet(&p); err != nil {
		return model.Pet{}, err
	}
	id, err := s.repo.CreatePet(p)
	if err != nil {
		return model.Pet{}, err
	}
	return s.GetPet(id)
}

func (s *PetService) GetPet(id int) (model.Pet, error) {
	p, err := s.repo.GetPetByID(id)
	if isNoRows(err) {
		return p, notFound("Питомец не найден")
	}
	return p, err
}

func (s *PetService) GetPetsByOwner(ownerID int) ([]model.Pet, error) {
	return s.repo.GetPetsByOwner(ownerID)
}

const feedPageSize = 50

func (s *PetService) GetFeed(userID int) ([]model.Pet, error) {
	return s.GetFeedPage(userID, feedPageSize, 0)
}

func (s *PetService) UpdatePet(p model.Pet) (model.Pet, error) {
	current, err := s.GetPet(p.ID)
	if err != nil {
		return model.Pet{}, err
	}
	if current.OwnerID != p.OwnerID {
		return model.Pet{}, forbidden("Редактировать анкету может только её владелец")
	}
	if p.AdoptionMode == "" {
		p.AdoptionMode = current.AdoptionMode
	}
	if err = validatePet(&p); err != nil {
		return model.Pet{}, err
	}
	if err = s.repo.UpdatePet(p); err != nil {
		return model.Pet{}, err
	}
	return s.GetPet(p.ID)
}

// Paged feed keeps all categories reachable, even when the catalog grows.
func (s *PetService) GetFeedPage(userID, limit, offset int) ([]model.Pet, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, invalid("limit: от 1 до 100, offset: неотрицательное число")
	}
	return s.repo.GetFeed(userID, limit, offset)
}

func (s *PetService) SetMode(owner, id int, mode string) error {
	if mode != model.AdoptionOpen && mode != model.AdoptionStrict {
		return invalid("Укажите режим пристройства")
	}
	err := s.repo.SetMode(owner, id, mode)
	if isNoRows(err) {
		return notFound("Анкета не найдена или не ваша")
	}
	return err
}
