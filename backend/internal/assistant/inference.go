package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

// The Python service only sees the requested text and descriptive fields.
// Never serialize accounts, owner contacts, tokens or feedback events here.
type Signals struct {
	Intent        string          `json:"intent"`
	Confidence    float64         `json:"confidence"`
	Scores        map[int]float64 `json:"scores"`
	Semantic      bool            `json:"semantic"`
	Model         string          `json:"model"`
	SemanticModel string          `json:"semantic_model"`
}
type Document struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

func petDocument(p model.Pet) Document {
	d := p.Details
	text := strings.Join([]string{model.PetCategoryLabels[p.Type], d.Species, p.Breed, p.Description, d.Temperament, d.Training, d.Play, d.IdealFamily, d.Noise, d.Alone, d.Grooming, d.Walks, d.Habitat, d.SocialNeed}, ". ")
	return Document{p.ID, clip(text, 4000)}
}
func Analyze(ctx context.Context, url, text, semantic string, docs []Document) Signals {
	if url == "" {
		return Signals{}
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	if docs == nil {
		docs = []Document{}
	}
	body, err := json.Marshal(map[string]any{"text": text, "semantic_query": semantic, "documents": docs[:min(len(docs), 1000)]})
	if err != nil {
		return Signals{}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(url, "/")+"/analyze", bytes.NewReader(body))
	if err != nil {
		return Signals{}
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return Signals{}
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Signals{}
	}
	var value Signals
	const limit = 256 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &value) != nil || value.Confidence < 0 || value.Confidence > 1 {
		return Signals{}
	}
	for _, v := range value.Scores {
		if v < 0 || v > 1 {
			return Signals{}
		}
	}
	return value
}
