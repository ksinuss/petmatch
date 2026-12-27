// Package legacy ranks real catalog pets from explicit preferences,
// structured lifestyle details and actual feedback. It is deterministic and
// requires neither an external model nor a fitted dataset.
package legacy

import (
	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

const Method = "hybrid-content-v1"

// HistoryItem is one current user's interaction. A positive interaction also
// includes an explicit adoption application, without counting it twice.
type HistoryItem struct {
	Pet  model.Pet
	Like bool
}

// Feedback contains no other person's profile or contact information. UserID
// is internal only and is never part of a recommendation response.
type Feedback struct {
	UserID int
	PetID  int
	Like   bool
}

type Input struct {
	UserID      int
	Preferences model.Preferences
	Profile     map[string]string
	Location    string
	Candidates  []model.Pet
	History     []HistoryItem
	Community   []Feedback
}

type Explanation struct {
	RankScore     int                      `json:"rank_score"`
	Reasons       []string                 `json:"reasons"`
	Warnings      []string                 `json:"warnings"`
	Compatibility *assistant.Compatibility `json:"compatibility,omitempty"`
}

type Item struct {
	model.Pet
	Recommendation Explanation `json:"recommendation"`
}

type Summary struct {
	Mode           string `json:"mode"`
	Likes          int    `json:"likes"`
	Skips          int    `json:"skips"`
	ProfileSignals int    `json:"profile_signals"`
	Collaborative  bool   `json:"collaborative"`
	Message        string `json:"message"`
}

type Result struct {
	Items   []Item  `json:"items"`
	Method  string  `json:"method"`
	Summary Summary `json:"summary"`
}
