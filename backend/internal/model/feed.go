package model

type Bookmark struct {
	Pet
	RequestStatus string `json:"request_status"`
}

type LastSkip struct {
	Pet
	Reason string `json:"reason"`
}

type FeedState struct {
	FavoritesCount int       `json:"favorites_count"`
	LastSkip       *LastSkip `json:"last_skip"`
}

type ViewerState struct {
	Favorite bool   `json:"is_favorite"`
	Request  string `json:"request_status"`
	Skipped  bool   `json:"skipped"`
}
