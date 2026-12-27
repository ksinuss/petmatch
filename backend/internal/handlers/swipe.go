package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

type SwipeHandler struct {
	service   *service.SwipeService
	adoptions *repository.AdoptionRepository
}

func NewSwipeHandler(s *service.SwipeService, adoptions *repository.AdoptionRepository) *SwipeHandler {
	return &SwipeHandler{service: s, adoptions: adoptions}
}

type SwipeInput struct {
	PetID  int   `json:"pet_id"`
	IsLike *bool `json:"is_like"`
}

func (h *SwipeHandler) Swipe(c *gin.Context) {
	var in SwipeInput
	if !bindJSON(c, &in) {
		return
	}
	if in.PetID <= 0 {
		abort(c, http.StatusBadRequest, "invalid_input", "Укажите pet_id")
		return
	}
	if in.IsLike == nil {
		abort(c, 400, "invalid_input", "Укажите is_like (true или false)")
		return
	}
	if *in.IsLike {
		a, err := h.adoptions.Apply(userID(c), in.PetID, "", true)
		if err != nil {
			adoptionError(c, err)
			return
		}
		c.JSON(200, gin.H{"match": a.MatchID > 0, "match_id": a.MatchID, "request_id": a.ID, "status": a.Status, "chat_available": a.ChatAvailable})
		return
	}
	res, err := h.service.Swipe(userID(c), in.PetID, false)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, res)
}

type OwnerSwipeInput struct {
	UserID int   `json:"user_id"`
	PetID  int   `json:"pet_id"`
	IsLike *bool `json:"is_like"`
}

func (h *SwipeHandler) OwnerSwipe(c *gin.Context) {
	var in OwnerSwipeInput
	if !bindJSON(c, &in) {
		return
	}
	if in.PetID <= 0 || in.UserID <= 0 {
		abort(c, http.StatusBadRequest, "invalid_input", "Укажите user_id и pet_id")
		return
	}
	if in.IsLike == nil {
		abort(c, 400, "invalid_input", "Укажите is_like (true или false)")
		return
	}
	repo := h.adoptions
	id, err := repo.IDForPair(in.UserID, in.PetID)
	if err != nil {
		adoptionError(c, err)
		return
	}
	next := "declined"
	if *in.IsLike {
		next = "approved"
	}
	a, err := repo.Change(userID(c), id, next)
	if err != nil {
		adoptionError(c, err)
		return
	}
	c.JSON(200, gin.H{"match": a.MatchID > 0, "match_id": a.MatchID, "request_id": a.ID, "status": a.Status, "chat_available": a.ChatAvailable})
}

func (h *SwipeHandler) Matches(c *gin.Context) {
	matches, err := h.service.GetMatches(userID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, matches)
}
