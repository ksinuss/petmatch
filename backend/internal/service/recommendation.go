package service

import (
	"context"

	"github.com/tkachevamaria/petmatch/backend/internal/recommendation"
)

type RecommendationRepository interface {
	Snapshot(context.Context, int) (recommendation.Input, error)
}

type RecommendationService struct{ repo RecommendationRepository }

func NewRecommendationService(repo RecommendationRepository) *RecommendationService {
	return &RecommendationService{repo: repo}
}

type RecommendationPage struct {
	recommendation.Result
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// Get ranks the complete eligible set before pagination so page two is not a
// separate ranking. Ordinary feed filters remain an independent client choice.
func (s *RecommendationService) Get(ctx context.Context, userID, limit, offset int) (RecommendationPage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return RecommendationPage{}, invalid("limit: от 1 до 100, offset: от 0 до 100000")
	}
	in, err := s.repo.Snapshot(ctx, userID)
	if isNoRows(err) {
		return RecommendationPage{}, notFound("Профиль пользователя не найден")
	}
	if err != nil {
		return RecommendationPage{}, err
	}
	if err := ctx.Err(); err != nil {
		return RecommendationPage{}, err
	}
	result := recommendation.Recommend(in)
	page := RecommendationPage{Result: result, Total: len(result.Items), Limit: limit, Offset: offset}
	start := min(offset, page.Total)
	end := min(start+limit, page.Total)
	page.Items = result.Items[start:end]
	return page, nil
}
