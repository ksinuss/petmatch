package handlers

import (
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
	"net/http"
	"strings"
)

type AdoptionHandler struct {
	repo *repository.AdoptionRepository
}

func NewAdoptionHandler(r *repository.AdoptionRepository) *AdoptionHandler {
	return &AdoptionHandler{r}
}
func adoptionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		abort(c, 404, "not_found", "Питомец или заявка недоступны")
	case errors.Is(err, repository.ErrOwnPet):
		abort(c, 403, "forbidden", err.Error())
	case errors.Is(err, repository.ErrAlreadySwiped), errors.Is(err, repository.ErrInvalidTransition), errors.Is(err, repository.ErrChatUnavailable):
		abort(c, 409, "conflict", err.Error())
	default:
		respondError(c, err)
	}
}
func (h *AdoptionHandler) Create(c *gin.Context) {
	var in struct {
		PetID int    `json:"pet_id"`
		Note  string `json:"note"`
	}
	if !bindJSON(c, &in) {
		return
	}
	if in.PetID <= 0 || len([]rune(in.Note)) > 1000 {
		abort(c, 400, "invalid_input", "Укажите питомца; комментарий до 1000 символов")
		return
	}
	a, err := h.repo.Apply(userID(c), in.PetID, strings.TrimSpace(in.Note), false)
	if err != nil {
		adoptionError(c, err)
		return
	}
	c.JSON(http.StatusCreated, a)
}
func (h *AdoptionHandler) List(c *gin.Context) {
	a, err := h.repo.List(userID(c))
	if err != nil {
		adoptionError(c, err)
		return
	}
	c.JSON(200, a)
}
func (h *AdoptionHandler) Change(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if !bindJSON(c, &in) {
		return
	}
	a, err := h.repo.Change(userID(c), id, in.Status)
	if err != nil {
		adoptionError(c, err)
		return
	}
	c.JSON(200, a)
}

func (h *AdoptionHandler) OpenChat(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	a, err := h.repo.OpenChat(userID(c), id)
	if err != nil {
		adoptionError(c, err)
		return
	}
	c.JSON(http.StatusOK, a)
}
