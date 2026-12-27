// Package recommendation ranks available pets using only the supplied snapshot.
// For an identical snapshot (including Now), ranking is deterministic.
package recommendation

import (
	"time"

	"github.com/tkachevamaria/petmatch/backend/internal/assistant"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

const Method = "adaptive-hybrid-v2"

// HistoryItem is retained for snapshots without dates.
type HistoryItem struct {
	Pet  model.Pet
	Like bool
}

// Event represents one active signal. An application is a like. Favorite
// removal and undo are reflected by omitting the cancelled rows from the snapshot.
type Event struct {
	Pet    model.Pet
	Kind   string // like, skip, favorite or view
	Reason string
	At     time.Time
}

// Feedback has no personal information except the internal IDs.
type Feedback struct {
	UserID int
	PetID  int
	Like   bool
}

type Input struct {
	UserID          int
	Preferences     model.Preferences
	Profile         map[string]string
	Location        string
	Candidates      []model.Pet
	History         []HistoryItem
	Community       []Feedback
	Events          []Event
	Recent          []model.Pet // Actual impressions, newest first. Not inferred from API downloads.
	ImpressionCount int
	Now             time.Time
	StrictType      bool
	OnlyFirst       bool // Choose just the best item. The rest are available for counts/facets only.
}

type Explanation struct {
	RankScore     int                      `json:"rank_score"`
	Reasons       []string                 `json:"reasons"`
	Warnings      []string                 `json:"warnings"`
	Compatibility *assistant.Compatibility `json:"compatibility,omitempty"`
	Exploration   bool                     `json:"exploration"`
	Components    map[string]int           `json:"components"`
}

type Item struct {
	model.Pet
	Recommendation Explanation `json:"recommendation"`
}

// Interest summarizes explicit ratings only, never automatic impressions.
type Interest struct {
	Dimension string `json:"dimension"`
	Value     string `json:"value"`
	Label     string `json:"label"`
	Percent   int    `json:"percent"`
	Likes     int    `json:"likes"`
	Skips     int    `json:"skips"`
}

type Summary struct {
	Mode           string     `json:"mode"`
	Likes          int        `json:"likes"`
	Skips          int        `json:"skips"`
	Favorites      int        `json:"favorites"`
	Views          int        `json:"views"`
	Impressions    int        `json:"impressions"`
	Interests      []Interest `json:"interests"`
	ProfileSignals int        `json:"profile_signals"`
	Collaborative  bool       `json:"collaborative"`
	Message        string     `json:"message"`
}

type Result struct {
	Items   []Item  `json:"items"`
	Method  string  `json:"method"`
	Summary Summary `json:"summary"`
}
