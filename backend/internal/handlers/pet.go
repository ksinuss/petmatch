package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

type PetHandler struct {
	service *service.PetService
	photos  *service.PhotoService
	viewer  interface {
		ViewerState(int, int) (model.ViewerState, error)
	}
}

func NewPetHandler(s *service.PetService, p *service.PhotoService, v interface {
	ViewerState(int, int) (model.ViewerState, error)
}) *PetHandler {
	return &PetHandler{service: s, photos: p, viewer: v}
}

type CreatePetInput struct {
	Name         string           `json:"name"`
	Type         string           `json:"type"`
	Breed        string           `json:"breed"`
	Age          int              `json:"age"`
	Description  string           `json:"description"`
	AdoptionMode string           `json:"adoption_mode"`
	Details      model.PetDetails `json:"details"`
}

func (h *PetHandler) Create(c *gin.Context) {
	var in CreatePetInput
	if !bindJSON(c, &in) {
		return
	}
	pet, err := h.service.CreatePet(model.Pet{
		OwnerID: userID(c), Name: in.Name, Type: in.Type, Breed: in.Breed,
		Age: in.Age, Description: in.Description, AdoptionMode: in.AdoptionMode, Details: in.Details,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, pet)
}

func (h *PetHandler) Get(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	pet, err := h.service.GetPet(id)
	if err != nil {
		respondError(c, err)
		return
	}
	state, err := h.viewer.ViewerState(userID(c), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, struct {
		model.Pet
		model.ViewerState
	}{pet, state})
}

func (h *PetHandler) Mine(c *gin.Context) {
	pets, err := h.service.GetPetsByOwner(userID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, pets)
}

func (h *PetHandler) ByOwner(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	pets, err := h.service.GetPetsByOwner(id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, pets)
}

func (h *PetHandler) Feed(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil {
		abort(c, 400, "invalid_input", "Некорректный limit")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil {
		abort(c, 400, "invalid_input", "Некорректный offset")
		return
	}
	pets, err := h.service.GetFeedPage(userID(c), limit, offset)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, pets)
}

// UploadPhoto принимает multipart-форму с файлом в поле "photo".
func (h *PetHandler) UploadPhoto(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	f, ok := imageFile(c)
	if !ok {
		return
	}
	defer f.Close()

	url, err := h.photos.UploadPetPhoto(c.Request.Context(), userID(c), id, f)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"url": url})
}

func (h *PetHandler) Update(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in CreatePetInput
	if !bindJSON(c, &in) {
		return
	}
	p, err := h.service.UpdatePet(model.Pet{ID: id, OwnerID: userID(c), Name: in.Name, Type: in.Type, Breed: in.Breed, Age: in.Age, Description: in.Description, AdoptionMode: in.AdoptionMode, Details: in.Details})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *PetHandler) Mode(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in struct {
		Mode string `json:"adoption_mode"`
	}
	if !bindJSON(c, &in) {
		return
	}
	if err := h.service.SetMode(userID(c), id, in.Mode); err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"id": id, "adoption_mode": in.Mode})
}
