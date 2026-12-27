package handlers

import (
	"github.com/tkachevamaria/petmatch/backend/internal/seed"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

type AuthHandler struct {
	service   *service.AuthService
	demoOwner func(int) (string, error)
}

func NewAuthHandler(s *service.AuthService, lookup func(int) (string, error)) *AuthHandler {
	return &AuthHandler{service: s, demoOwner: lookup}
}

type RegisterInput struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func authResponse(res service.AuthResult) gin.H {
	return gin.H{
		"token":   res.Token,
		"user_id": res.Account.ID,
		"user":    res.Account,
	}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var in RegisterInput
	if !bindJSON(c, &in) {
		return
	}
	if reserved(in.Email) {
		abort(c, 400, "demo_only", "Для демонстрационных аккаунтов используйте кнопки демовхода")
		return
	}
	res, err := h.service.Register(in.Email, in.Password, in.Role, in.DisplayName)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, authResponse(res))
}

func (h *AuthHandler) Login(c *gin.Context) {
	var in LoginInput
	if !bindJSON(c, &in) {
		return
	}
	if reserved(in.Email) {
		abort(c, 400, "demo_only", "Для демонстрационных аккаунтов используйте кнопки демовхода")
		return
	}
	res, err := h.service.Login(in.Email, in.Password)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, authResponse(res))
}

func reserved(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	for i := range seed.OwnerNames {
		if email == seed.OwnerEmail(i) {
			return true
		}
	}
	return email == seed.DemoUserEmail
}

// Only mounted by app.New for explicitly enabled demonstration data.
func (h *AuthHandler) Demo(c *gin.Context) {
	var in struct {
		Role  string `json:"role"`
		Owner int    `json:"owner"`
	}
	if !bindJSON(c, &in) {
		return
	}
	email := seed.DemoUserEmail
	switch in.Role {
	case "shelter":
		if in.Owner < 0 || in.Owner >= len(seed.OwnerNames) {
			abort(c, 400, "invalid_input", "Неизвестный владелец")
			return
		}
		email = seed.DemoShelterEmail
		if in.Owner > 0 {
			var err error
			email, err = h.demoOwner(in.Owner)
			if err != nil {
				abort(c, 404, "not_found", "Демовладелец отсутствует в этой базе")
				return
			}
		}
	case "user":
	default:
		abort(c, 400, "invalid_input", "Выберите демороль")
		return
	}
	result, err := h.service.DemoSession(email, in.Role)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, authResponse(result))
}
