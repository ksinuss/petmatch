package service

import (
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type MessageRepository interface {
	GetParticipants(matchID int) (userID, ownerID int, err error)
	GetMessages(matchID int) ([]model.Message, error)
	SendMessage(matchID, senderID, receiverID int, text string) (model.Message, error)
}

type MessageService struct {
	repo MessageRepository
}

func NewMessageService(r MessageRepository) *MessageService {
	return &MessageService{repo: r}
}

const maxMessageLen = 1000

// participants проверяет, что пользователь состоит в мэтче, и возвращает собеседника.
func (s *MessageService) participants(userID, matchID int) (partnerID int, err error) {
	a, b, err := s.repo.GetParticipants(matchID)
	if err != nil {
		if isNoRows(err) {
			return 0, notFound("Диалог не найден")
		}
		return 0, err
	}
	switch userID {
	case a:
		return b, nil
	case b:
		return a, nil
	}
	return 0, forbidden("Нет доступа к этому диалогу")
}

func (s *MessageService) GetMessages(userID, matchID int) ([]model.Message, error) {
	if _, err := s.participants(userID, matchID); err != nil {
		return nil, err
	}
	return s.repo.GetMessages(matchID)
}

// SendMessage сам определяет получателя — клиент его не передаёт и не может подделать.
func (s *MessageService) SendMessage(userID, matchID int, text string) (model.Message, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return model.Message{}, invalid("Сообщение не может быть пустым")
	case runeLen(text) > maxMessageLen:
		return model.Message{}, invalid("Сообщение слишком длинное (максимум 1000 символов)")
	}
	partner, err := s.participants(userID, matchID)
	if err != nil {
		return model.Message{}, err
	}
	return s.repo.SendMessage(matchID, userID, partner, text)
}
