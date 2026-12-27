package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/service"
)

func AskAssistant(agent *service.Assistant) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
		var in struct {
			Messages []assistant.Message `json:"messages"`
			Revision *int64              `json:"revision"`
		}
		if !bindJSON(c, &in) {
			return
		}
		if !assistant.ValidateMessages(in.Messages) || (in.Revision != nil && *in.Revision < 0) {
			abort(c, 400, "invalid_input", "Отправьте до 12 корректных сообщений. Последний запрос должен быть вашим.")
			return
		}
		result, err := agent.Ask(c.Request.Context(), userID(c), in.Messages, in.Revision)
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(200, result)
	}
}

func AssistantSession(agent *service.Assistant) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		var check *int64
		if raw := c.Query("revision"); raw != "" {
			version, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || version < 0 {
				abort(c, 400, "invalid_input", "Проверьте версию диалога")
				return
			}
			check = &version
		}
		data, err := agent.Session(c.Request.Context(), userID(c), c.Request.Method == "DELETE", check)
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(200, data)
	}
}
