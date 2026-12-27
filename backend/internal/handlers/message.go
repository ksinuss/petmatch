package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

type MessageHandler struct {
	service *service.MessageService
}

func NewMessageHandler(s *service.MessageService) *MessageHandler { return &MessageHandler{service: s} }

func (h *MessageHandler) List(c *gin.Context) {
	matchID, ok := pathID(c, "id")
	if !ok {
		return
	}
	msgs, err := h.service.GetMessages(userID(c), matchID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, msgs)
}

type SendMessageInput struct {
	MatchID int    `json:"match_id"`
	Text    string `json:"text"`
}

func (h *MessageHandler) Send(c *gin.Context) {
	var in SendMessageInput
	if !bindJSON(c, &in) {
		return
	}
	if in.MatchID <= 0 {
		abort(c, http.StatusBadRequest, "invalid_input", "Укажите match_id")
		return
	}
	msg, err := h.service.SendMessage(userID(c), in.MatchID, in.Text)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, msg)
}
