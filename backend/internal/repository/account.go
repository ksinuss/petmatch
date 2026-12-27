package repository

import (
	"database/sql"
	"encoding/json"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// AccountRepository — доступ к таблицам accounts (профиль и регистрация).
type AccountRepository struct {
	db *sql.DB
}

func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

const accountColumns = `id, email, password_hash, role, display_name, COALESCE(bio, ''), COALESCE(location, ''), COALESCE((SELECT url FROM account_photos WHERE account_id=accounts.id AND kind='avatar' ORDER BY is_main DESC,id DESC LIMIT 1),''), COALESCE(profile_details,'{}')`

func scanAccount(row *sql.Row) (model.Account, error) {
	var a model.Account
	var raw string
	err := row.Scan(&a.ID, &a.Email, &a.PasswordHash, &a.Role, &a.DisplayName, &a.Bio, &a.Location, &a.AvatarURL, &raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &a.ProfileDetails)
	}
	return a, err
}

func (r *AccountRepository) CreateAccount(email, passwordHash, role, displayName string) (int, error) {
	res, err := r.db.Exec(
		`INSERT INTO accounts (email, password_hash, role, display_name) VALUES (?, ?, ?, ?)`,
		email, passwordHash, role, displayName,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}

func (r *AccountRepository) GetAccountByEmail(email string) (model.Account, error) {
	return scanAccount(r.db.QueryRow(`SELECT `+accountColumns+` FROM accounts WHERE email = ?`, email))
}

func (r *AccountRepository) GetByID(id int) (model.Account, error) {
	return scanAccount(r.db.QueryRow(`SELECT `+accountColumns+` FROM accounts WHERE id = ?`, id))
}

func (r *AccountRepository) Update(id int, displayName, bio, location string) error {
	_, err := r.db.Exec(
		`UPDATE accounts SET display_name = ?, bio = ?, location = ? WHERE id = ?`,
		displayName, bio, location, id,
	)
	return err
}

func (r *AccountRepository) Count() (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n)
	return n, err
}

// FillDemoProfile adds missing demo fields, never overwriting saved values.
func (r *AccountRepository) FillDemoProfile(id int, details map[string]string) error {
	data, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(`UPDATE accounts SET profile_details=json_patch(?,COALESCE(profile_details,'{}')) WHERE id=?`, string(data), id)
	return err
}

func (r *AccountRepository) UpdateLegacyDemoLocation(id int, oldCity, newCity, oldBio, newBio string) error {
	_, err := r.db.Exec(`UPDATE accounts SET location=CASE WHEN location=? THEN ? ELSE location END,bio=CASE WHEN bio=? AND ?<>'' THEN ? ELSE bio END WHERE id=?`, oldCity, newCity, oldBio, oldBio, newBio, id)
	return err
}

// Seed the demo gallery exactly once. Removed images are not recreated.
func (r *AccountRepository) FillDemoGallery(id int, photos []string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM account_photos WHERE account_id=? AND kind IN ('gallery','removed_gallery')`, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return tx.Commit()
	}
	for _, url := range photos {
		if _, err = tx.Exec(`INSERT INTO account_photos(account_id,url,is_main,kind) VALUES(?,?,0,'gallery')`, id, url); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Additional demo identities are selected exclusively from a seeder-owned
// registry. Never grant a demo session based on matching a legacy email.
func (r *AccountRepository) DemoOwnerEmail(index int) (string, error) {
	var email string
	e := r.db.QueryRow("SELECT a.email FROM demo_owners d JOIN accounts a ON a.id=d.account_id WHERE d.owner_index=?", index).Scan(&email)
	return email, e
}
func (r *AccountRepository) TrackDemoOwner(index, id int) error {
	_, e := r.db.Exec("INSERT INTO demo_owners(owner_index,account_id) VALUES(?,?)", index, id)
	return e
}
