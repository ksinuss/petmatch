package repository

import (
	"context"
	"database/sql"
)

type Analytics struct{ db *sql.DB }

func NewAnalytics(db *sql.DB) *Analytics { return &Analytics{db} }

type Summary struct {
	Pets      int `json:"pets_total"`
	Available int `json:"pets_available"`
	Requests  int `json:"requests_total"`
	Adopted   int `json:"adoptions_confirmed"`
	Chats     int `json:"matches_total"`
}

// A single read transaction prevents mixed totals when an adoption closes.
func (a *Analytics) ForOwner(ctx context.Context, id int) (Summary, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Summary{}, err
	}
	defer tx.Rollback()
	var d Summary
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN status='available' THEN 1 ELSE 0 END),0) FROM pets WHERE owner_id=?`, id).Scan(&d.Pets, &d.Available); err != nil {
		return Summary{}, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN ar.status='adopted' THEN 1 ELSE 0 END),0) FROM adoption_requests ar JOIN pets p ON p.id=ar.pet_id WHERE p.owner_id=?`, id).Scan(&d.Requests, &d.Adopted); err != nil {
		return Summary{}, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM matches m JOIN pets p ON p.id=m.pet_id WHERE p.owner_id=? AND NOT EXISTS(SELECT 1 FROM adoption_requests ar WHERE ar.user_id=m.user_id AND ar.pet_id=m.pet_id AND (ar.status='declined' OR (ar.mode<>'open' AND ar.status NOT IN ('approved','meeting','adopted'))))`, id).Scan(&d.Chats); err != nil {
		return Summary{}, err
	}
	return d, tx.Commit()
}
