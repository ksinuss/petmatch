package database

import (
	"database/sql"
	"fmt"
	"log"
)

// Migrate создаёт таблицы, если их ещё нет. Схема описана в docs/ARCHITECTURE.md.
func Migrate(db *sql.DB) error {
	queries := []string{
		// Аккаунты. role: user | shelter
		`CREATE TABLE IF NOT EXISTS accounts (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			email         TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			role          TEXT NOT NULL,
			display_name  TEXT NOT NULL,
			bio           TEXT,
			location      TEXT
		);`,

		// Питомцы. adoption_mode: open | strict
		`CREATE TABLE IF NOT EXISTS pets (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id      INTEGER NOT NULL,
			name          TEXT NOT NULL,
			type          TEXT NOT NULL,
			breed         TEXT,
			age           INTEGER,
			description   TEXT,
			adoption_mode TEXT DEFAULT 'open',
			status        TEXT DEFAULT 'available',
			FOREIGN KEY (owner_id) REFERENCES accounts(id)
		);`,

		`CREATE TABLE IF NOT EXISTS pet_photos (
			id     INTEGER PRIMARY KEY AUTOINCREMENT,
			pet_id INTEGER NOT NULL,
			url    TEXT NOT NULL,
			FOREIGN KEY (pet_id) REFERENCES pets(id)
		);`,

		`CREATE TABLE IF NOT EXISTS account_photos (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL,
			url        TEXT NOT NULL,
			is_main    INTEGER DEFAULT 0,
			FOREIGN KEY (account_id) REFERENCES accounts(id)
		);`,

		// Свайпы пользователя по питомцам.
		`CREATE TABLE IF NOT EXISTS swipes (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id    INTEGER NOT NULL,
			pet_id     INTEGER NOT NULL,
			is_like    INTEGER NOT NULL,
			created_at TEXT DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES accounts(id),
			FOREIGN KEY (pet_id) REFERENCES pets(id),
			UNIQUE(user_id, pet_id)
		);`,

		// Свайпы владельца по пользователям (для режима strict).
		`CREATE TABLE IF NOT EXISTS owner_swipes (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id   INTEGER NOT NULL,
			user_id    INTEGER NOT NULL,
			pet_id     INTEGER NOT NULL,
			is_like    INTEGER NOT NULL,
			created_at TEXT DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (owner_id) REFERENCES accounts(id),
			FOREIGN KEY (user_id)  REFERENCES accounts(id),
			FOREIGN KEY (pet_id)   REFERENCES pets(id),
			UNIQUE(owner_id, user_id, pet_id)
		);`,

		// Мэтчи: пара "пользователь — питомец". Уникальна, чтобы не плодить дубли.
		`CREATE TABLE IF NOT EXISTS matches (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id    INTEGER NOT NULL,
			pet_id     INTEGER NOT NULL,
			created_at TEXT DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES accounts(id),
			FOREIGN KEY (pet_id)  REFERENCES pets(id)
		);`,

		`CREATE TABLE IF NOT EXISTS messages (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			match_id    INTEGER NOT NULL,
			sender_id   INTEGER NOT NULL,
			receiver_id INTEGER NOT NULL,
			text        TEXT NOT NULL,
			created_at  TEXT DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (match_id)    REFERENCES matches(id),
			FOREIGN KEY (sender_id)   REFERENCES accounts(id),
			FOREIGN KEY (receiver_id) REFERENCES accounts(id)
		);`,

		`CREATE TABLE IF NOT EXISTS user_preferences (
			id                 INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id            INTEGER NOT NULL UNIQUE,
			preferred_type     TEXT,
			min_age            INTEGER,
			max_age            INTEGER,
			preferred_breed    TEXT,
			preferred_location TEXT,
			FOREIGN KEY (user_id) REFERENCES accounts(id)
		);`,

		`CREATE TABLE IF NOT EXISTS adoption_requests (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            user_id INTEGER NOT NULL,
            pet_id INTEGER NOT NULL,
            status TEXT NOT NULL DEFAULT 'new',
            note TEXT,
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
            updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
            FOREIGN KEY (user_id) REFERENCES accounts(id),
            FOREIGN KEY (pet_id) REFERENCES pets(id),
            UNIQUE(user_id, pet_id)
        );`,

		`CREATE TABLE IF NOT EXISTS ai_sessions (
            user_id INTEGER PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
            revision INTEGER NOT NULL, content TEXT NOT NULL DEFAULT '{}');`,
		`CREATE TABLE IF NOT EXISTS demo_owners (
 owner_index INTEGER PRIMARY KEY,account_id INTEGER UNIQUE NOT NULL REFERENCES accounts(id));`,
		`CREATE TABLE IF NOT EXISTS favorites (
            id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES accounts(id),
            pet_id INTEGER NOT NULL REFERENCES pets(id), at_ms INTEGER NOT NULL, muted INTEGER NOT NULL DEFAULT 0,
            UNIQUE(user_id,pet_id))`,
		`CREATE TABLE IF NOT EXISTS recommendation_impressions (
            id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES accounts(id),
            pet_id INTEGER NOT NULL REFERENCES pets(id), at_ms INTEGER NOT NULL, algorithm TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_recent ON recommendation_impressions(user_id,id DESC)`,
		`CREATE TABLE IF NOT EXISTS profile_views (
            user_id INTEGER NOT NULL REFERENCES accounts(id),pet_id INTEGER NOT NULL REFERENCES pets(id),
            at_ms INTEGER NOT NULL,PRIMARY KEY(user_id,pet_id))`,
		`CREATE TABLE IF NOT EXISTS skip_reasons (
            swipe_id INTEGER PRIMARY KEY REFERENCES swipes(id) ON DELETE CASCADE,
            reason TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS muted_likes (
            user_id INTEGER NOT NULL REFERENCES accounts(id),pet_id INTEGER NOT NULL REFERENCES pets(id),
            PRIMARY KEY(user_id,pet_id))`,
		`CREATE VIEW IF NOT EXISTS active_likes AS
            SELECT u.user_id,u.pet_id FROM (SELECT user_id,pet_id FROM swipes WHERE is_like=1
            UNION SELECT user_id,pet_id FROM adoption_requests) u
            WHERE NOT EXISTS (SELECT 1 FROM muted_likes m WHERE m.user_id=u.user_id AND m.pet_id=u.pet_id)`,
		`CREATE INDEX IF NOT EXISTS idx_adoption_pet ON adoption_requests(pet_id, status);`,
		`CREATE INDEX IF NOT EXISTS idx_adoption_user ON adoption_requests(user_id, created_at);`,

		`CREATE INDEX IF NOT EXISTS idx_swipes_positive_pet ON swipes(pet_id,user_id) WHERE is_like=1;`,

		`CREATE INDEX IF NOT EXISTS idx_pets_owner     ON pets(owner_id);`,
		`CREATE INDEX IF NOT EXISTS idx_pet_photos_pet ON pet_photos(pet_id);`,
		`CREATE INDEX IF NOT EXISTS idx_messages_match ON messages(match_id);`,
	}

	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("migration: %w", err)
		}
	}

	// Additive migrations: existing Docker volumes remain usable.
	for _, col := range []struct{ table, name, decl string }{
		{"pets", "details", "TEXT NOT NULL DEFAULT '{}'"},
		{"accounts", "profile_details", "TEXT NOT NULL DEFAULT '{}'"},
		{"account_photos", "kind", "TEXT NOT NULL DEFAULT 'avatar'"},
		{"adoption_requests", "mode", "TEXT NOT NULL DEFAULT ''"},
	} {
		rows, err := db.Query("PRAGMA table_info(" + col.table + ")")
		if err != nil {
			return err
		}
		found := false
		for rows.Next() {
			var cid, nn, pk int
			var name, typ string
			var def any
			if err := rows.Scan(&cid, &name, &typ, &nn, &def, &pk); err != nil {
				rows.Close()
				return err
			}
			if name == col.name {
				found = true
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if !found {
			if _, err = db.Exec("ALTER TABLE " + col.table + " ADD COLUMN " + col.name + " " + col.decl); err != nil {
				return err
			}
		}
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_account_photos_kind ON account_photos(account_id,kind,id)`); err != nil {
		return err
	}
	// Reconnect old applications and likes with the unified workflow.
	if _, err := db.Exec(`INSERT OR IGNORE INTO adoption_requests(user_id,pet_id,mode) SELECT s.user_id,s.pet_id,p.adoption_mode FROM swipes s JOIN pets p ON p.id=s.pet_id WHERE s.is_like=1 AND p.owner_id<>s.user_id`); err != nil {
		return err
	}
	if _, err := db.Exec(`UPDATE adoption_requests SET mode=COALESCE((SELECT adoption_mode FROM pets WHERE pets.id=adoption_requests.pet_id),'open') WHERE mode=''`); err != nil {
		return err
	}
	// Старые подтверждения владельца в owner_swipes сохраняют доступ к чату.
	if _, err := db.Exec(`UPDATE adoption_requests SET status='approved' WHERE mode='strict' AND status IN ('new','review') AND EXISTS(SELECT 1 FROM owner_swipes os JOIN pets p ON p.id=os.pet_id WHERE os.user_id=adoption_requests.user_id AND os.pet_id=adoption_requests.pet_id AND os.owner_id=p.owner_id AND os.is_like=1)`); err != nil {
		return err
	}

	// Уникальный индекс может не создаться на старой БД с дублями — это не фатально.
	if _, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_matches_user_pet ON matches(user_id, pet_id);`); err != nil {
		log.Println("warning: unique index on matches not created:", err)
	}

	if _, err := db.Exec(`INSERT INTO matches(user_id,pet_id) SELECT ar.user_id,ar.pet_id FROM adoption_requests ar JOIN pets p ON p.id=ar.pet_id WHERE ar.status<>'declined' AND (ar.mode='open' OR ar.status IN ('approved','meeting','adopted')) AND NOT EXISTS(SELECT 1 FROM matches m WHERE m.user_id=ar.user_id AND m.pet_id=ar.pet_id)`); err != nil {
		return err
	}
	return nil
}
