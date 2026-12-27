package service

import "github.com/tkachevamaria/petmatch/backend/internal/model"

type PreferencesRepository interface {
	SavePreferences(userID int, p model.Preferences) error
	GetPreferences(userID int) (model.Preferences, error)
}

type PreferencesService struct {
	repo PreferencesRepository
}

func NewPreferencesService(r PreferencesRepository) *PreferencesService {
	return &PreferencesService{repo: r}
}

func (s *PreferencesService) Set(userID int, p model.Preferences) (model.Preferences, error) {
	if p.PreferredType != "" && !model.IsPetCategory(p.PreferredType) {
		return p, invalid("Выберите допустимую категорию питомца")
	}
	if p.MinAge < 0 || p.MaxAge < 0 || (p.MaxAge > 0 && p.MinAge > p.MaxAge) {
		return p, invalid("Некорректный диапазон возраста")
	}
	return p, s.repo.SavePreferences(userID, p)
}

// Get возвращает пустые предпочтения, если пользователь их ещё не задавал.
func (s *PreferencesService) Get(userID int) (model.Preferences, error) {
	p, err := s.repo.GetPreferences(userID)
	if isNoRows(err) {
		return model.Preferences{}, nil
	}
	return p, err
}
