package handlers

import "github.com/gin-gonic/gin"

func (h *AccountHandler) Gallery(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	photos, err := h.service.Gallery(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, photos)
}

func (h *AccountHandler) UploadGallery(c *gin.Context) {
	file, ok := imageFile(c)
	if !ok {
		return
	}
	defer file.Close()
	photo, err := h.service.UploadGalleryPhoto(c.Request.Context(), userID(c), file)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(201, photo)
}

func (h *AccountHandler) RemoveGallery(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.service.RemoveGalleryPhoto(c.Request.Context(), userID(c), id); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"id": id})
}
