package repository

import (
	"context"
	"database/sql"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	rec "github.com/tkachevamaria/petmatch/backend/internal/recommendation"
	"time"
)

// Legacy actions stay in swipes and adoption_requests. The reset mask drops
// their signal without affecting the agreement with the owner or chat rights.
const signals = `SELECT s.pet_id, CASE s.is_like WHEN 1 THEN 'like' ELSE 'skip' END,
 COALESCE(CAST((julianday(s.created_at)-2440587.5)*86400000 AS INTEGER),0), COALESCE(r.reason,'')
 FROM swipes s LEFT JOIN skip_reasons r ON r.swipe_id=s.id
 WHERE s.user_id=?1 AND NOT EXISTS(SELECT 1 FROM muted_likes m WHERE m.user_id=?1 AND m.pet_id=s.pet_id)
 UNION ALL SELECT a.pet_id,'like',unixepoch(a.created_at)*1000,'' FROM adoption_requests a
 WHERE a.user_id=?1 AND NOT EXISTS (SELECT 1 FROM swipes s WHERE s.user_id=?1 AND s.pet_id=a.pet_id AND s.is_like=1)
 AND NOT EXISTS(SELECT 1 FROM muted_likes m WHERE m.user_id=?1 AND m.pet_id=a.pet_id)
 UNION ALL SELECT pet_id,'favorite',at_ms,'' FROM favorites WHERE user_id=?1 AND muted=0
 UNION ALL SELECT pet_id,'view',at_ms,'' FROM profile_views WHERE user_id=?1`
const lastSkip = `SELECT s.pet_id, COALESCE(r.reason,'') FROM swipes s JOIN pets p ON p.id=s.pet_id
 LEFT JOIN skip_reasons r ON r.swipe_id=s.id WHERE s.user_id=? AND s.is_like=0 AND p.status='available'
 AND NOT EXISTS(SELECT 1 FROM adoption_requests a WHERE a.pet_id=s.pet_id AND a.user_id=s.user_id)
 ORDER BY s.id DESC LIMIT 1`

func loadEvents(ctx context.Context, tx *sql.Tx, in *rec.Input, state *model.FeedState) (int, error) {
	uid := in.UserID
	pets := make(map[int]model.Pet, len(in.Candidates))
	for _, p := range in.Candidates {
		pets[p.ID] = p
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM recommendation_impressions WHERE user_id=?", uid).Scan(&in.ImpressionCount); err != nil {
		return 0, err
	}
	const recent = `SELECT pet_id FROM recommendation_impressions WHERE user_id=?1 ORDER BY id DESC LIMIT 10`
	rows, err := tx.QueryContext(ctx, `SELECT `+petColumns+petFrom+`WHERE p.id IN (SELECT * FROM (`+recent+`) UNION SELECT pet_id FROM (`+signals+`)) AND p.owner_id<>?1`, uid)
	if err != nil {
		return 0, err
	}
	history, err := recommendationPets(rows)
	if err != nil {
		return 0, err
	}
	for _, p := range history {
		pets[p.ID] = p
	}
	rows, err = tx.QueryContext(ctx, recent, uid)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		if p, ok := pets[id]; ok {
			in.Recent = append(in.Recent, p)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	rows, err = tx.QueryContext(ctx, signals, uid)
	if err != nil {
		return 0, err
	}
	likes := 0
	for rows.Next() {
		var id int
		var e rec.Event
		var ms int64
		if err = rows.Scan(&id, &e.Kind, &ms, &e.Reason); err != nil {
			rows.Close()
			return 0, err
		}
		p, ok := pets[id]
		if !ok {
			continue
		}
		e.Pet = p
		e.At = time.UnixMilli(ms)
		in.Events = append(in.Events, e)
		if e.Kind == "like" {
			likes++
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if state != nil {
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM favorites WHERE user_id=?", uid).Scan(&state.FavoritesCount); err != nil {
			return 0, err
		}
		var id int
		var reason string
		err = tx.QueryRowContext(ctx, lastSkip, uid).Scan(&id, &reason)
		if err != nil && err != sql.ErrNoRows {
			return 0, err
		}
		if p, ok := pets[id]; ok {
			state.LastSkip = &model.LastSkip{Pet: p, Reason: reason}
		}
	}
	return likes, nil
}

func (r *RecommendationRepository) Favorites(ctx context.Context, uid int) ([]model.Bookmark, error) {
	tx, e := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, `SELECT `+petColumns+petFrom+`JOIN favorites f ON f.pet_id=p.id WHERE f.user_id=? ORDER BY f.id DESC`, uid)
	if e != nil {
		return nil, e
	}
	pets, e := recommendationPets(rows)
	if e != nil {
		return nil, e
	}
	if e = recommendationPhotos(ctx, tx, pets); e != nil {
		return nil, e
	}
	statuses := map[int]string{}
	rows, e = tx.QueryContext(ctx, "SELECT pet_id,status FROM adoption_requests WHERE user_id=?", uid)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var id int
		var status string
		if e = rows.Scan(&id, &status); e != nil {
			rows.Close()
			return nil, e
		}
		statuses[id] = status
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	out := make([]model.Bookmark, 0, len(pets))
	for _, p := range pets {
		out = append(out, model.Bookmark{Pet: p, RequestStatus: statuses[p.ID]})
	}
	return out, tx.Commit()
}

func (r *RecommendationRepository) Activity(ctx context.Context, uid, id int, kind, reason string) (*model.Pet, error) {
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if kind == "reset" {
		for _, q := range []string{
			"DELETE FROM recommendation_impressions WHERE user_id=?",
			"DELETE FROM profile_views WHERE user_id=?",
			"UPDATE favorites SET muted=1 WHERE user_id=?",
			"DELETE FROM swipes WHERE user_id=? AND is_like=0",
			"INSERT OR IGNORE INTO muted_likes SELECT user_id,pet_id FROM active_likes WHERE user_id=?",
		} {
			if _, e = tx.ExecContext(ctx, q, uid); e != nil {
				return nil, e
			}
		}
		return nil, tx.Commit()
	}
	if kind == "remove" {
		if _, e = tx.ExecContext(ctx, "DELETE FROM favorites WHERE user_id=? AND pet_id=?", uid, id); e != nil {
			return nil, e
		}
		return nil, tx.Commit()
	}
	var owner int
	var status string
	if e = tx.QueryRowContext(ctx, "SELECT owner_id,status FROM pets WHERE id=?", id).Scan(&owner, &status); e != nil {
		return nil, e
	}
	if owner == uid {
		return nil, ErrOwnPet
	}
	if status != "available" {
		return nil, sql.ErrNoRows
	}
	now := time.Now().UnixMilli()
	var restored *model.Pet
	switch kind {
	case "favorite":
		var seen int
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM swipes WHERE user_id=?1 AND pet_id=?2 UNION ALL SELECT 1 FROM adoption_requests WHERE user_id=?1 AND pet_id=?2)`, uid, id).Scan(&seen); e != nil {
			return nil, e
		}
		if seen != 0 {
			return nil, ErrAlreadySwiped
		}
		_, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO favorites(user_id,pet_id,at_ms) VALUES(?,?,?)", uid, id, now)
	case "view":
		_, e = tx.ExecContext(ctx, `INSERT INTO profile_views(user_id,pet_id,at_ms) VALUES(?,?,?) ON CONFLICT(user_id,pet_id) DO UPDATE SET at_ms=excluded.at_ms`, uid, id, now)
	case "impression":
		_, e = tx.ExecContext(ctx, `INSERT INTO recommendation_impressions(user_id,pet_id,at_ms,algorithm)
 SELECT ?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM (SELECT * FROM recommendation_impressions WHERE user_id=? ORDER BY id DESC LIMIT 1) WHERE pet_id=? AND at_ms>?)`, uid, id, now, rec.Method, uid, id, now-30000)
	case "reason", "undo":
		var last int
		var old string
		if e = tx.QueryRowContext(ctx, lastSkip, uid).Scan(&last, &old); e != nil {
			return nil, e
		}
		if last != id {
			return nil, ErrAlreadySwiped
		}
		if kind == "reason" {
			_, e = tx.ExecContext(ctx, `INSERT INTO skip_reasons(swipe_id,reason) SELECT id,? FROM swipes WHERE user_id=? AND pet_id=? AND is_like=0 ON CONFLICT(swipe_id) DO UPDATE SET reason=excluded.reason`, reason, uid, id)
		} else {
			if _, e = tx.ExecContext(ctx, "DELETE FROM swipes WHERE user_id=? AND pet_id=? AND is_like=0", uid, id); e != nil {
				return nil, e
			}
			p, err := scanPet(tx.QueryRowContext(ctx, "SELECT "+petColumns+petFrom+" WHERE p.id=?", id))
			if err != nil {
				return nil, err
			}
			one := []model.Pet{p}
			if e = recommendationPhotos(ctx, tx, one); e != nil {
				return nil, e
			}
			restored = &one[0]
		}
	default:
		return nil, ErrInvalidTransition
	}
	if e != nil {
		return nil, e
	}
	return restored, tx.Commit()
}
