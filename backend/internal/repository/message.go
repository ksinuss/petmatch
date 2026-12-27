package repository

import (
	"database/sql"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// MessageRepository — сообщения чата внутри мэтча.
type MessageRepository struct {
	db *sql.DB
}

func NewMessageRepository(db *sql.DB) *MessageRepository {
	return &MessageRepository{db: db}
}

// GetParticipants возвращает двух участников мэтча: того, кто лайкнул, и владельца питомца.
func (r *MessageRepository) GetParticipants(matchID int) (userID, ownerID int, err error) {
	err = r.db.QueryRow(
		`SELECT m.user_id, p.owner_id FROM matches m JOIN pets p ON p.id = m.pet_id WHERE m.id = ? AND NOT EXISTS(SELECT 1 FROM adoption_requests ar WHERE ar.user_id=m.user_id AND ar.pet_id=m.pet_id AND (ar.status='declined' OR (ar.mode<>'open' AND ar.status NOT IN ('approved','meeting','adopted'))))`,
		matchID).Scan(&userID, &ownerID)
	return
}

func (r *MessageRepository) GetMessages(matchID int) ([]model.Message, error) {
	rows, err := r.db.Query(
		`SELECT id, match_id, sender_id, receiver_id, text, created_at FROM messages WHERE match_id = ? ORDER BY id ASC`,
		matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []model.Message{}
	for rows.Next() {
		var m model.Message
		if err := rows.Scan(&m.ID, &m.MatchID, &m.SenderID, &m.ReceiverID, &m.Text, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.CreatedAt = toRFC3339(m.CreatedAt)
		messages = append(messages, m)
	}
	return messages, rows.Err()
}

func (r *MessageRepository) SendMessage(matchID, senderID, receiverID int, text string) (model.Message, error) {
	res, err := r.db.Exec(
		`INSERT INTO messages (match_id, sender_id, receiver_id, text) VALUES (?, ?, ?, ?)`,
		matchID, senderID, receiverID, text)
	if err != nil {
		return model.Message{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return model.Message{}, err
	}
	var m model.Message
	err = r.db.QueryRow(
		`SELECT id, match_id, sender_id, receiver_id, text, created_at FROM messages WHERE id = ?`, id).
		Scan(&m.ID, &m.MatchID, &m.SenderID, &m.ReceiverID, &m.Text, &m.CreatedAt)
	m.CreatedAt = toRFC3339(m.CreatedAt)
	return m, err
}
