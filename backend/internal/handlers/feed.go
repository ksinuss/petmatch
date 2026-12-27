package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/recommendation"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

type FeedHandler struct {
	svc  *service.Feed
	repo service.FeedRepository
}

func NewFeed(s *service.Feed, r service.FeedRepository) *FeedHandler { return &FeedHandler{s, r} }

func (h *FeedHandler) Next(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	page, e := h.svc.Next(c.Request.Context(), userID(c), c.Request.URL.Query())
	if e != nil {
		respondError(c, e)
		return
	}
	c.JSON(200, page)
}

func (h *FeedHandler) Favorites(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	result, e := h.repo.Favorites(c.Request.Context(), userID(c))
	if e != nil {
		respondError(c, e)
		return
	}
	c.JSON(200, result)
}

func (h *FeedHandler) Bookmark(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	k := "favorite"
	if c.Request.Method == "DELETE" {
		k = "remove"
	}
	h.apply(c, id, k, "")
}

func (h *FeedHandler) Event(c *gin.Context) {
	var v struct {
		Kind   string `json:"kind"`
		PetID  int    `json:"pet_id"`
		Reason string `json:"reason"`
	}
	if !bindJSON(c, &v) {
		return
	}
	switch v.Kind {
	case "reason", "undo", "impression", "view", "reset":
	default:
		abort(c, 400, "invalid_input", "Неизвестное действие")
		return
	}
	if (v.Kind != "reset" && v.PetID <= 0) || !recommendation.ValidReason(v.Reason) || (v.Kind != "reason" && v.Reason != "") {
		abort(c, 400, "invalid_input", "Проверьте анкету и причину пропуска")
		return
	}
	h.apply(c, v.PetID, v.Kind, v.Reason)
}

func (h *FeedHandler) apply(c *gin.Context, id int, kind, reason string) {
	p, e := h.repo.Activity(c.Request.Context(), userID(c), id, kind, reason)
	if e != nil {
		adoptionError(c, e)
		return
	}
	if p != nil {
		c.JSON(200, p)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
