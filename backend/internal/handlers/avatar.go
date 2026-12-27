package handlers

import (
	"mime/multipart"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

func imageFile(c *gin.Context) (multipart.File, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPhotoSize+(1<<20))
	fh, err := c.FormFile("photo")
	if err != nil {
		abort(c, 400, "invalid_input", "Прикрепите изображение до 5 МБ в поле photo")
		return nil, false
	}
	file, err := fh.Open()
	if err != nil {
		respondError(c, err)
		return nil, false
	}
	return file, true
}

func (h *AccountHandler) Avatar(c *gin.Context) {
	file, ok := imageFile(c)
	if !ok {
		return
	}
	defer file.Close()
	url, err := h.service.UploadAvatar(c.Request.Context(), userID(c), file)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(201, gin.H{"avatar_url": url})
}
