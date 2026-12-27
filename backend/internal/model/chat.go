package model

// Message — сообщение в чате, который открывается после матча.
type Message struct {
	ID         int    `json:"id"`
	MatchID    int    `json:"match_id"`
	SenderID   int    `json:"sender_id"`
	ReceiverID int    `json:"receiver_id"`
	Text       string `json:"text"`
	CreatedAt  string `json:"created_at"` // RFC3339, UTC
}

type MatchPet struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Breed string `json:"breed"`
	Photo string `json:"photo"`
}

type MatchPartner struct {
	ID          int    `json:"id"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	AvatarURL   string `json:"avatar_url"`
}

type LastMessage struct {
	Text      string `json:"text"`
	SenderID  int    `json:"sender_id"`
	CreatedAt string `json:"created_at"`
}

// MatchView — строка списка чатов: питомец, собеседник и последнее сообщение.
type MatchView struct {
	ID          int          `json:"id"`
	CreatedAt   string       `json:"created_at"`
	Pet         MatchPet     `json:"pet"`
	Partner     MatchPartner `json:"partner"`
	LastMessage *LastMessage `json:"last_message"`
}

type SwipeResult struct {
	Match   bool `json:"match"`
	MatchID int  `json:"match_id,omitempty"`
}
