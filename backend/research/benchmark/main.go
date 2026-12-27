// Command benchmark evaluates the actual Go engines on isolated JSONL cases.
// Nothing here connects to a user database or alters application settings.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
	rec "github.com/tkachevamaria/petmatch/backend/internal/recommendation"
	old "github.com/tkachevamaria/petmatch/backend/research/legacy"
	"os"
	"time"
)

type action struct {
	ID   int `json:"pet_id"`
	User int `json:"user_id"`
	Like bool
	At   int64
}
type sample struct {
	ID                 string `json:"case_id"`
	User               int    `json:"user_id"`
	Profile            map[string]string
	Location           string
	Candidates         []int
	History, Community []action
	Now                int64
	OnlyFirst          bool `json:"only_first"`
}
type report struct {
	ID   string  `json:"case_id"`
	Old  []int   `json:"order39"`
	New  []int   `json:"order40"`
	US39 float64 `json:"us39"`
	US40 float64 `json:"us40"`
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	file := flag.String("catalog", "research/recommendations/data/catalog.json", "catalog of demo animals")
	flag.Parse()
	raw, err := os.ReadFile(*file)
	check(err)
	var pets []model.Pet
	check(json.Unmarshal(raw, &pets))
	catalog := map[int]model.Pet{}
	for _, p := range pets {
		catalog[p.ID] = p
	}
	pet := func(id int) model.Pet {
		p, ok := catalog[id]
		if !ok {
			panic(fmt.Sprintf("unknown pet %d", id))
		}
		return p
	}
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(make([]byte, 65536), 8<<20)
	out := json.NewEncoder(os.Stdout)
	for lines.Scan() {
		var c sample
		check(json.Unmarshal(lines.Bytes(), &c))
		a := rec.Input{OnlyFirst: c.OnlyFirst, UserID: c.User, Profile: c.Profile, Location: c.Location, Now: time.Unix(c.Now, 0), ImpressionCount: len(c.History)}
		for _, id := range c.Candidates {
			a.Candidates = append(a.Candidates, pet(id))
		}
		b := old.Input{UserID: c.User, Profile: c.Profile, Location: c.Location, Candidates: a.Candidates}
		for _, h := range c.History {
			k := "skip"
			if h.Like {
				k = "like"
			}
			a.Events = append(a.Events, rec.Event{Pet: pet(h.ID), Kind: k, At: time.Unix(h.At, 0)})
			b.History = append(b.History, old.HistoryItem{Pet: pet(h.ID), Like: h.Like})
		}
		for i := len(c.History) - 1; i >= 0 && len(a.Recent) < 10; i-- {
			a.Recent = append(a.Recent, pet(c.History[i].ID))
		}
		for _, f := range c.Community {
			a.Community = append(a.Community, rec.Feedback{UserID: f.User, PetID: f.ID, Like: f.Like})
			b.Community = append(b.Community, old.Feedback{UserID: f.User, PetID: f.ID, Like: f.Like})
		}
		r := report{ID: c.ID, Old: []int{}, New: []int{}}
		start := time.Now()
		first := old.Recommend(b)
		r.US39 = float64(time.Since(start)) / 1e3
		start = time.Now()
		second := rec.Recommend(a)
		r.US40 = float64(time.Since(start)) / 1e3
		for _, p := range first.Items {
			r.Old = append(r.Old, p.ID)
			if c.OnlyFirst {
				break
			}
		}
		for _, p := range second.Items {
			r.New = append(r.New, p.ID)
			if c.OnlyFirst {
				break
			}
		}
		check(out.Encode(r))
	}
	check(lines.Err())
}
