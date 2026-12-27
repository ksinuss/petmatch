package service

import (
	"context"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type AccountRepository interface {
	MergeDetails(context.Context, int, map[string]string) (map[string]string, error)
	ReplaceAvatar(context.Context, int, string) error
	Gallery(context.Context, int) ([]model.GalleryPhoto, error)
	AddGalleryPhoto(context.Context, int, string, int) (int, error)
	RemoveGalleryPhoto(context.Context, int, int) (bool, error)
	GetByID(id int) (model.Account, error)
	Update(id int, displayName, bio, location string) error
}

type AccountService struct {
	repo    AccountRepository
	storage PhotoStorage
}

func NewAccountService(r AccountRepository, storage PhotoStorage) *AccountService {
	return &AccountService{repo: r, storage: storage}
}

func (s *AccountService) GetMe(userID int) (model.Account, error) {
	acc, err := s.repo.GetByID(userID)
	if isNoRows(err) {
		return acc, notFound("Пользователь не найден")
	}
	return acc, err
}

// PublicAccount — то, что видят другие пользователи (без email).
type PublicAccount struct {
	ID          int               `json:"id"`
	Role        string            `json:"role"`
	DisplayName string            `json:"display_name"`
	Bio         string            `json:"bio"`
	Location    string            `json:"location"`
	AvatarURL   string            `json:"avatar_url"`
	Details     map[string]string `json:"details"`
}

func (s *AccountService) GetPublic(id int) (PublicAccount, error) {
	acc, err := s.repo.GetByID(id)
	if err != nil {
		if isNoRows(err) {
			return PublicAccount{}, notFound("Пользователь не найден")
		}
		return PublicAccount{}, err
	}
	return PublicAccount{ID: acc.ID, Role: acc.Role, DisplayName: acc.DisplayName, Bio: acc.Bio, Location: acc.Location, AvatarURL: acc.AvatarURL, Details: PublicProfileDetails(acc.ProfileDetails)}, nil
}

// The pre-3.4 lifestyle fields were private. They stay private until explicit opt-in.
// Email, private notes and unknown keys never appear in a public response.
var PublicProfileFields = []string{"age_group", "occupation", "interests", "motivation", "volunteer_experience", "organization_type", "organization_since", "website_description", "team", "public_intro", "service_area", "mission", "animals_helped", "animal_types", "capacity", "public_visiting_hours", "meeting_policy", "public_adoption_process", "public_requirements", "medical_care", "post_adoption_support", "volunteer_program", "ways_to_help", "public_contact", "official_website", "public_address"}
var LifestyleProfileFields = []string{"housing", "experience", "schedule", "children", "other_pets", "activity", "preferred_type", "preferred_sex", "preferred_age", "about_adoption", "organization", "visiting_hours", "adoption_rules", "preferred_size", "time_alone", "walk_time", "household_agreement", "care_experience", "handling_experience", "adoption_timeline", "home_preparation", "followup", "area_description", "support"}

func PublicProfileDetails(d map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range PublicProfileFields {
		if v := d[k]; v != "" {
			out[k] = v
		}
	}
	if d["share_lifestyle"] == "yes" {
		for _, k := range LifestyleProfileFields {
			if v := d[k]; v != "" {
				out[k] = v
			}
		}
	}
	return out
}

func (s *AccountService) UpdateMe(userID int, displayName, bio, location string) (model.Account, error) {
	displayName, bio, location = strings.TrimSpace(displayName), strings.TrimSpace(bio), strings.TrimSpace(location)
	switch {
	case displayName == "":
		return model.Account{}, invalid("Имя не может быть пустым")
	case runeLen(displayName) > 60:
		return model.Account{}, invalid("Имя слишком длинное (максимум 60 символов)")
	case runeLen(bio) > 500:
		return model.Account{}, invalid("Описание слишком длинное (максимум 500 символов)")
	case runeLen(location) > 80:
		return model.Account{}, invalid("Город слишком длинный (максимум 80 символов)")
	}
	if err := s.repo.Update(userID, displayName, bio, location); err != nil {
		return model.Account{}, err
	}
	return s.GetMe(userID)
}
