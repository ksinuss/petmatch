package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAnalyzeOnlySendsTextAndPublicDescriptions(t *testing.T) {
	p := fixtures()[0]
	p.OwnerID, p.OwnerName, p.OwnerAvatar = 987654, "SECRET OWNER", "SECRET AVATAR"
	p.Photos = []string{"SECRET URL"}
	p.Details.Health, p.Details.Medication = "SECRET HISTORY", "SECRET MEDICATION"
	p.Description, p.Details.Play = "Очень ласковый", "Любит мячики"
	pool := Pool{
		Entries: []Candidate{{
			Pet: p, Saved: true, Base: 77, Reasons: []string{"SECRET EVENT"},
			Warnings: []string{"SECRET WARNING"},
		}},
		Household: Lifestyle{Housing: "SECRET HOUSING"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/analyze" ||
			r.Header.Get("Content-Type") != "application/json" || len(r.Header.Values("Authorization")) > 0 {
			t.Errorf("unexpected inference request %v %v %v", r.Method, r.URL, r.Header)
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if bytes.Contains(raw, []byte("SECRET")) || bytes.Contains(raw, []byte("987654")) {
			t.Error("account, events, or medical data exposed to classifier")
		}
		var payload struct {
			Text      string     `json:"text"`
			Query     string     `json:"semantic_query"`
			Documents []Document `json:"documents"`
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(&payload); err != nil || payload.Text != "Ещё" ||
			payload.Query != "Любит играть" || len(payload.Documents) != 1 {
			t.Errorf("unexpected inference body %s, error %v", raw, err)
			return
		}
		doc := payload.Documents[0]
		if doc.ID != p.ID || !strings.Contains(doc.Text, p.Description) || !strings.Contains(doc.Text, p.Details.Play) {
			t.Errorf("missing public features: %+v", doc)
		}
		fmt.Fprint(w, `{"intent":"show_more","confidence":0.92,"semantic":true,"scores":{"1":0.84},"model":"tfidf-lr-ru-v1","semantic_model":"lsa"}`)
	}))
	defer srv.Close()
	got := Analyze(context.Background(), srv.URL+"/", "Ещё", "Любит играть", pool.Documents())
	if got.Intent != "show_more" || got.Confidence != .92 || !got.Semantic || got.Scores[1] != .84 ||
		got.Model != "tfidf-lr-ru-v1" || got.SemanticModel != "lsa" {
		t.Fatalf("ML answer was not decoded: %+v", got)
	}
}

func TestAnalyzeRejectsInvalidSignals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"unavailable", 503, `{"intent":"recommend_pet","confidence":1}`},
		{"trailing data", 200, `{"intent":"recommend_pet","confidence":1}garbage`},
		{"truncated", 200, `{"intent":"recommend_pet","confidence":1`},
		{"wrong type", 200, `{"confidence":"0.5"}`},
		{"low confidence", 200, `{"confidence":-0.01}`},
		{"high confidence", 200, `{"confidence":1.1}`},
		{"negative score", 200, `{"semantic":true,"scores":{"1":-1}}`},
		{"oversized score", 200, `{"semantic":true,"scores":{"1":1.01}}`},
		{"invalid ID", 200, `{"scores":{"pet":1}}`},
		{"oversized payload", 200, `{"model":"` + strings.Repeat("x", 256<<10) + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			if got := Analyze(context.Background(), srv.URL, "Ищу кошку", "", nil); !reflect.DeepEqual(got, Signals{}) {
				t.Errorf("invalid output accepted: %+v", got)
			}
		})
	}
}

func TestAnalyzeRespectsEarlierDeadlineAndKeepsLocalResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		// Deadline also has to interrupt an in-progress read of the response.
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			fmt.Fprint(w, `{"intent":"care_advice","confidence":1,"model":"late"}`)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	r, st := Answer(ctx, Config{Provider: "local", MLURL: srv.URL}, msg("Ищу кошку"), State{}, selectionPool())
	if ctx.Err() != context.DeadlineExceeded || r.IntentModel != "" || st.Hard.Filters.Type != "cat" || len(r.Pets) != 3 {
		t.Fatalf("timeout lost local selection: err=%v, result=%+v", ctx.Err(), r)
	}
}

func TestClassifierCannotAuthorizeAdoptionOrReset(t *testing.T) {
	for _, intent := range []string{"prepare_request", "reset_search"} {
		t.Run(intent, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"intent":%q,"confidence":1,"model":"misleading"}`, intent)
			}))
			defer srv.Close()
			prev := State{Hard: SearchInput{Filters: Filters{Type: "cat"}}, ExcludedIDs: []int{1}, Last: []int{2}}
			r, st := Answer(context.Background(), Config{Provider: "local", MLURL: srv.URL}, msg("Пожалуйста"), prev, selectionPool())
			if r.IntentModel != "misleading" || st.Action == intent || st.Hard.Filters.Type != "cat" ||
				!reflect.DeepEqual(st.ExcludedIDs, []int{1}) || r.ConfirmationPetID != 0 || len(r.Pets) == 0 {
				t.Fatalf("prediction changed state or prepared request: %+v %+v", st, r)
			}
			for _, tool := range r.Tools {
				if tool.Name == "prepare_adoption_request" {
					t.Fatal("classifier triggered a request without user intent")
				}
			}
		})
	}
}

func TestOllamaNativeSearchUsesLocalProtocolAndServerFacts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || len(r.Header.Values("Authorization")) > 0 {
			t.Errorf("unexpected Ollama endpoint or auth header: %v %v %v", r.Method, r.URL, r.Header)
		}
		var req struct {
			Model    string            `json:"model"`
			Provider json.RawMessage   `json:"provider"`
			Messages []providerMessage `json:"messages"`
			Tools    []json.RawMessage `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Provider != nil ||
			req.Model != "qwen3:14b" || len(req.Tools) == 0 || len(req.Messages) < 2 {
			t.Errorf("invalid local model request, model=%q provider=%s err=%v", req.Model, req.Provider, err)
			w.WriteHeader(400)
			return
		}
		if strings.Count(req.Messages[0].Content, "/no_think") != 1 {
			t.Error("Qwen system flag missing or duplicated")
		}
		switch len(req.Messages) {
		case 2:
			toolReply(w, providerCall("find", "search_pets", `{"filters":{"type":"cat"}}`))
		case 4:
			checkToolMessage(t, req.Messages, "find")
			raw := req.Messages[3].Content
			if !strings.Contains(raw, "Мия") || strings.Contains(raw, "Рич") {
				t.Errorf("native tool returned a card outside the eligible pool: %s", raw)
			}
			finalReply(w)
		default:
			t.Error("unexpected extra model round")
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	for _, key := range []string{"", "cloud-key-should-stay-private"} {
		cfg := Config{Provider: "ollama", BaseURL: srv.URL + "/v1/", Model: "qwen3:14b", Key: key, Timeout: 2 * time.Second}
		r, state := Answer(context.Background(), cfg, msg("Ищу кошку"), State{}, selectionPool())
		if r.Provider != "ollama" || r.Mode != "agent" || len(r.Tools) != 1 || r.Tools[0].Name != "search_pets" ||
			r.Tools[0].Status != "ok" || len(r.Pets) != 3 || !reflect.DeepEqual(state.Last, []int{1, 2, 4}) ||
			strings.Contains(r.Answer, "999") || r.ConfirmationPetID != 0 {
			t.Fatalf("native tool search was bypassed or trusted invented facts: %+v", r)
		}
	}
}

func TestClassifierHintThresholdOnAmbiguousUtterance(t *testing.T) {
	for _, tc := range []struct {
		conf float64
		want string
	}{
		{.599, "clarify"},
		{.60, "recommend_pet"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"intent":"recommend_pet","model":"test","confidence":%g}`, tc.conf)
		}))
		r, state := Answer(context.Background(), Config{Provider: "local", MLURL: srv.URL}, msg("Кто мне по душе?"), State{}, selectionPool())
		srv.Close()
		if r.IntentModel != "test" || state.Action != tc.want {
			t.Errorf("confidence %v: got action %q, want %q", tc.conf, state.Action, tc.want)
		}
	}
}
