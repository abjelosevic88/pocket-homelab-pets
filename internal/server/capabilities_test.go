package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/config"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// fakeCapCore is a Pocket Core that vouches for link tokens
// pcx_<alice|bob>_<search|day|widget|capture|read|write> from Pocket Hub
// and remembers the manifest Pets registers with.
type fakeCapCore struct {
	*httptest.Server
	mu       sync.Mutex
	manifest map[string]any
}

func newCapApp(t *testing.T) (*app, *fakeCapCore) {
	t.Helper()
	fc := &fakeCapCore{}
	scopes := map[string]string{"search": core.ScopeSearch, "day": core.ScopeDay, "widget": core.ScopeWidget, "capture": core.ScopeCapture,
		"read": "pets:read", "write": "pets:write"}
	fc.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/apps/register":
			var m map[string]any
			_ = json.NewDecoder(r.Body).Decode(&m)
			fc.mu.Lock()
			fc.manifest = m
			fc.mu.Unlock()
			io.WriteString(w, `{}`)
		case "/api/v1/auth/introspect":
			var in struct{ Token string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			parts := strings.Split(in.Token, "_")
			if len(parts) != 3 || parts[0] != "pcx" || scopes[parts[2]] == "" {
				io.WriteString(w, `{"active":false}`)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "kind": "delegated", "audience": "pets", "scope": scopes[parts[2]],
				"user": map[string]any{"id": 1, "sub": parts[1] + "@example.com", "email": parts[1] + "@example.com", "name": parts[1], "role": "member"},
				"app":  map[string]any{"id": 9, "slug": "hub", "name": "Pocket Hub"}})
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(fc.Close)
	return newApp(t, func(c *config.Config) { c.CoreURL, c.CoreRegistrationKey = fc.URL, "key" }), fc
}

// items are the rows of a capability answer.
func items(t *testing.T, m map[string]any) []map[string]any {
	t.Helper()
	l, ok := m["items"].([]any)
	if !ok {
		t.Fatalf("no items list in %v", m)
	}
	out := []map[string]any{}
	for _, v := range l {
		out = append(out, v.(map[string]any))
	}
	return out
}

// item finds the row with that title.
func item(t *testing.T, m map[string]any, title string) map[string]any {
	t.Helper()
	for _, it := range items(t, m) {
		if it["title"] == title {
			return it
		}
	}
	t.Fatalf("no %q in %v", title, m["items"])
	return nil
}

func TestPocketSearch(t *testing.T) {
	a := newApp(t, nil)
	ids := a.seed(a.alice)
	res := a.ok(a.alice, "GET", "/api/v1/pocket/search?q=rex", nil)
	all := items(t, res)
	if len(all) != 3 || all[0]["kind"] != "pet" || all[0]["title"] != "Rex" || all[0]["id"] != "pet:"+ids["pet"] || all[0]["url"] != "/pets/"+ids["pet"] ||
		all[0]["snippet"] != "Dog · 6 years" && all[0]["snippet"] != "Dog · 5 years" {
		t.Fatalf("the pet leads what its name finds: %v", all)
	}
	care := item(t, res, "Rabies vaccine")
	if care["kind"] != "care" || care["url"] != "/care/"+ids["care"] || care["date"] != store.AddDays(store.Today(), 3) || care["snippet"] != "Rex · Vaccine · In 3 days" {
		t.Fatalf("care: %v", care)
	}
	rec := item(t, res, "Check-up")
	if rec["kind"] != "record" || rec["url"] != "/log/"+ids["record"] || rec["date"] != store.Today() || rec["snippet"] != "Rex · Vet visit" {
		t.Fatalf("log entry: %v", rec)
	}
	// a title that has the words comes before what only belongs to the pet
	a.ok(a.alice, "PUT", "/api/v1/pets/"+ids["pet"], map[string]any{"microchip": "985112003456789", "notes": "afraid of the vaccine needle"})
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=vaccine", nil)); len(got) != 2 || got[0]["title"] != "Rabies vaccine" || got[1]["title"] != "Rex" ||
		got[1]["snippet"] != "Dog · "+strings.TrimPrefix(all[0]["snippet"].(string), "Dog · ")+" · Notes: afraid of the vaccine needle" {
		t.Fatalf("vaccine: %v", got)
	}
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=98511", nil)); len(got) != 1 || !strings.HasSuffix(got[0]["snippet"].(string), "Microchip: 985112003456789") {
		t.Fatalf("by microchip: %v", got)
	}
	vet := item(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=dr.+vet", nil), "Dr. Vet")
	if vet["kind"] != "vet" || vet["url"] != "/pros/"+ids["pro"] || vet["snippet"] != "Vet · 123" {
		t.Fatalf("vet: %v", vet)
	}
	sitter := a.ok(a.alice, "POST", "/api/v1/pros", map[string]any{"name": "Ana", "role": "sitter"})
	if it := item(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=ana", nil), "Ana"); it["kind"] != "helper" || it["url"] != "/pros/"+id(sitter) || it["snippet"] != "Sitter" {
		t.Fatalf("sitter: %v", it)
	}
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=rex&limit=1", nil)); len(got) != 1 || got[0]["kind"] != "pet" {
		t.Fatalf("limit 1: %v", got)
	}
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=", nil)); len(got) != 0 {
		t.Fatalf("no words: %v", got)
	}
	// another person's pets, care, log and vets never appear
	for _, q := range []string{"rex", "vaccine", "check", "vet", "ana"} {
		if got := items(t, a.ok(a.bob, "GET", "/api/v1/pocket/search?q="+q, nil)); len(got) != 0 {
			t.Fatalf("bob finds alice's %q: %v", q, got)
		}
	}
	a.expect(401, "", "GET", "/api/v1/pocket/search?q=rex", nil)
}

func TestPocketDay(t *testing.T) {
	a := newApp(t, nil)
	ids := a.seed(a.alice)
	today := store.Today()
	born, _ := store.ParseDate(today)
	mia := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Mia", "species": "cat", "born_on": born.AddDate(-4, 0, 0).Format("2006-01-02")})
	limp := a.ok(a.alice, "POST", "/api/v1/records", map[string]any{"pet_id": n(id(mia)), "kind": "symptom", "title": "Limping", "notes": "front left leg",
		"pro_id": n(ids["pro"])})["record"].(map[string]any)
	a.ok(a.alice, "POST", "/api/v1/records", map[string]any{"pet_id": n(ids["pet"]), "kind": "purchase", "title": "Food 10 kg", "cost": 6900, "money": false})
	a.ok(a.alice, "POST", "/api/v1/records", map[string]any{"pet_id": n(ids["pet"]), "kind": "other", "title": "Yesterday's walk", "date": store.AddDays(today, -1)})
	a.ok(a.alice, "POST", "/api/v1/pets/"+ids["pet"]+"/weights", map[string]any{"kg": 21.0, "weighed_on": store.AddDays(today, -30)})

	day := a.ok(a.alice, "GET", "/api/v1/pocket/day/"+today, nil)
	if day["date"] != today || day["summary"] != "2 log entries for Mia and Rex; Rex weighed; Mia's birthday" || len(items(t, day)) != 4 {
		t.Fatalf("day: %v", day)
	}
	visit := item(t, day, "Rex: Check-up")
	if visit["id"] != "record:"+ids["record"] || visit["kind"] != "vet visit" || num(visit, "amount") != 4500 || visit["currency"] != "EUR" || visit["url"] != "/log/"+ids["record"] {
		t.Fatalf("vet visit: %v", visit)
	}
	if it := item(t, day, "Mia: Limping"); it["kind"] != "symptom" || it["sub"] != "Dr. Vet" || it["note"] != "front left leg" || it["amount"] != nil || it["url"] != "/log/"+id(limp) {
		t.Fatalf("symptom: %v", it)
	}
	if it := item(t, day, "Rex weighed 21.5 kg"); it["kind"] != "weight" || it["sub"] != "0.5 kg more than last time" || it["url"] != "/pets/"+ids["pet"] {
		t.Fatalf("weight: %v", it)
	}
	if it := item(t, day, "Mia's birthday"); it["kind"] != "birthday" || it["sub"] != "4 years old" || it["url"] != "/pets/"+id(mia) {
		t.Fatalf("birthday: %v", it)
	}
	// the person's own unit
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"weight_unit": "lb"})
	item(t, a.ok(a.alice, "GET", "/api/v1/pocket/day/"+today, nil), "Rex weighed 47.4 lb")
	// a day with nothing, and somebody else's day
	if d := a.ok(a.alice, "GET", "/api/v1/pocket/day/2019-03-04", nil); d["summary"] != nil || len(items(t, d)) != 0 {
		t.Fatalf("an empty day: %v", d)
	}
	if d := a.ok(a.bob, "GET", "/api/v1/pocket/day/"+today+"?tz=Europe/Sarajevo", nil); d["summary"] != nil || len(items(t, d)) != 0 {
		t.Fatalf("bob sees alice's day: %v", d)
	}
	a.expect(400, a.alice, "GET", "/api/v1/pocket/day/yesterday", nil)
	// the old route still answers as before, the purchase included
	if old := a.ok(a.alice, "GET", "/api/v1/day/"+today, nil); len(old["records"].([]any)) != 3 || len(old["weights"].([]any)) != 1 || len(old["birthdays"].([]any)) != 1 {
		t.Fatalf("/day changed: %v", old)
	}
}

func TestPocketWidget(t *testing.T) {
	a := newApp(t, nil)
	// nobody to look after: nothing to show
	if w := a.ok(a.bob, "GET", "/api/v1/pocket/widget", nil); w["line"] != nil || w["metrics"] != nil || len(items(t, w)) != 0 {
		t.Fatalf("without pets: %v", w)
	}
	ids := a.seed(a.alice)
	today := store.Today()
	late := a.ok(a.alice, "POST", "/api/v1/care", map[string]any{"pet_id": n(ids["pet"]), "kind": "flea_tick", "title": "Flea and tick", "every_n": 1, "every_unit": "month",
		"due_on": store.AddDays(today, -3)})
	a.ok(a.alice, "POST", "/api/v1/care", map[string]any{"pet_id": n(ids["pet"]), "kind": "nails", "title": "Rex's nails", "every_n": 6, "every_unit": "week", "due_on": today})
	a.ok(a.alice, "POST", "/api/v1/care", map[string]any{"pet_id": n(ids["pet"]), "kind": "checkup", "title": "Check-up", "every_n": 1, "every_unit": "year",
		"due_on": store.AddDays(today, 40)})
	w := a.ok(a.alice, "GET", "/api/v1/pocket/widget", nil)
	if w["line"] != "1 overdue, 1 due today, 1 due soon" || w["url"] != "/care" {
		t.Fatalf("widget: %v", w)
	}
	ms := w["metrics"].([]any)
	for i, want := range [][2]string{{"Overdue", "1"}, {"Due today", "1"}, {"Due soon", "1"}} {
		if m := ms[i].(map[string]any); len(ms) != 3 || m["label"] != want[0] || m["value"] != want[1] {
			t.Fatalf("metrics: %v", ms)
		}
	}
	rows := items(t, w)
	if len(rows) != 3 || rows[0]["title"] != "Rex: Flea and tick" || rows[0]["detail"] != "3 days overdue" || rows[0]["url"] != "/care/"+id(late) || rows[0]["id"] != "care:"+id(late) ||
		rows[1]["title"] != "Rex's nails" || rows[1]["detail"] != "Due today" || rows[2]["title"] != "Rex: Rabies vaccine" || rows[2]["detail"] != "In 3 days" {
		t.Fatalf("late first, then the soonest: %v", rows)
	}
	// pets, and nothing that needs doing
	a.ok(a.bob, "POST", "/api/v1/pets", map[string]any{"name": "Tom", "species": "cat"})
	if w := a.ok(a.bob, "GET", "/api/v1/pocket/widget", nil); w["line"] != "Nothing needs doing right now" || len(items(t, w)) != 0 || len(w["metrics"].([]any)) != 3 {
		t.Fatalf("bob's widget: %v", w)
	}
}

// capture posts a quick line and returns the answer.
func capture(a *app, tok, requestID, text string, more map[string]any) (int, map[string]any) {
	body := map[string]any{"request_id": requestID, "kind": "record", "text": text}
	for k, v := range more {
		body[k] = v
	}
	code, m, _ := a.call(tok, "POST", "/api/v1/pocket/capture", body)
	return code, m
}

// logOf is a person's whole health log.
func (a *app) logOf(tok string) []map[string]any {
	a.t.Helper()
	out := []map[string]any{}
	for _, r := range a.ok(tok, "GET", "/api/v1/records", nil)["records"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func TestPocketCapture(t *testing.T) {
	a := newApp(t, nil)
	keep := func(tok, requestID, text string, more map[string]any) map[string]any {
		t.Helper()
		code, m := capture(a, tok, requestID, text, more)
		if code != 201 {
			t.Fatalf("capture %q → %d %v", text, code, m)
		}
		return a.ok(tok, "GET", "/api/v1/records/"+strings.TrimPrefix(m["id"].(string), "record:"), nil)["record"].(map[string]any)
	}
	refuse := func(tok, requestID, text, want string) {
		t.Helper()
		if code, m := capture(a, tok, requestID, text, nil); code != 400 || m["error"] != want {
			t.Fatalf("capture %q → %d %v, want 400 %q", text, code, m, want)
		}
	}
	const nameFirst = `start with the pet's name, e.g. "Mia: …"`
	refuse(a.alice, "req-0000000000000000", "Threw up after dinner", "add a pet in Pocket Pets first")

	// one pet: the line is hers
	rex := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Rex", "species": "dog"})
	code, first := capture(a, a.alice, "req-0000000000000001", "Threw up after dinner", map[string]any{"date": "2026-01-05"})
	if code != 201 || first["title"] != "Rex: Threw up after dinner" || first["url"] != "/log/"+strings.TrimPrefix(first["id"].(string), "record:") {
		t.Fatalf("capture: %d %v", code, first)
	}
	got := a.ok(a.alice, "GET", "/api/v1/records/"+strings.TrimPrefix(first["id"].(string), "record:"), nil)["record"].(map[string]any)
	if num(got, "pet_id") != num(rex, "id") || got["kind"] != "other" || got["date"] != "2026-01-05" || got["title"] != "Threw up after dinner" || got["source"] != "web" {
		t.Fatalf("the entry: %v", got)
	}
	// the same request again: the same answer, nothing added
	if code, again := capture(a, a.alice, "req-0000000000000001", "Threw up after dinner", map[string]any{"date": "2026-01-05"}); code != 201 || again["id"] != first["id"] ||
		again["title"] != first["title"] || again["url"] != first["url"] || len(a.logOf(a.alice)) != 1 {
		t.Fatalf("a retry: %d %v, log %v", code, again, a.logOf(a.alice))
	}
	if r := keep(a.alice, "req-0000000000000002", "Ate grass", nil); r["date"] != store.Today() {
		t.Fatalf("no date means today: %v", r)
	}

	// several pets: the name in front says which
	mia := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Mia", "species": "cat"})
	bella := a.ok(a.alice, "POST", "/api/v1/pets", map[string]any{"name": "Mia Bella", "species": "cat"})
	for i, c := range []struct {
		text, title string
		pet         map[string]any
	}{
		{"Mia: threw up after dinner", "Threw up after dinner", mia},
		{"MIA, limping", "Limping", mia},
		{"mia threw up after dinner", "Mia threw up after dinner", mia},
		{"rex:   ate a sock", "Ate a sock", rex},
		{"Mia Bella: sneezing", "Sneezing", bella},
		{"mia bella sneezed all night", "Mia bella sneezed all night", bella},
	} {
		if r := keep(a.alice, "req-10000000000000"+itoa(int64(10+i)), c.text, nil); num(r, "pet_id") != num(c.pet, "id") || r["title"] != c.title {
			t.Fatalf("%q → pet %v %q, want pet %v %q", c.text, r["pet_id"], r["title"], c.pet["id"], c.title)
		}
	}
	if r := keep(a.alice, "req-0000000000000003", "Rex: limping\nfront left leg,\nsince the walk", nil); r["title"] != "Limping" || r["notes"] != "front left leg,\nsince the walk" {
		t.Fatalf("more lines: %v", r)
	}
	long := strings.Repeat("ž", 150)
	if r := keep(a.alice, "req-0000000000000004", "Rex: "+long, nil); len(r["title"].(string)) > 200 || !strings.HasSuffix(r["title"].(string), "…") || r["notes"] != "Ž"+long[2:] {
		t.Fatalf("a long line: %v", r)
	}
	before := len(a.logOf(a.alice))
	refuse(a.alice, "req-0000000000000005", "Threw up after dinner", nameFirst)
	refuse(a.alice, "req-0000000000000006", "Miami was fun", nameFirst)
	refuse(a.alice, "req-0000000000000007", "Mia:", nameFirst)
	if len(a.logOf(a.alice)) != before {
		t.Fatal("a refused line was kept")
	}
	// a pet that passed away no longer counts: the line goes to the one still here
	a.ok(a.alice, "PUT", "/api/v1/pets/"+id(mia), map[string]any{"archived": true})
	a.ok(a.alice, "PUT", "/api/v1/pets/"+id(bella), map[string]any{"passed_on": store.Today()})
	if r := keep(a.alice, "req-0000000000000008", "Slept all day", nil); num(r, "pet_id") != num(rex, "id") {
		t.Fatalf("with one pet left: %v", r)
	}

	// what the route checks itself
	a.expect(400, a.alice, "POST", "/api/v1/pocket/capture", map[string]any{"request_id": "short", "text": "x"})
	a.expect(400, a.alice, "POST", "/api/v1/pocket/capture", map[string]any{"request_id": "req-0000000000000009", "kind": "pet", "text": "x"})
	a.expect(400, a.alice, "POST", "/api/v1/pocket/capture", map[string]any{"request_id": "req-0000000000000009", "text": "x", "date": "tomorrow"})

	// per person: bob's line never reaches alice's pets, a request id is his own
	refuse(a.bob, "req-0000000000000001", "Rex: threw up", "add a pet in Pocket Pets first")
	tom := a.ok(a.bob, "POST", "/api/v1/pets", map[string]any{"name": "Tom", "species": "cat"})
	mine := len(a.logOf(a.alice))
	if r := keep(a.bob, "req-0000000000000001", "Rex: threw up", nil); num(r, "pet_id") != num(tom, "id") || r["title"] != "Rex: threw up" {
		t.Fatalf("bob's line: %v", r)
	}
	if len(a.logOf(a.bob)) != 1 || len(a.logOf(a.alice)) != mine {
		t.Fatalf("bob's log %d, alice's %d (was %d)", len(a.logOf(a.bob)), len(a.logOf(a.alice)), mine)
	}
}

// A kept line tells the Core bus once, a retry not again.
func TestPocketCaptureEvent(t *testing.T) {
	cfg := testConfig(t.TempDir())
	cfg.CoreURL = "http://core.invalid"
	st := openTestStore(t, cfg)
	s := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	ctx := context.Background()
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
	a.ok(tok, "POST", "/api/v1/pets", map[string]any{"name": "Luna", "species": "dog"})
	for range 2 {
		if code, m := capture(a, tok, "req-0000000000000001", "Limping", nil); code != 201 {
			t.Fatalf("capture → %d %v", code, m)
		}
	}
	rows, err := st.DB.QueryContext(ctx, `SELECT body FROM pocket_outbox ORDER BY created_at, rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	added := 0
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			t.Fatal(err)
		}
		var ev struct {
			Topic   string
			Payload map[string]any
		}
		if err := json.Unmarshal(b, &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Topic != "pets.record_added" {
			continue
		}
		added++
		if ev.Payload["title"] != "Limping" || ev.Payload["pet"] != "Luna" || ev.Payload["kind"] != "other" || ev.Payload["user_email"] != "ana@example.com" {
			t.Errorf("payload = %v", ev.Payload)
		}
	}
	if added != 1 {
		t.Fatalf("record_added events = %d, want 1", added)
	}
}

// A link token with one pocket:* scope reaches its one route and nothing else.
func TestPocketLinkTokens(t *testing.T) {
	a, _ := newCapApp(t)
	ids := a.seed(a.alice)
	today := store.Today()
	line := func(requestID string) map[string]any {
		return map[string]any{"request_id": requestID, "kind": "record", "text": "Limping"}
	}
	for _, c := range []struct {
		tok, method, path string
		body              any
		want              int
	}{
		{"pcx_alice_search", "GET", "/api/v1/pocket/search?q=rex", nil, 200},
		{"pcx_alice_day", "GET", "/api/v1/pocket/day/" + today, nil, 200},
		{"pcx_alice_widget", "GET", "/api/v1/pocket/widget", nil, 200},
		{"pcx_alice_capture", "POST", "/api/v1/pocket/capture", line("req-0000000000000001"), 201},
		{"pcx_alice_widget", "GET", "/api/v1/auth/me", nil, 200},
		// another capability's route
		{"pcx_alice_search", "GET", "/api/v1/pocket/day/" + today, nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/pocket/widget", nil, 403},
		{"pcx_alice_search", "POST", "/api/v1/pocket/capture", line("req-0000000000000002"), 403},
		{"pcx_alice_day", "GET", "/api/v1/pocket/search?q=rex", nil, 403},
		{"pcx_alice_day", "GET", "/api/v1/pocket/widget", nil, 403},
		{"pcx_alice_widget", "GET", "/api/v1/pocket/search?q=rex", nil, 403},
		{"pcx_alice_widget", "GET", "/api/v1/pocket/day/" + today, nil, 403},
		{"pcx_alice_widget", "POST", "/api/v1/pocket/capture", line("req-0000000000000003"), 403},
		{"pcx_alice_capture", "GET", "/api/v1/pocket/widget", nil, 403},
		{"pcx_alice_capture", "GET", "/api/v1/pocket/search?q=rex", nil, 403},
		// the rest of the app
		{"pcx_alice_widget", "GET", "/api/v1/overview", nil, 403},
		{"pcx_alice_widget", "GET", "/api/v1/due", nil, 403},
		{"pcx_alice_widget", "GET", "/api/v1/care", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/search?q=rex", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/pets", nil, 403},
		{"pcx_alice_day", "GET", "/api/v1/day/" + today, nil, 403},
		{"pcx_alice_day", "GET", "/api/v1/records", nil, 403},
		{"pcx_alice_capture", "POST", "/api/v1/records", map[string]any{"title": "x"}, 403},
		{"pcx_alice_capture", "PUT", "/api/v1/records/" + ids["record"], map[string]any{"title": "x"}, 403},
		{"pcx_alice_capture", "DELETE", "/api/v1/records/" + ids["record"], nil, 403},
		{"pcx_alice_capture", "GET", "/api/v1/settings", nil, 403},
		// the app's own scopes do not open the new routes
		{"pcx_alice_read", "GET", "/api/v1/pocket/search?q=rex", nil, 403},
		{"pcx_alice_read", "GET", "/api/v1/pocket/day/" + today, nil, 403},
		{"pcx_alice_read", "GET", "/api/v1/pocket/widget", nil, 403},
		{"pcx_alice_write", "POST", "/api/v1/pocket/capture", line("req-0000000000000004"), 403},
		{"pcx_alice_read", "GET", "/api/v1/search?q=rex", nil, 200},
		{"pcx_nobody", "GET", "/api/v1/pocket/widget", nil, 401},
	} {
		if code, m, _ := a.call(c.tok, c.method, c.path, c.body); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%v)", c.tok, c.method, c.path, code, c.want, m)
		}
	}
	// the token acts for its person only
	if got := items(t, a.ok("pcx_alice_search", "GET", "/api/v1/pocket/search?q=rex", nil)); len(got) == 0 || got[0]["title"] != "Rex" {
		t.Fatalf("alice through the link: %v", got)
	}
	if got := items(t, a.ok("pcx_bob_search", "GET", "/api/v1/pocket/search?q=rex", nil)); len(got) != 0 {
		t.Fatalf("bob through the link finds alice's pet: %v", got)
	}
	if w := a.ok("pcx_bob_widget", "GET", "/api/v1/pocket/widget", nil); len(items(t, w)) != 0 {
		t.Fatalf("bob's widget through the link: %v", w)
	}
	if d := a.ok("pcx_bob_day", "GET", "/api/v1/pocket/day/"+today, nil); len(items(t, d)) != 0 {
		t.Fatalf("bob's day through the link: %v", d)
	}
	if code, m := capture(a, "pcx_bob_capture", "req-0000000000000001", "Rex: limping", nil); code != 400 {
		t.Fatalf("bob has no pet to log for: %d %v", code, m)
	}
	// only the one allowed capture landed, logged as the app that sent it; a retry adds nothing
	if code, m := capture(a, "pcx_alice_capture", "req-0000000000000001", "Limping", nil); code != 201 {
		t.Fatalf("retry through the link: %d %v", code, m)
	}
	log := a.logOf(a.alice)
	if len(log) != 2 || log[0]["title"] != "Limping" || log[0]["source"] != "hub" || log[0]["pet_name"] != "Rex" {
		t.Fatalf("alice's log: %v", log)
	}
}

func TestPocketLinkScopes(t *testing.T) {
	req := func(m, p string) *http.Request { return httptest.NewRequest(m, p, nil) }
	for _, c := range []struct {
		scope string
		r     *http.Request
		want  bool
	}{
		{core.ScopeSearch, req("GET", "/api/v1/pocket/search?q=x"), true},
		{core.ScopeDay, req("GET", "/api/v1/pocket/day/2026-01-02"), true},
		{core.ScopeWidget, req("GET", "/api/v1/pocket/widget"), true},
		{core.ScopeCapture, req("POST", "/api/v1/pocket/capture"), true},
		{core.ScopeWidget, req("GET", "/api/v1/auth/me"), true},
		{core.ScopeSearch, req("POST", "/api/v1/pocket/search"), false},
		{core.ScopeDay, req("GET", "/api/v1/pocket/day/today"), false},
		{core.ScopeDay, req("GET", "/api/v1/day/2026-01-02"), false},
		{core.ScopeWidget, req("GET", "/api/v1/due"), false},
		{core.ScopeCapture, req("GET", "/api/v1/pocket/capture"), false},
		{core.ScopeCapture, req("POST", "/api/v1/records"), false},
		{"pets:read", req("GET", "/api/v1/pocket/widget"), false},
		{"pets:write", req("POST", "/api/v1/pocket/capture"), false},
	} {
		if got := linkAllows([]string{c.scope}, c.r); got != c.want {
			t.Errorf("%s %s %s = %v, want %v", c.scope, c.r.Method, c.r.URL.Path, got, c.want)
		}
	}
}

// Pets tells Core what it can do, so Search, Day and Hub find it on their own.
func TestManifestCapabilities(t *testing.T) {
	a, fc := newCapApp(t)
	if err := a.s.registerWithCore(context.Background()); err != nil {
		t.Fatal(err)
	}
	fc.mu.Lock()
	m := fc.manifest
	fc.mu.Unlock()
	if m["slug"] != "pets" || m["category"] != "Home" {
		t.Fatalf("manifest: %v %v", m["slug"], m["category"])
	}
	search, _ := m["search"].(map[string]any)
	day, _ := m["day"].(map[string]any)
	widget, _ := m["widget"].(map[string]any)
	cap, _ := m["capture"].(map[string]any)
	if search == nil || len(search["bangs"].([]any)) != 2 || day == nil || day["label"] != "Pets" || day["one"] != "entry" || widget == nil || widget["title"] != "Pet care" || cap == nil {
		t.Fatalf("capabilities: %v %v %v %v", search, day, widget, cap)
	}
	if k := cap["kinds"].([]any)[0].(map[string]any); k["kind"] != "record" || len(k["fields"].([]any)) != 1 || k["fields"].([]any)[0] != "date" {
		t.Fatalf("capture kinds: %v", cap)
	}
	offered := map[string]bool{}
	for _, o := range m["offers"].([]any) {
		offered[o.(map[string]any)["scope"].(string)] = true
	}
	for _, sc := range []string{"pets:read", "pets:write", core.ScopeSearch, core.ScopeDay, core.ScopeWidget, core.ScopeCapture} {
		if !offered[sc] {
			t.Errorf("%s is not offered", sc)
		}
	}
}
