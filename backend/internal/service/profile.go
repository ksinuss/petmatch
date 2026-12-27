package service

import (
	"context"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"io"
	"slices"
)

func (s *AccountService) UpdateDetails(ctx context.Context, id int, patch map[string]string) (map[string]string, error) {
	for k, v := range patch {
		switch k {
		case "strict_type", "share_lifestyle":
			if v != "" && v != "yes" && v != "no" {
				return nil, invalid("Выберите значение настройки профиля")
			}
		case "private_notes":
		default:
			if !slices.Contains(PublicProfileFields, k) && !slices.Contains(LifestyleProfileFields, k) {
				return nil, invalid("Неизвестное поле профиля")
			}
		}
		if runeLen(v) > 500 {
			return nil, invalid("Поле профиля должно содержать до 500 символов")
		}
	}
	current, err := s.repo.MergeDetails(ctx, id, patch)
	if isNoRows(err) {
		return nil, notFound("Профиль не найден")
	}
	return current, err
}

func (s *AccountService) UploadAvatar(ctx context.Context, id int, image io.Reader) (string, error) {
	url, err := SaveImage(ctx, s.storage, image)
	if err != nil {
		return "", err
	}
	return url, s.repo.ReplaceAvatar(ctx, id, url)
}

const maxGalleryPhotos = 8

func (s *AccountService) Gallery(ctx context.Context, id int) ([]model.GalleryPhoto, error) {
	if _, err := s.GetMe(id); err != nil {
		return nil, err
	}
	return s.repo.Gallery(ctx, id)
}

func (s *AccountService) UploadGalleryPhoto(ctx context.Context, id int, image io.Reader) (model.GalleryPhoto, error) {
	var p model.GalleryPhoto
	account, err := s.GetMe(id)
	if err != nil {
		return p, err
	}
	if account.Role != "shelter" {
		return p, forbidden("Фотогалерея доступна аккаунтам приютов и владельцев")
	}
	photos, err := s.repo.Gallery(ctx, id)
	if err != nil {
		return p, err
	}
	if len(photos) >= maxGalleryPhotos {
		return p, invalid("Не больше 8 фотографий в галерее")
	}
	p.URL, err = SaveImage(ctx, s.storage, image)
	if err != nil {
		return p, err
	}
	p.ID, err = s.repo.AddGalleryPhoto(ctx, id, p.URL, maxGalleryPhotos)
	if err == nil && p.ID == 0 {
		return p, invalid("Не больше 8 фотографий в галерее")
	}
	return p, err
}

func (s *AccountService) RemoveGalleryPhoto(ctx context.Context, id, photoID int) error {
	removed, err := s.repo.RemoveGalleryPhoto(ctx, id, photoID)
	if err == nil && !removed {
		return notFound("Фотография не найдена или не ваша")
	}
	return err
}
