package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// Request is the persisted interest in a pet; MatchID is a permission to chat.
type Request struct {
	ID            int    `json:"id"`
	UserID        int    `json:"user_id"`
	PetID         int    `json:"pet_id"`
	OwnerID       int    `json:"owner_id"`
	Status        string `json:"status"`
	Note          string `json:"note"`
	CreatedAt     string `json:"created_at"`
	PetName       string `json:"pet_name"`
	UserName      string `json:"user_name"`
	OwnerName     string `json:"owner_name"`
	UserAvatar    string `json:"user_avatar"`
	OwnerAvatar   string `json:"owner_avatar"`
	Photo         string `json:"photo"`
	Mode          string `json:"adoption_mode"`
	MatchID       int    `json:"match_id"`
	ChatAvailable bool   `json:"chat_available"`
}

var ErrOwnPet = errors.New("Нельзя отправить заявку на своего питомца")
var ErrAlreadySwiped = errors.New("Вы уже оценили этого питомца")
var ErrChatUnavailable = errors.New("Чат пока недоступен: требуется подтверждение владельца или заявка отклонена")
var ErrInvalidTransition = errors.New("Нельзя изменить завершённую заявку или пропустить подтверждение")

type AdoptionRepository struct{ db *sql.DB }

func NewAdoptionRepository(db *sql.DB) *AdoptionRepository { return &AdoptionRepository{db} }

func ensureMatch(tx *sql.Tx, user, pet int) (int, error) {
	var id int
	err := tx.QueryRow(`SELECT id FROM matches WHERE user_id=? AND pet_id=? ORDER BY id LIMIT 1`, user, pet).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO matches(user_id,pet_id) VALUES(?,?)`, user, pet)
	if err != nil {
		return 0, err
	}
	n, err := res.LastInsertId()
	return int(n), err
}

// mayOpenChat uses the saved application mode, not the current pet setting.
// A strict application must be explicitly approved before either party can chat.
func mayOpenChat(mode, status string) bool {
	if status == "declined" {
		return false
	}
	return mode == model.AdoptionOpen || status == "approved" || status == "meeting" || status == "adopted"
}

// OpenChat can be called from the request itself by either participant.
// It also reuses or repairs a missing match for an eligible legacy request.
func (r *AdoptionRepository) OpenChat(actor, id int) (Request, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return Request{}, err
	}
	defer tx.Rollback()
	a := Request{ID: id}
	err = tx.QueryRow(`SELECT ar.user_id,ar.pet_id,p.owner_id,ar.mode,ar.status FROM adoption_requests ar JOIN pets p ON p.id=ar.pet_id WHERE ar.id=? AND (ar.user_id=? OR p.owner_id=?)`, id, actor, actor).Scan(&a.UserID, &a.PetID, &a.OwnerID, &a.Mode, &a.Status)
	if err != nil {
		return Request{}, err
	}
	if !mayOpenChat(a.Mode, a.Status) {
		return Request{}, ErrChatUnavailable
	}
	a.MatchID, err = ensureMatch(tx, a.UserID, a.PetID)
	if err != nil {
		return Request{}, err
	}
	a.ChatAvailable = true
	return a, tx.Commit()
}

// Apply handles both a like and the AI card button in a single transaction.
func (r *AdoptionRepository) Apply(user, pet int, note string, fromSwipe bool) (Request, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return Request{}, err
	}
	defer tx.Rollback()
	var owner int
	var mode, status string
	err = tx.QueryRow(`SELECT owner_id,adoption_mode,status FROM pets WHERE id=?`, pet).Scan(&owner, &mode, &status)
	if err != nil {
		return Request{}, err
	}
	if owner == user {
		return Request{}, ErrOwnPet
	}
	if status != "available" {
		return Request{}, sql.ErrNoRows
	}
	var existing int
	err = tx.QueryRow(`SELECT id FROM adoption_requests WHERE user_id=? AND pet_id=?`, user, pet).Scan(&existing)
	if err != nil && err != sql.ErrNoRows {
		return Request{}, err
	}
	if fromSwipe {
		var like int
		e := tx.QueryRow(`SELECT is_like FROM swipes WHERE user_id=? AND pet_id=?`, user, pet).Scan(&like)
		if e == nil && existing == 0 {
			return Request{}, ErrAlreadySwiped
		}
		if e != nil && e != sql.ErrNoRows {
			return Request{}, e
		}
	}
	if _, err = tx.Exec(`INSERT INTO swipes(user_id,pet_id,is_like,created_at) VALUES(?,?,1,strftime('%Y-%m-%d %H:%M:%f','now')) ON CONFLICT(user_id,pet_id) DO UPDATE SET is_like=1,created_at=excluded.created_at WHERE swipes.is_like=0`, user, pet); err != nil {
		return Request{}, err
	}
	if _, err = tx.Exec(`INSERT OR IGNORE INTO adoption_requests(user_id,pet_id,note,mode) VALUES(?,?,?,?)`, user, pet, note, mode); err != nil {
		return Request{}, err
	}
	var a Request
	a.UserID = user
	a.PetID = pet
	a.OwnerID = owner
	a.Mode = mode
	if err = tx.QueryRow(`SELECT id,status,mode FROM adoption_requests WHERE user_id=? AND pet_id=?`, user, pet).Scan(&a.ID, &a.Status, &a.Mode); err != nil {
		return Request{}, err
	}
	a.ChatAvailable = mayOpenChat(a.Mode, a.Status)
	if a.ChatAvailable {
		a.MatchID, err = ensureMatch(tx, user, pet)
	}
	if err != nil {
		return Request{}, err
	}
	return a, tx.Commit()
}

func (r *AdoptionRepository) List(user int) ([]Request, error) {
	rows, err := r.db.Query(`SELECT ar.id,ar.user_id,ar.pet_id,p.owner_id,ar.status,COALESCE(ar.note,''),ar.created_at,p.name,u.display_name,o.display_name,COALESCE((SELECT url FROM pet_photos WHERE pet_id=p.id ORDER BY id LIMIT 1),''),ar.mode,COALESCE((SELECT url FROM account_photos WHERE account_id=u.id AND kind='avatar' ORDER BY is_main DESC,id DESC LIMIT 1),''),COALESCE((SELECT url FROM account_photos WHERE account_id=o.id AND kind='avatar' ORDER BY is_main DESC,id DESC LIMIT 1),''),CASE WHEN ar.status='declined' OR (ar.mode<>'open' AND ar.status NOT IN ('approved','meeting','adopted')) THEN 0 ELSE COALESCE((SELECT MIN(m.id) FROM matches m WHERE m.user_id=ar.user_id AND m.pet_id=ar.pet_id),0) END FROM adoption_requests ar JOIN pets p ON p.id=ar.pet_id JOIN accounts u ON u.id=ar.user_id JOIN accounts o ON o.id=p.owner_id WHERE ar.user_id=? OR p.owner_id=? ORDER BY ar.id DESC`, user, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		var a Request
		if err = rows.Scan(&a.ID, &a.UserID, &a.PetID, &a.OwnerID, &a.Status, &a.Note, &a.CreatedAt, &a.PetName, &a.UserName, &a.OwnerName, &a.Photo, &a.Mode, &a.UserAvatar, &a.OwnerAvatar, &a.MatchID); err != nil {
			return nil, err
		}
		a.ChatAvailable = mayOpenChat(a.Mode, a.Status)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *AdoptionRepository) Change(owner, id int, next string) (Request, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return Request{}, err
	}
	defer tx.Rollback()
	var a Request
	a.ID = id
	var current, petStatus string
	err = tx.QueryRow(`SELECT ar.user_id,ar.pet_id,p.owner_id,ar.mode,ar.status,p.status FROM adoption_requests ar JOIN pets p ON p.id=ar.pet_id WHERE ar.id=? AND p.owner_id=?`, id, owner).Scan(&a.UserID, &a.PetID, &a.OwnerID, &a.Mode, &current, &petStatus)
	if err != nil {
		return Request{}, err
	}
	var mid int
	e := tx.QueryRow(`SELECT id FROM matches WHERE user_id=? AND pet_id=? ORDER BY id LIMIT 1`, a.UserID, a.PetID).Scan(&mid)
	if e != nil && e != sql.ErrNoRows {
		return Request{}, e
	}
	if (current == "declined" || current == "adopted") && current != next {
		return Request{}, ErrInvalidTransition
	}
	if petStatus != "available" && next != "declined" && current != next {
		return Request{}, ErrInvalidTransition
	}
	switch next {
	case "review":
		if current != "new" && current != "review" {
			return Request{}, ErrInvalidTransition
		}
	case "approved":
		if current != "new" && current != "review" && current != "approved" {
			return Request{}, ErrInvalidTransition
		}
		mid, err = ensureMatch(tx, a.UserID, a.PetID)
	case "meeting":
		if !mayOpenChat(a.Mode, current) {
			return Request{}, ErrInvalidTransition
		}
		mid, err = ensureMatch(tx, a.UserID, a.PetID)
	case "adopted":
		if !mayOpenChat(a.Mode, current) {
			return Request{}, ErrInvalidTransition
		}
		mid, err = ensureMatch(tx, a.UserID, a.PetID)
	case "declined":
		mid = 0
	default:
		return Request{}, fmt.Errorf("%w: %s", ErrInvalidTransition, next)
	}
	if err != nil {
		return Request{}, err
	}
	if _, err = tx.Exec(`UPDATE adoption_requests SET status=?,updated_at=CURRENT_TIMESTAMP WHERE id=?`, next, id); err != nil {
		return Request{}, err
	}
	if next == "adopted" {
		if _, err = tx.Exec(`UPDATE pets SET status='adopted' WHERE id=?`, a.PetID); err != nil {
			return Request{}, err
		}
		if _, err = tx.Exec(`UPDATE adoption_requests SET status='declined',updated_at=CURRENT_TIMESTAMP WHERE pet_id=? AND id<>? AND status<>'adopted'`, a.PetID, id); err != nil {
			return Request{}, err
		}
	}
	a.Status = next
	a.ChatAvailable = mayOpenChat(a.Mode, next)
	if a.ChatAvailable {
		a.MatchID = mid
	}
	return a, tx.Commit()
}
func (r *AdoptionRepository) IDForPair(user, pet int) (int, error) {
	var id int
	err := r.db.QueryRow(`SELECT id FROM adoption_requests WHERE user_id=? AND pet_id=?`, user, pet).Scan(&id)
	return id, err
}
