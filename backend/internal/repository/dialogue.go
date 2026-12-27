package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// One private, bounded conversation per account. CAS also protects a reset
// from an in-flight reply. No database lock is held during external inference.
func (r *RecommendationRepository) ReadDialogue(ctx context.Context, user int) (revision int64, raw string, err error) {
	err = r.db.QueryRowContext(ctx, "SELECT revision,content FROM ai_sessions WHERE user_id=?", user).Scan(&revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "{}", nil
	}
	return
}

func (r *RecommendationRepository) SaveDialogue(ctx context.Context, user int, rev int64, data string) (bool, error) {
	var result sql.Result
	var err error
	if rev == 0 {
		result, err = r.db.ExecContext(ctx, "INSERT INTO ai_sessions(user_id,revision,content) VALUES(?,1,?) ON CONFLICT(user_id) DO NOTHING", user, data)
	} else {
		result, err = r.db.ExecContext(ctx, "UPDATE ai_sessions SET content=?,revision=revision+1 WHERE user_id=? AND revision=?", data, user, rev)
	}
	if err != nil {
		return false, err
	}
	n, e := result.RowsAffected()
	return n == 1, e
}

func (r *RecommendationRepository) DialogueActions(ctx context.Context, user int) ([]int, []int, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT pet_id,1 FROM favorites WHERE user_id=?1
 UNION ALL SELECT pet_id,2 FROM adoption_requests WHERE user_id=?1`, user)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	saved, applied := []int{}, []int{}
	for rows.Next() {
		var id, k int
		if err := rows.Scan(&id, &k); err != nil {
			return nil, nil, err
		}
		if k == 1 {
			saved = append(saved, id)
		} else {
			applied = append(applied, id)
		}
	}
	return saved, applied, rows.Err()
}

// Refresh only cards from this account's past responses, never trust client IDs.
func (r *RecommendationRepository) DialoguePets(ctx context.Context, user int, ids []int) (map[int]model.Pet, error) {
	result := map[int]model.Pet{}
	if len(ids) == 0 {
		return result, nil
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	args := []any{user}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+petColumns+petFrom+" WHERE p.owner_id<>? AND p.status='available' AND p.id IN (?"+strings.Repeat(",?", len(ids)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	pets, err := recommendationPets(rows)
	if err != nil {
		return nil, err
	}
	if err = recommendationPhotos(ctx, tx, pets); err != nil {
		return nil, err
	}
	for _, p := range pets {
		result[p.ID] = p
	}
	return result, tx.Commit()
}
