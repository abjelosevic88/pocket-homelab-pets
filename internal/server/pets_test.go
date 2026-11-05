package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/config"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

type app struct {
	t     *testing.T
	url   string
	s     *Server
	st    *store.Store
	alice string
	bob   string
	ids   map[string]int64
}

func newApp(t *testing.T, tweak func(*config.Config)) *app {
	t.Helper()
	cfg := testConfig(t.TempDir())
	cfg.BaseURL = "http://pets.test"
	cfg.MaxBodyBytes = 64 << 20
	cfg.NotifyHour = 8
	if tweak != nil {
		tweak(cfg)
	}
	st := openTestStore(t, cfg)
	ctx := context.Background()
	a := &app{t: t, st: st, ids: map[string]int64{}}
	for _, u := range []*store.User{{Email: "alice@example.com", Name: "Alice", Role: "admin"}, {Email: "bob@example.com", Name: "Bob", Role: "member"}} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		tok, _, _ := st.CreateAPIToken(ctx, u.ID, "t")
		a.ids[u.Name] = u.ID
		if u.Name == "Alice" {
			a.alice = tok
		} else {
			a.bob = tok
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	a.s = New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err := a.s.Bootstrap(ctx); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(a.s.Router())
	t.Cleanup(ts.Close)
	a.url = ts.URL
	return a
}

func (a *app) call(auth, method, path string, body any) (int, map[string]any, []any) {
	a.t.Helper()
	var rd io.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		rd = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, a.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var m map[string]any
	var l []any
	if json.Unmarshal(raw, &m) != nil {
		_ = json.Unmarshal(raw, &l)
	}
	return res.StatusCode, m, l
}

func (a *app) ok(auth, method, path string, body any) map[string]any {
	a.t.Helper()
	code, m, _ := a.call(auth, method, path, body)
	if code >= 300 {
		a.t.Fatalf("%s %s → %d %v", method, path, code, m)
	}
	return m
}

func (a *app) list(auth, path string) []any {
	a.t.Helper()
	code, m, l := a.call(auth, "GET", path, nil)
	if code != 200 {
		a.t.Fatalf("GET %s → %d %v", path, code, m)
	}
	return l
}

func (a *app) expect(want int, auth, method, path string, body any) map[string]any {
	a.t.Helper()
	code, m, _ := a.call(auth, method, path, body)
	if code != want {
		a.t.Fatalf("%s %s → %d, want %d (%v)", method, path, code, want, m)
	}
	return m
}

func num(m map[string]any, k string) float64 { v, _ := m[k].(float64); return v }
func id(m map[string]any) string             { return itoa(int64(num(m, "id"))) }
func n(s string) int64                       { v, _ := strconv.ParseInt(s, 10, 64); return v }

// seed gives a person a vet, a dog, a vaccine due, a log entry and a weight.
func (a *app) seed(tok string) map[string]string {
	a.t.Helper()
	pro := a.ok(tok, "POST", "/api/v1/pros", map[string]any{"name": "Dr. Vet", "role": "vet", "phone": "123"})
	pet := a.ok(tok, "POST", "/api/v1/pets", map[string]any{"name": "Rex", "species": "dog", "born_on": "2020-05-01", "vet_id": num(pro, "id"),
		"insured_until": store.AddDays(store.Today(), 20), "insurer": "PetSure"})
	care := a.ok(tok, "POST", "/api/v1/care", map[string]any{"pet_id": num(pet, "id"), "kind": "vaccine", "title": "Rabies vaccine", "every_n": 1, "every_unit": "year",
		"due_on": store.AddDays(store.Today(), 3), "pro_id": num(pro, "id")})
	rec := a.ok(tok, "POST", "/api/v1/records", map[string]any{"pet_id": num(pet, "id"), "kind": "vet_visit", "title": "Check-up", "cost": 4500, "money": false})
	wt := a.ok(tok, "POST", "/api/v1/pets/"+id(pet)+"/weights", map[string]any{"kg": 21.5})
	return map[string]string{"pro": id(pro), "pet": id(pet), "care": id(care), "record": id(rec["record"].(map[string]any)), "weight": id(wt)}
}

func TestPerPersonIsolation(t *testing.T) {
	a := newApp(t, nil)
	ids := a.seed(a.alice)
	for _, p := range []string{"/api/v1/pets/" + ids["pet"], "/api/v1/care/" + ids["care"], "/api/v1/records/" + ids["record"], "/api/v1/pros/" + ids["pro"]} {
		a.expect(404, a.bob, "GET", p, nil)
		a.expect(404, a.bob, "PUT", p, map[string]any{"name": "x", "title": "x"})
		a.expect(404, a.bob, "DELETE", p, nil)
	}
	a.expect(404, a.bob, "PUT", "/api/v1/weights/"+ids["weight"], map[string]any{"kg": 1})
	a.expect(404, a.bob, "DELETE", "/api/v1/weights/"+ids["weight"], nil)
	a.expect(404, a.bob, "POST", "/api/v1/pets/"+ids["pet"]+"/weights", map[string]any{"kg": 3})
	a.expect(404, a.bob, "POST", "/api/v1/care/"+ids["care"]+"/done", map[string]any{})
	a.expect(404, a.bob, "GET", "/api/v1/weights?pet_id="+ids["pet"], nil)
	// Bob can't hang his things off Alice's rows either
	a.expect(404, a.bob, "POST", "/api/v1/care", map[string]any{"pet_id": n(ids["pet"]), "kind": "other", "title": "x"})
	a.expect(404, a.bob, "POST", "/api/v1/attachments", map[string]any{"owner_kind": "pet", "owner_id": n(ids["pet"]), "kind": "url", "url": "https://x.example", "title": "x"})
	bobPet := a.ok(a.bob, "POST", "/api/v1/pets", map[string]any{"name": "Tom", "species": "cat"})
	a.expect(404, a.bob, "PUT", "/api/v1/pets/"+id(bobPet), map[string]any{"vet_id": n(ids["pro"])})
	// lists and the overview are his own
	if l := a.list(a.bob, "/api/v1/pets"); len(l) != 1 {
		t.Fatalf("bob sees %d pets", len(l))
	}
	if ov := a.ok(a.bob, "GET", "/api/v1/overview", nil); len(ov["attention"].([]any)) != 0 || len(ov["ending"].([]any)) != 0 {
		t.Fatalf("bob's overview shows alice's care: %v", ov)
	}
	if s := a.ok(a.bob, "GET", "/api/v1/search?q=Rex", nil); len(s["pets"].([]any)) != 0 {
		t.Fatal("bob finds alice's pet")
	}
	// the admin doesn't see members' pets either
	a.seed(a.bob)
	if l := a.list(a.alice, "/api/v1/pets"); len(l) != 1 {
		t.Fatalf("alice sees %d pets", len(l))
	}
}

func TestCareDoneRollsForward(t *testing.T) {
	a := newApp(t, nil)
	ids := a.seed(a.alice)
	done := a.ok(a.alice, "POST", "/api/v1/care/"+ids["care"]+"/done", map[string]any{"date": store.Today(), "cost": 3500})
	care := done["care"].(map[string]any)
	if care["due_on"] != store.AddInterval(store.Today(), 1, "year") || num(care, "done_count") != 1 || care["last_done"] != store.Today() {
		t.Fatalf("after done: %v", care)
	}
	rec := done["record"].(map[string]any)
	if rec["kind"] != "vaccine" || rec["valid_until"] != store.AddInterval(store.Today(), 1, "year") || num(rec, "cost") != 3500 {
		t.Fatalf("log entry: %v", rec)
	}
	pet := a.ok(a.alice, "GET", "/api/v1/pets/"+ids["pet"], nil)
	vs := pet["vaccines"].([]any)
	if len(vs) != 1 || vs[0].(map[string]any)["state"] != "active" {
		t.Fatalf("vaccines: %v", vs)
	}
	// a one-off finishes
	one := a.ok(a.alice, "POST", "/api/v1/care", map[string]any{"pet_id": n(ids["pet"]), "kind": "checkup", "title": "Stitches out", "every_n": 0, "due_on": store.Today()})
	a.ok(a.alice, "POST", "/api/v1/care/"+id(one)+"/done", map[string]any{"log": false})
	a.expect(409, a.alice, "POST", "/api/v1/care/"+id(one)+"/done", map[string]any{})
	// skip moves on without a log entry
	sk := a.ok(a.alice, "POST", "/api/v1/care/"+ids["care"]+"/skip", nil)
	if sk["due_on"] != store.AddInterval(store.Today(), 2, "year") {
		t.Fatalf("skip: %v", sk["due_on"])
	}
}

func TestWeightsAndEnding(t *testing.T) {
	a := newApp(t, nil)
	ids := a.seed(a.alice)
	a.ok(a.alice, "POST", "/api/v1/pets/"+ids["pet"]+"/weights", map[string]any{"kg": 22.0, "weighed_on": store.AddDays(store.Today(), -30)})
	a.expect(400, a.alice, "POST", "/api/v1/pets/"+ids["pet"]+"/weights", map[string]any{"kg": -1})
	ws := a.list(a.alice, "/api/v1/weights?pet_id="+ids["pet"])
	if len(ws) != 2 || num(ws[0].(map[string]any), "kg") != 21.5 || num(ws[0].(map[string]any), "change") != -0.5 {
		t.Fatalf("weights: %v", ws)
	}
	ov := a.ok(a.alice, "GET", "/api/v1/overview", nil)
	end := ov["ending"].([]any)
	if len(end) != 1 || end[0].(map[string]any)["kind"] != "insurance" {
		t.Fatalf("ending: %v", end)
	}
	if len(ov["attention"].([]any)) != 1 {
		t.Fatalf("attention: %v", ov["attention"])
	}
	// a pet that passed away stops its reminders
	a.ok(a.alice, "PUT", "/api/v1/pets/"+ids["pet"], map[string]any{"passed_on": store.Today()})
	c := a.ok(a.alice, "GET", "/api/v1/care/"+ids["care"], nil)["care"].(map[string]any)
	if c["paused"] != true {
		t.Fatalf("care of a pet that died is not paused: %v", c)
	}
	if ov := a.ok(a.alice, "GET", "/api/v1/overview", nil); len(ov["ending"].([]any)) != 0 {
		t.Fatal("insurance of a pet that died still shows")
	}
}

func TestAgeAndBirthday(t *testing.T) {
	y, m := store.Age("2020-05-15", "2026-11-04")
	if *y != 6 || *m != 5 {
		t.Fatalf("age = %d y %d m", *y, *m)
	}
	if b := store.NextBirthday("2020-05-15", "2026-11-04"); b != "2027-05-15" {
		t.Fatalf("next birthday = %s", b)
	}
	if b := store.NextBirthday("2020-02-29", "2026-01-10"); b != "2026-03-01" {
		t.Fatalf("leap birthday = %s", b)
	}
	if b := store.NextBirthday("2026-11-04", "2026-11-04"); b != "2027-11-04" {
		t.Fatalf("born today = %s", b)
	}
}

func TestAddInterval(t *testing.T) {
	for _, c := range [][4]any{{"2026-01-31", 1, "month", "2026-02-28"}, {"2024-02-29", 1, "year", "2025-02-28"}, {"2026-03-01", 2, "week", "2026-03-15"}, {"2026-03-01", 3, "day", "2026-03-04"}} {
		if got := store.AddInterval(c[0].(string), c[1].(int), c[2].(string)); got != c[3] {
			t.Errorf("AddInterval(%v) = %s", c, got)
		}
	}
}

func TestLinkScopes(t *testing.T) {
	req := func(m, p string) *http.Request { return httptest.NewRequest(m, p, nil) }
	read, write := []string{"pets:read"}, []string{"pets:write"}
	for _, c := range []struct {
		scopes []string
		r      *http.Request
		want   bool
	}{
		{nil, req("GET", "/api/v1/auth/me"), true},
		{read, req("GET", "/api/v1/overview"), true},
		{read, req("GET", "/api/v1/pets"), true},
		{read, req("GET", "/api/v1/pets/3"), true},
		{read, req("GET", "/api/v1/care/3"), true},
		{read, req("GET", "/api/v1/weights"), true},
		{read, req("GET", "/api/v1/day/2026-01-02"), true},
		{read, req("POST", "/api/v1/records"), false},
		{write, req("GET", "/api/v1/pets"), false},
		{write, req("POST", "/api/v1/records"), true},
		{write, req("PUT", "/api/v1/records/4"), true},
		{write, req("POST", "/api/v1/care/4/done"), true},
		{write, req("POST", "/api/v1/pets/4/weights"), true},
		{write, req("DELETE", "/api/v1/weights/4"), true},
		{write, req("POST", "/api/v1/pets"), false},
		{write, req("DELETE", "/api/v1/pets/4"), false},
		{append(read, write...), req("GET", "/api/v1/settings"), false},
		{append(read, write...), req("POST", "/api/v1/tokens"), false},
		{append(read, write...), req("GET", "/api/v1/links/money/accounts"), false},
		{append(read, write...), req("GET", "/api/v1/trips"), false},
	} {
		if got := linkAllows(c.scopes, c.r); got != c.want {
			t.Errorf("%v %s %s = %v, want %v", c.scopes, c.r.Method, c.r.URL.Path, got, c.want)
		}
	}
}

func TestExportImportIdempotent(t *testing.T) {
	a := newApp(t, nil)
	a.seed(a.alice)
	code, doc, _ := a.call(a.alice, "GET", "/api/v1/export.json", nil)
	if code != 200 || doc["app"] != "pocket-pets" {
		t.Fatalf("export: %d %v", code, doc["app"])
	}
	first := a.ok(a.bob, "POST", "/api/v1/import", doc)
	if num(first, "pets") != 1 || num(first, "care") != 1 || num(first, "records") != 1 || num(first, "weights") != 1 || num(first, "pros") != 1 {
		t.Fatalf("first import: %v", first)
	}
	second := a.ok(a.bob, "POST", "/api/v1/import", doc)
	for k, v := range second {
		if v.(float64) != 0 {
			t.Fatalf("second import added %v %s", v, k)
		}
	}
	pets := a.list(a.bob, "/api/v1/pets")
	if len(pets) != 1 || pets[0].(map[string]any)["vet_name"] != "Dr. Vet" {
		t.Fatalf("bob's imported pet: %v", pets)
	}
	recs := a.ok(a.bob, "GET", "/api/v1/records", nil)["records"].([]any)
	if len(recs) != 1 || recs[0].(map[string]any)["pet_name"] != "Rex" || recs[0].(map[string]any)["money_tx_id"] != nil {
		t.Fatalf("bob's imported log: %v", recs)
	}
	a.expect(400, a.bob, "POST", "/api/v1/import", map[string]any{"app": "pocket-home"})
}

func TestSettingsPerPerson(t *testing.T) {
	a := newApp(t, nil)
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"currency": "BAM", "notify_care": false, "weight_unit": "lb", "travel_mode": "off"})
	al := a.ok(a.alice, "GET", "/api/v1/settings", nil)
	bo := a.ok(a.bob, "GET", "/api/v1/settings", nil)
	if al["currency"] != "BAM" || al["notify_care"] != false || al["weight_unit"] != "lb" || al["travel_mode"] != "off" {
		t.Fatalf("alice: %v", al)
	}
	if bo["currency"] != "EUR" || bo["notify_care"] != true || bo["weight_unit"] != "kg" {
		t.Fatalf("bob got alice's settings: %v", bo)
	}
	// a member can't rename the box
	a.ok(a.bob, "PUT", "/api/v1/settings", map[string]any{"title": "Bob's"})
	if a.ok(a.alice, "GET", "/api/v1/settings", nil)["title"] != "Pocket Pets" {
		t.Fatal("member renamed the box")
	}
}

func TestTemplates(t *testing.T) {
	dog := templatesFor(&store.Pet{Species: "dog", BornOn: store.AddDays(store.Today(), -365*9)})
	if len(dog) < 4 || dog[0].Kind != "vaccine" {
		t.Fatalf("dog templates: %v", dog)
	}
	senior := false
	for _, s := range dog {
		if s.Kind == "checkup" && s.EveryN == 6 && s.EveryUnit == "month" {
			senior = true
		}
	}
	if !senior {
		t.Fatal("a nine-year-old dog should get a six-monthly check-up")
	}
	if l := templatesFor(&store.Pet{Species: "axolotl"}); len(l) == 0 {
		t.Fatal("unknown species gets nothing")
	}
}

func TestDemoSeeds(t *testing.T) {
	a := newApp(t, func(c *config.Config) {
		c.DemoData = true
		c.AuthMode = "local"
		c.AdminEmail = "demo@example.com"
		c.AdminPassword = "demo-password"
	})
	owner := a.s.store.OwnerID(context.Background())
	pets, err := a.s.store.ListPets(context.Background(), owner)
	if err != nil || len(pets) != 3 {
		t.Fatalf("demo pets: %d %v", len(pets), err)
	}
	care, _ := a.s.store.ListCare(context.Background(), owner, store.CareFilter{})
	states := map[string]bool{}
	for _, c := range care {
		states[c.Status] = true
	}
	for _, s := range []string{store.StatusOverdue, store.StatusDue, store.StatusSoon, store.StatusOK} {
		if !states[s] {
			t.Errorf("demo has no %s care", s)
		}
	}
	recs, total, _ := a.s.store.ListRecords(context.Background(), owner, store.RecordFilter{Limit: 1})
	if total < 50 || len(recs) != 1 {
		t.Fatalf("demo log: %d", total)
	}
}
