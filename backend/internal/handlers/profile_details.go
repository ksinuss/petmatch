package handlers

import "github.com/gin-gonic/gin"

func (h *AccountHandler) Details(c *gin.Context) {
	acc, err := h.service.GetMe(userID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, acc.ProfileDetails)
}

func (h *AccountHandler) UpdateDetails(c *gin.Context) {
	var patch map[string]string
	if !bindJSON(c, &patch) {
		return
	}
	updated, err := h.service.UpdateDetails(c.Request.Context(), userID(c), patch)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, updated)
}
