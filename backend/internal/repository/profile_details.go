package repository

import (
	"context"
	"encoding/json"
)

// MergeDetails applies one patch and clears the corresponding legacy filter in
// the same transaction, so the feed cannot simultaneously observe both values.
func (r *AccountRepository) MergeDetails(ctx context.Context, id int, patch map[string]string) (map[string]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var raw string
	if err = tx.QueryRowContext(ctx, `SELECT profile_details FROM accounts WHERE id=?`, id).Scan(&raw); err != nil {
		return nil, err
	}
	var current map[string]string
	if err = json.Unmarshal([]byte(raw), &current); err != nil {
		return nil, err
	}
	if current == nil {
		current = map[string]string{}
	}
	for k, v := range patch {
		current[k] = v
	}
	b, err := json.Marshal(current)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET profile_details=? WHERE id=?`, string(b), id); err != nil {
		return nil, err
	}
	if _, ok := patch["preferred_type"]; ok {
		if _, err = tx.ExecContext(ctx, `UPDATE user_preferences SET preferred_type='' WHERE user_id=?`, id); err != nil {
			return nil, err
		}
	}
	if _, ok := patch["preferred_age"]; ok {
		if _, err = tx.ExecContext(ctx, `UPDATE user_preferences SET min_age=0,max_age=0 WHERE user_id=?`, id); err != nil {
			return nil, err
		}
	}
	return current, tx.Commit()
}
