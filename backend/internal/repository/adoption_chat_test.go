package repository_test

import (
	"errors"
	"testing"

	"github.com/tkachevamaria/petmatch/backend/internal/database"
	"github.com/tkachevamaria/petmatch/backend/internal/repository"
)

func TestRequestChatRepairAndAuthorization(t *testing.T) {
	db, err := database.InitDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"INSERT INTO accounts(email,password_hash,role,display_name) VALUES('o@test','x','shelter','Owner'),('u@test','x','user','User'),('s@test','x','user','Other')",
		"INSERT INTO pets(owner_id,name,type,adoption_mode) VALUES(1,'Open','cat','open'),(1,'Strict','cat','strict')",
		"INSERT INTO adoption_requests(user_id,pet_id,mode) VALUES(2,1,'open'),(2,2,'strict')",
		"INSERT INTO matches(user_id,pet_id) VALUES(2,2)",
	} {
		if _, err = db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	repo := repository.NewAdoptionRepository(db)
	// Open request exists but the old version never created its chat.
	rows, err := repo.List(2)
	if err != nil {
		t.Fatal(err)
	}
	var sawOpen bool
	for _, a := range rows {
		if a.ID == 1 {
			sawOpen = true
			if !a.ChatAvailable || a.MatchID != 0 {
				t.Fatalf("old open application: %+v", a)
			}
		}
	}
	if !sawOpen {
		t.Fatal("missing open application")
	}
	a, err := repo.OpenChat(2, 1)
	if err != nil || a.MatchID == 0 {
		t.Fatalf("open: %+v %v", a, err)
	}
	b, err := repo.OpenChat(1, 1)
	if err != nil || b.MatchID != a.MatchID {
		t.Fatalf("same chat: %+v %v", b, err)
	}
	if _, err = repo.OpenChat(3, 1); err == nil {
		t.Fatal("stranger obtained chat")
	}
	if _, err = repo.OpenChat(2, 2); !errors.Is(err, repository.ErrChatUnavailable) {
		t.Fatalf("protected: %v", err)
	}
	if _, err = repo.OpenChat(1, 2); !errors.Is(err, repository.ErrChatUnavailable) {
		t.Fatalf("owner bypass: %v", err)
	}
	if _, err = repo.Change(1, 2, "approved"); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.OpenChat(2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Change(1, 1, "declined"); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.OpenChat(2, 1); !errors.Is(err, repository.ErrChatUnavailable) {
		t.Fatalf("declined: %v", err)
	}
}
