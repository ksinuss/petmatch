package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

type RecommendationHandler struct {
	service *service.RecommendationService
}

func NewRecommendationHandler(s *service.RecommendationService) *RecommendationHandler {
	return &RecommendationHandler{service: s}
}

func (h *RecommendationHandler) List(c *gin.Context) {
	// Personal ranking must not be cached/shared across accounts by a proxy.
	c.Header("Cache-Control", "private, no-store")
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "100"))
	if err != nil {
		abort(c, http.StatusBadRequest, "invalid_input", "Некорректный limit")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil {
		abort(c, http.StatusBadRequest, "invalid_input", "Некорректный offset")
		return
	}
	page, err := h.service.Get(c.Request.Context(), userID(c), limit, offset)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}
