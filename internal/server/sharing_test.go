package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/config"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// fakeSpacesCore is a Pocket Core that answers GET /api/v1/spaces?user= from
// a table the test changes: "Us two" (space:7) is Alice and Bob; Carol is
// only in the household.
type fakeSpacesCore struct {
	*httptest.Server
	mu      sync.Mutex
	members map[string][]string // space id -> emails
	asked   int
}

func (f *fakeSpacesCore) set(space string, emails ...string) {
	f.mu.Lock()
	f.members[space] = emails
	f.mu.Unlock()
}

func newSharingApp(t *testing.T) (*app, *fakeSpacesCore, string) {
	t.Helper()
	fc := &fakeSpacesCore{members: map[string][]string{
		"household": {"alice@example.com", "bob@example.com", "carol@example.com"},
		"space:7":   {"alice@example.com", "bob@example.com"},
	}}
	fc.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/spaces":
			who := strings.ToLower(r.URL.Query().Get("user"))
			fc.mu.Lock()
			fc.asked++
			out := []core.Space{}
			for _, id := range []string{"household", "space:7"} {
				in := false
				ms := []core.SpaceMember{}
				for _, e := range fc.members[id] {
					ms = append(ms, core.SpaceMember{Email: e, Name: strings.ToUpper(e[:1]) + strings.Split(e, "@")[0][1:]})
					in = in || e == who
				}
				if in {
					name := map[string]string{"household": "Everyone at home", "space:7": "Us two"}[id]
					out = append(out, core.Space{ID: id, Name: name, Kind: map[string]string{"household": "household", "space:7": "partner"}[id], Members: ms})
				}
			}
			fc.mu.Unlock()
			_ = json.NewEncoder(w).Encode(out)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(fc.Close)
	a := newApp(t, func(c *config.Config) { c.CoreURL, c.CoreRegistrationKey = fc.URL, "key" })
	carol := &store.User{Email: "carol@example.com", Name: "Carol", Role: "member"}
	if err := a.st.CreateUser(context.Background(), carol); err != nil {
		t.Fatal(err)
	}
	tok, _, _ := a.st.CreateAPIToken(context.Background(), carol.ID, "t")
	a.ids["Carol"] = carol.ID
	return a, fc, tok
}

func (a *app) code(auth, method, path string, body any) int {
	a.t.Helper()
	c, _, _ := a.call(auth, method, path, body)
	return c
}

func petNames(l []any) []string {
	out := []string{}
	for _, v := range l {
		out = append(out, v.(map[string]any)["name"].(string))
	}
	return out
}

func TestSharedPet(t *testing.T) {
	a, fc, carol := newSharingApp(t)
	pet := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Luna", "species": "cat", "share": "space:7"})
	id := itoa(int64(pet["id"].(float64)))
	if pet["share"] != "space:7" || pet["mine"] != true {
		t.Fatalf("created: %v", pet)
	}
	care := a.ok(a.alice, "POST", "/api/v1/care", map[string]any{"pet_id": pet["id"], "kind": "worming", "title": "Worming", "every_n": 3, "every_unit": "month", "due_on": store.Today()})
	careID := itoa(int64(care["id"].(float64)))
	private := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Rex", "species": "dog"})
	privID := itoa(int64(private["id"].(float64)))

	// Bob is in "Us two": he sees Luna (from Alice), not Rex
	if got := petNames(a.list(a.bob, "/api/v1/pets")); len(got) != 1 || got[0] != "Luna" {
		t.Fatalf("bob's pets: %v", got)
	}
	got := a.ok(a.bob, "GET", "/api/v1/pets/"+id, nil)
	if p := got["pet"].(map[string]any); p["mine"] != false || p["owner_name"] != "Alice" {
		t.Fatalf("bob sees luna as alice's: %v", p)
	}
	if c := a.code(a.bob, "GET", "/api/v1/pets/"+privID, nil); c != http.StatusNotFound {
		t.Fatalf("a private pet stays private: %d", c)
	}
	// Carol is only in the household: Luna is not hers to see
	if got := a.list(carol, "/api/v1/pets"); len(got) != 0 {
		t.Fatalf("carol's pets: %v", petNames(got))
	}
	if c := a.code(carol, "GET", "/api/v1/pets/"+id, nil); c != http.StatusNotFound {
		t.Fatalf("carol on luna: %d", c)
	}
	if c := a.code(carol, "GET", "/api/v1/care/"+careID, nil); c != http.StatusNotFound {
		t.Fatalf("carol on luna's care: %d", c)
	}
	// Bob looks after her: marks the worming done, weighs her, writes in the log
	done := a.ok(a.bob, "POST", "/api/v1/care/"+careID+"/done", map[string]any{})
	rec := done["record"].(map[string]any)
	if rec["by_name"] != "Bob" || rec["by_user_id"] == nil {
		t.Fatalf("who logged it: %v", rec)
	}
	a.ok(a.bob, "POST", "/api/v1/pets/"+id+"/weights", map[string]any{"kg": 4.2})
	note := a.ok(a.bob, "POST", "/api/v1/records", map[string]any{"pet_id": pet["id"], "title": "Sneezing", "kind": "symptom"})["record"].(map[string]any)
	noteID := itoa(int64(note["id"].(float64)))
	// Alice sees what Bob logged, with his name
	alices := a.ok(a.alice, "GET", "/api/v1/pets/"+id, nil)
	if recs := alices["records"].([]any); len(recs) != 2 || recs[0].(map[string]any)["by_name"] != "Bob" {
		t.Fatalf("alice's log of luna: %v", recs)
	}
	if ws := alices["weights"].([]any); len(ws) != 1 || ws[0].(map[string]any)["by_name"] != "Bob" {
		t.Fatalf("alice's weights of luna: %v", ws)
	}
	// Bob may not change the pet, its share, its care plan, or delete it
	for _, c := range []struct {
		m, p string
		body any
	}{
		{"PUT", "/api/v1/pets/" + id, map[string]any{"name": "Mine now"}},
		{"PUT", "/api/v1/pets/" + id, map[string]any{"share": "household"}},
		{"DELETE", "/api/v1/pets/" + id, nil},
		{"PUT", "/api/v1/care/" + careID, map[string]any{"title": "x"}},
		{"DELETE", "/api/v1/care/" + careID, nil},
		{"POST", "/api/v1/care/" + careID + "/snooze", map[string]any{"days": 3}},
		{"POST", "/api/v1/care", map[string]any{"pet_id": pet["id"], "title": "Nails", "kind": "nails", "due_on": store.Today()}},
	} {
		if code := a.code(a.bob, c.m, c.p, c.body); code != http.StatusForbidden {
			t.Fatalf("bob %s %s → %d, want 403", c.m, c.p, code)
		}
	}
	if p := a.ok(a.alice, "GET", "/api/v1/pets/"+id, nil)["pet"].(map[string]any); p["name"] != "Luna" || p["share"] != "space:7" {
		t.Fatalf("luna unchanged: %v", p)
	}
	// his own entry he may change; Alice's he may not
	a.ok(a.bob, "PUT", "/api/v1/records/"+noteID, map[string]any{"notes": "only in the morning"})
	alicesRec := a.ok(a.alice, "POST", "/api/v1/records", map[string]any{"pet_id": pet["id"], "title": "Vet visit"})["record"].(map[string]any)
	if code := a.code(a.bob, "DELETE", "/api/v1/records/"+itoa(int64(alicesRec["id"].(float64))), nil); code != http.StatusForbidden {
		t.Fatalf("bob deleting alice's entry → %d", code)
	}
	// Bob's search, widget and day find Luna too; Carol's don't
	if got := items(t, a.ok(a.bob, "GET", "/api/v1/pocket/search?q=luna", nil)); len(got) == 0 || got[0]["title"] != "Luna" {
		t.Fatalf("bob's search: %v", got)
	}
	if code, m, _ := a.call(carol, "GET", "/api/v1/pocket/search?q=luna", nil); code != 200 || len(m["items"].([]any)) != 0 {
		t.Fatalf("carol's search: %d %v", code, m)
	}
	// exports stay per person: Bob's has nothing of Luna's
	if exp := a.ok(a.bob, "GET", "/api/v1/export.json", nil); exp["pets"] != nil && len(exp["pets"].([]any)) != 0 {
		t.Fatalf("bob's export: %v", exp["pets"])
	}

	// Alice takes Bob out of the space: Luna is gone for him (on the next
	// look at Core: the event drops the cache at once, else within 30 s)
	fc.set("space:7", "alice@example.com")
	a.s.core.ForgetSpaces()
	if got := a.list(a.bob, "/api/v1/pets"); len(got) != 0 {
		t.Fatalf("bob after leaving: %v", petNames(got))
	}
	if c := a.code(a.bob, "GET", "/api/v1/pets/"+id, nil); c != http.StatusNotFound {
		t.Fatalf("bob on luna after leaving: %d", c)
	}
	if c := a.code(a.bob, "POST", "/api/v1/care/"+careID+"/done", map[string]any{}); c != http.StatusNotFound {
		t.Fatalf("bob marking done after leaving: %d", c)
	}
	// what he logged stays with Luna, with his name
	if recs := a.ok(a.alice, "GET", "/api/v1/pets/"+id, nil)["records"].([]any); len(recs) != 3 {
		t.Fatalf("luna's log after bob left: %d", len(recs))
	}
}

func TestSharedPetPrivateAndHousehold(t *testing.T) {
	a, _, carol := newSharingApp(t)
	// "" stays private, even with Core answering
	pet := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Rex", "species": "dog"})
	id := itoa(int64(pet["id"].(float64)))
	if pet["share"] != "" {
		t.Fatalf("default share: %v", pet["share"])
	}
	for _, tok := range []string{a.bob, carol} {
		if got := a.list(tok, "/api/v1/pets"); len(got) != 0 {
			t.Fatalf("private pet seen: %v", petNames(got))
		}
	}
	// a share value that is not one Core knows the shape of is refused
	if c := a.code(a.alice, "PUT", "/api/v1/pets/"+id, map[string]any{"share": "everyone"}); c != http.StatusBadRequest {
		t.Fatalf("bad share → %d", c)
	}
	// shared with everyone at home: Carol sees it now
	a.ok(a.alice, "PUT", "/api/v1/pets/"+id, map[string]any{"share": "household"})
	if got := petNames(a.list(carol, "/api/v1/pets")); len(got) != 1 || got[0] != "Rex" {
		t.Fatalf("carol, household: %v", got)
	}
	// and back to only Alice
	a.ok(a.alice, "PUT", "/api/v1/pets/"+id, map[string]any{"share": ""})
	if got := a.list(carol, "/api/v1/pets"); len(got) != 0 {
		t.Fatalf("carol after unsharing: %v", petNames(got))
	}
}

func TestSpacesRoute(t *testing.T) {
	a, _, carol := newSharingApp(t)
	m := a.ok(a.bob, "GET", "/api/v1/pocket/spaces", nil)
	ch := m["choices"].([]any)
	if len(ch) != 3 || ch[0].(map[string]any)["label"] != "Only me" || ch[2].(map[string]any)["value"] != "space:7" || ch[2].(map[string]any)["detail"] != "Alice" {
		t.Fatalf("bob's choices: %v", ch)
	}
	if ch := a.ok(carol, "GET", "/api/v1/pocket/spaces", nil)["choices"].([]any); len(ch) != 2 {
		t.Fatalf("carol's choices: %v", ch)
	}
	if c := a.code("", "GET", "/api/v1/pocket/spaces", nil); c != http.StatusUnauthorized {
		t.Fatalf("no sign-in: %d", c)
	}
	if c := a.code(a.bob, "GET", "/api/v1/pocket/backlinks?kind=pet&id=1", nil); c != http.StatusOK {
		t.Fatalf("backlinks: %d", c)
	}
}

func TestSharedPetInDailyMessage(t *testing.T) {
	a, _, _ := newSharingApp(t)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	t.Cleanup(sink.Close)
	pet := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Luna", "species": "cat", "share": "space:7"})
	a.ok(a.alice, "POST", "/api/v1/care", map[string]any{"pet_id": pet["id"], "kind": "worming", "title": "Worming", "every_n": 3, "every_unit": "month", "due_on": store.Today()})
	ctx := context.Background()
	for _, who := range []string{"Bob", "Carol"} {
		st, _ := a.st.GetSettings(ctx, a.ids[who])
		st.NotifyURL, st.NotifyFormat, st.NotifyCare = sink.URL, "json", true
		if err := a.st.SaveUserSettings(ctx, a.ids[who], st); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := a.st.GetSettings(ctx, a.ids["Bob"])
	body, sent := a.s.dailyCheck(ctx, a.ids["Bob"], st, time.Now())
	if !sent || !strings.Contains(body, "Luna: Worming — due today") {
		t.Fatalf("bob's message: %q %v", body, sent)
	}
	// once per step: the next run says nothing new
	if body, _ := a.s.dailyCheck(ctx, a.ids["Bob"], st, time.Now()); strings.Contains(body, "Worming") {
		t.Fatalf("bob told twice: %q", body)
	}
	// and Bob's run leaves Alice's own reminder alone
	if j, _ := a.st.ListCare(ctx, a.ids["Alice"], store.CareFilter{}); len(j) != 1 || j[0].NotifiedLevel != "" {
		t.Fatalf("alice's care touched: %+v", j)
	}
	st, _ = a.st.GetSettings(ctx, a.ids["Carol"])
	if body, _ := a.s.dailyCheck(ctx, a.ids["Carol"], st, time.Now()); strings.Contains(body, "Luna") {
		t.Fatalf("carol hears of luna: %q", body)
	}
}
