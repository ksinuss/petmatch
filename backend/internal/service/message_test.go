package service

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

type fakeMsgRepo struct {
	user, owner int
	msgs        []model.Message
}

func (f *fakeMsgRepo) GetParticipants(matchID int) (int, int, error) {
	if matchID != 1 {
		return 0, 0, sql.ErrNoRows
	}
	return f.user, f.owner, nil
}
func (f *fakeMsgRepo) GetMessages(int) ([]model.Message, error) { return f.msgs, nil }
func (f *fakeMsgRepo) SendMessage(match, sender, receiver int, text string) (model.Message, error) {
	m := model.Message{ID: len(f.msgs) + 1, MatchID: match, SenderID: sender, ReceiverID: receiver, Text: text}
	f.msgs = append(f.msgs, m)
	return m, nil
}

func TestSendMessageResolvesReceiver(t *testing.T) {
	s := NewMessageService(&fakeMsgRepo{user: 10, owner: 20})

	m, err := s.SendMessage(10, 1, "  Привет!  ")
	if err != nil || m.ReceiverID != 20 || m.Text != "Привет!" {
		t.Fatalf("пользователь пишет владельцу: %+v, err=%v", m, err)
	}
	m, err = s.SendMessage(20, 1, "Здравствуйте")
	if err != nil || m.ReceiverID != 10 {
		t.Fatalf("владелец пишет пользователю: %+v, err=%v", m, err)
	}
}

func TestMessageAccessAndValidation(t *testing.T) {
	s := NewMessageService(&fakeMsgRepo{user: 10, owner: 20})

	if _, err := s.SendMessage(99, 1, "hi"); !errors.Is(err, ErrForbidden) {
		t.Errorf("посторонний: ожидали ErrForbidden, получили %v", err)
	}
	if _, err := s.GetMessages(99, 1); !errors.Is(err, ErrForbidden) {
		t.Errorf("чтение чужого чата: ожидали ErrForbidden, получили %v", err)
	}
	if _, err := s.GetMessages(10, 404); !errors.Is(err, ErrNotFound) {
		t.Errorf("нет диалога: ожидали ErrNotFound, получили %v", err)
	}
	if _, err := s.SendMessage(10, 1, "   "); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("пустое сообщение: ожидали ErrInvalidInput, получили %v", err)
	}
	if _, err := s.SendMessage(10, 1, strings.Repeat("я", 1001)); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("слишком длинное: ожидали ErrInvalidInput, получили %v", err)
	}
}
