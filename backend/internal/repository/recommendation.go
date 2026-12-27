package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
	"github.com/tkachevamaria/petmatch/backend/internal/recommendation"
)

// RecommendationRepository loads a consistent, read-only snapshot. Fetching
// recommendations never creates a swipe, application, match or message.
type RecommendationRepository struct{ db *sql.DB }

func NewRecommendationRepository(db *sql.DB) *RecommendationRepository {
	return &RecommendationRepository{db: db}
}

// Snapshot uses only the authenticated account's lifestyle fields. Collaborative
// feedback contains positive user/pet pairs, never another person's profile.
func (r *RecommendationRepository) Snapshot(ctx context.Context, userID int) (recommendation.Input, error) {
	return r.snapshot(ctx, userID, true, nil)
}

func (r *RecommendationRepository) NextSnapshot(ctx context.Context, userID int, state *model.FeedState) (recommendation.Input, error) {
	return r.snapshot(ctx, userID, false, state)
}

func (r *RecommendationRepository) snapshot(ctx context.Context, userID int, photos bool, state *model.FeedState) (recommendation.Input, error) {
	in := recommendation.Input{Now: time.Now().UTC(), UserID: userID, Profile: map[string]string{}, Candidates: []model.Pet{}, History: []recommendation.HistoryItem{}, Community: []recommendation.Feedback{}}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return in, err
	}
	defer tx.Rollback()
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(location,''), COALESCE(profile_details,'{}') FROM accounts WHERE id=?`, userID).Scan(&in.Location, &raw); err != nil {
		return in, err
	}
	var profile map[string]string
	if err := json.Unmarshal([]byte(raw), &profile); err != nil {
		return in, err
	}
	for _, key := range []string{"housing", "experience", "schedule", "children", "other_pets", "activity", "preferred_type", "preferred_sex", "preferred_age", "preferred_size", "time_alone", "walk_time", "home_preparation"} {
		if v := strings.TrimSpace(profile[key]); v != "" {
			in.Profile[key] = v
		}
	}
	in.StrictType = profile["strict_type"] == "yes"
	p := &in.Preferences
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(preferred_type,''), COALESCE(min_age,0), COALESCE(max_age,0), COALESCE(preferred_breed,''), COALESCE(preferred_location,'') FROM user_preferences WHERE user_id=?`, userID).
		Scan(&p.PreferredType, &p.MinAge, &p.MaxAge, &p.PreferredBreed, &p.PreferredLocation)
	if err != nil && err != sql.ErrNoRows {
		return in, err
	}

	// An application made from an AI card also excludes the pet, including legacy
	// records where the corresponding swipe did not exist.
	rows, err := tx.QueryContext(ctx, `SELECT `+petColumns+petFrom+`
		WHERE p.owner_id<>? AND p.status='available'
		AND NOT EXISTS(SELECT 1 FROM swipes s WHERE s.user_id=? AND s.pet_id=p.id)
		AND NOT EXISTS(SELECT 1 FROM adoption_requests ar WHERE ar.user_id=? AND ar.pet_id=p.id)
		AND NOT EXISTS(SELECT 1 FROM favorites f WHERE f.user_id=? AND f.pet_id=p.id) ORDER BY p.id`, userID, userID, userID, userID)
	if err != nil {
		return in, err
	}
	in.Candidates, err = recommendationPets(rows)
	if err != nil {
		return in, err
	}
	if photos {
		if err := recommendationPhotos(ctx, tx, in.Candidates); err != nil {
			return in, err
		}
	}
	likes, err := loadEvents(ctx, tx, &in, state)
	if err != nil {
		return in, err
	}
	if photos {
		// Secondary search results can include a deliberate re-visit of a pass.
		skipped := []model.Pet{}
		for _, e := range in.Events {
			if e.Kind == "skip" {
				skipped = append(skipped, e.Pet)
			}
		}
		if err := recommendationPhotos(ctx, tx, skipped); err != nil {
			return in, err
		}
		i := 0
		for j := range in.Events {
			if in.Events[j].Kind == "skip" {
				in.Events[j].Pet = skipped[i]
				i++
			}
		}
	}
	if likes >= 2 {
		// Only users sharing at least two positive interactions are loaded. The
		// engine further requires three distinct supporting neighbors per item.
		rows, err = tx.QueryContext(ctx, `WITH positives AS (
			SELECT al.user_id,al.pet_id FROM active_likes al JOIN pets p ON p.id=al.pet_id WHERE al.user_id<>p.owner_id
 ), neighbors AS (
			SELECT other.user_id FROM positives mine
			JOIN positives other ON mine.pet_id=other.pet_id
			WHERE mine.user_id=? AND other.user_id<>?
			GROUP BY other.user_id HAVING COUNT(*)>=2
		)
		SELECT positive.user_id,positive.pet_id FROM positives positive
		JOIN neighbors ON neighbors.user_id=positive.user_id
		ORDER BY positive.user_id,positive.pet_id`, userID, userID)
		if err != nil {
			return in, err
		}
		for rows.Next() {
			f := recommendation.Feedback{Like: true}
			if err := rows.Scan(&f.UserID, &f.PetID); err != nil {
				rows.Close()
				return in, err
			}
			in.Community = append(in.Community, f)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return in, err
		}
	}
	return in, tx.Commit()
}

func recommendationPets(rows *sql.Rows) ([]model.Pet, error) {
	defer rows.Close()
	pets := []model.Pet{}
	for rows.Next() {
		pet, err := scanPet(rows)
		if err != nil {
			return nil, err
		}
		pets = append(pets, pet)
	}
	return pets, rows.Err()
}

func recommendationPhotos(ctx context.Context, tx *sql.Tx, pets []model.Pet) error {
	// Small bounded batches keep SQLite bind parameters below its limit.
	for start := 0; start < len(pets); start += 250 {
		end := min(start+250, len(pets))
		args := make([]any, end-start)
		index := make(map[int]int, end-start)
		for i := start; i < end; i++ {
			args[i-start] = pets[i].ID
			index[pets[i].ID] = i
		}
		rows, err := tx.QueryContext(ctx, `SELECT pet_id,url FROM pet_photos WHERE pet_id IN (?`+strings.Repeat(",?", len(args)-1)+`) ORDER BY id`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int
			var url string
			if err := rows.Scan(&id, &url); err != nil {
				rows.Close()
				return err
			}
			pets[index[id]].Photos = append(pets[index[id]].Photos, url)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
