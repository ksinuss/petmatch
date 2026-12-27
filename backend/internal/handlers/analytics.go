package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
)

func Analytics(repo *repository.Analytics) gin.HandlerFunc {
	return func(c *gin.Context) {
		d, err := repo.ForOwner(c.Request.Context(), userID(c))
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(200, d)
	}
}
