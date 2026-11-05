package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// Saving a pet queues pets.pet_saved on the Core outbox, with the owner's
// email and the insurance end date.
func TestPetSavedEvent(t *testing.T) {
	cfg := testConfig(t.TempDir())
	cfg.CoreURL = "http://core.invalid"
	st := openTestStore(t, cfg)
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ctx := context.Background()
	// Init creates the outbox; no Start, so nothing drains it.
	if err := s.core.Init(ctx); err != nil {
		t.Fatal(err)
	}
	u := &store.User{Email: "ana@example.com", Name: "Ana", Role: "admin"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	tok, _, _ := st.CreateAPIToken(ctx, u.ID, "t")
	ts := httptest.NewServer(s.Router())
	t.Cleanup(ts.Close)
	a := &app{t: t, url: ts.URL, s: s, st: st}

	p := a.ok(tok, "POST", "/api/v1/pets", map[string]any{"name": "Luna", "species": "dog", "insurer": "PetSure", "insured_until": "2028-03-01"})
	id := int64(num(p, "id"))
	a.ok(tok, "PUT", "/api/v1/pets/"+itoa(id), map[string]any{"insured_until": "2029-03-01"})

	rows, err := st.DB.QueryContext(ctx, `SELECT body FROM pocket_outbox ORDER BY created_at, rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []map[string]any
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		var ev struct {
			Topic, Subject string
			Payload        map[string]any
		}
		if err := json.Unmarshal(b, &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Topic != "pets.pet_saved" {
			continue
		}
		if ev.Subject != "pet:"+itoa(id) {
			t.Errorf("subject = %q", ev.Subject)
		}
		got = append(got, ev.Payload)
	}
	if len(got) != 2 {
		t.Fatalf("pet_saved events = %d, want 2 (create and update)", len(got))
	}
	for i, want := range []string{"2028-03-01", "2029-03-01"} {
		p := got[i]
		if p["insured_until"] != want || p["name"] != "Luna" || p["insurer"] != "PetSure" || p["user_email"] != "ana@example.com" || int64(p["pet_id"].(float64)) != id {
			t.Errorf("event %d payload = %v", i, p)
		}
	}
}
