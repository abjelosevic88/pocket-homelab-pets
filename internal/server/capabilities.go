package server

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// What Pocket Search, Pocket Day and Pocket Hub ask Pets (the capabilities
// value in links.go): one route each, in the shape every Pocket app answers
// in. They read what /search, /day and /overview read, as the request's
// person; only the capture adds something, one entry in the health log.

// The kinds in plain words, as the pages name them.
var (
	recordKindWords = map[string]string{"vet_visit": "vet visit", "vaccine": "vaccine", "treatment": "treatment", "medication": "medicine", "grooming": "grooming",
		"symptom": "symptom", "test": "test or scan", "surgery": "surgery", "purchase": "food and supplies", "other": "other"}
	careKindWords = map[string]string{"vaccine": "vaccine", "worming": "worming", "flea_tick": "flea and tick", "checkup": "check-up", "dental": "teeth",
		"grooming": "grooming", "nails": "nails", "medication": "medicine", "other": "other"}
	proRoleWords = map[string]string{"vet": "vet", "groomer": "groomer", "sitter": "sitter", "walker": "dog walker", "boarding": "boarding", "trainer": "trainer",
		"shop": "shop", "other": "other"}
	speciesWords = map[string]string{"dog": "dog", "cat": "cat", "rabbit": "rabbit", "rodent": "small pet", "bird": "bird", "fish": "fish", "reptile": "reptile",
		"horse": "horse", "other": ""}
)

// kindWord is a kind for a line of details; "other" says nothing there.
func kindWord(words map[string]string, kind string) string {
	if kind == "other" {
		return ""
	}
	return upperFirst(words[kind])
}

// upperFirst starts a line with a capital letter.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || unicode.IsUpper(r) {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// dots joins the parts of a line that are there: "Rex · Vet visit · Dr. Vet".
func dots(parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

// nameList: "Rex", "Rex and Mia", "Rex, Mia and Luna" — each name once.
func nameList(names []string) string {
	uniq := []string{}
	for _, n := range names {
		if n != "" && !oneOf(n, uniq) {
			uniq = append(uniq, n)
		}
	}
	switch len(uniq) {
	case 0:
		return ""
	case 1:
		return uniq[0]
	}
	return strings.Join(uniq[:len(uniq)-1], ", ") + " and " + uniq[len(uniq)-1]
}

// recordTitle is a log entry with its pet in front ("Rex: Check-up"), unless
// the title names the pet already.
func recordTitle(r store.Record) string {
	title := firstNonEmpty(strings.TrimSpace(r.Title), strings.TrimSpace(r.CareTitle))
	if r.PetName != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(r.PetName)) {
		return r.PetName + ": " + title
	}
	return title
}

// dueWords says when care is due, as the care list does: "3 days overdue",
// "Due today", "Due tomorrow", "In 12 days".
func dueWords(j store.Care) string {
	d := j.DaysLeft
	switch {
	case j.Status == store.StatusDone:
		return "Done"
	case j.Status == store.StatusPaused:
		return "Paused"
	case d < 0:
		return fmt.Sprintf("%d %s overdue", -d, dayWord(-d))
	case d == 0:
		return "Due today"
	case d == 1:
		return "Due tomorrow"
	case d <= 31:
		return fmt.Sprintf("In %d days", d)
	}
	return "On " + j.DueOn
}

// weightWords is a weight in the person's unit: "21.5 kg", "47.4 lb".
func weightWords(kg float64, unit string) string {
	if unit != "lb" {
		unit = "kg"
	} else {
		kg *= 2.20462
	}
	digits := 1.0
	if math.Abs(kg) < 2 {
		digits = 2
	}
	p := math.Pow(10, digits)
	return strconv.FormatFloat(math.Round(kg*p)/p, 'f', -1, 64) + " " + unit
}

// ---------- search ----------

// pocketSearch answers Pocket Search: the pets, care, log entries and vets
// and sitters /search finds, as one list with the closest matches first — a
// name or title that has the words, then the notes and other details, then
// what only belongs to a pet of that name.
func (s *Server) pocketSearch(r *http.Request, q string, limit int) ([]core.SearchItem, error) {
	ctx := r.Context()
	f, err := s.find(ctx, actorID(ctx), q, limit)
	if err != nil {
		return nil, err
	}
	lq := strings.ToLower(q)
	has := func(v ...string) bool { return strings.Contains(strings.ToLower(strings.Join(v, " ")), lq) }
	score := func(title bool, own bool) float64 {
		switch {
		case title:
			return 3
		case own:
			return 2
		}
		return 1
	}
	out := []core.SearchItem{}
	for _, p := range f.pets {
		it := core.SearchItem{ID: "pet:" + itoa(p.ID), Title: p.Name, Kind: "pet", URL: "/pets/" + itoa(p.ID), Score: 2}
		if has(p.Name) {
			it.Score = 4
		}
		age := ""
		switch {
		case p.AgeYears != nil && *p.AgeYears > 0:
			age = fmt.Sprintf("%d year%s", *p.AgeYears, plural(*p.AgeYears))
		case p.AgeMonths != nil && *p.AgeMonths > 0:
			age = fmt.Sprintf("%d month%s", *p.AgeMonths, plural(*p.AgeMonths))
		}
		it.Snippet = dots(upperFirst(speciesWords[p.Species]), p.Breed, age)
		// say where the words were found when the line above does not show it
		if !has(p.Name, it.Snippet) {
			for _, d := range [][2]string{{"Microchip", p.Microchip}, {"Passport", p.PassportNo}, {"Insurance", dots(p.Insurer, p.PolicyNo)}, {"Colour", p.Color},
				{"Food", p.Food}, {"Allergies", p.Allergies}, {"Health", p.Conditions}, {"Notes", p.Notes}} {
				if has(d[1]) {
					it.Snippet = dots(it.Snippet, d[0]+": "+d[1])
					break
				}
			}
		}
		out = append(out, it)
	}
	for _, j := range f.care {
		out = append(out, core.SearchItem{ID: "care:" + itoa(j.ID), Title: j.Title, Kind: "care", Date: j.DueOn, URL: "/care/" + itoa(j.ID),
			Snippet: dots(j.PetName, kindWord(careKindWords, j.Kind), dueWords(j), j.Notes), Score: score(has(j.Title), has(j.Notes))})
	}
	for _, rec := range f.recs {
		out = append(out, core.SearchItem{ID: "record:" + itoa(rec.ID), Title: firstNonEmpty(rec.Title, rec.CareTitle), Kind: "record", Date: rec.Date,
			URL: "/log/" + itoa(rec.ID), Snippet: dots(rec.PetName, kindWord(recordKindWords, rec.Kind), rec.ProName, rec.Notes),
			Score: score(has(rec.Title), has(rec.Notes, rec.ProName))})
	}
	for _, p := range f.pros {
		kind := "helper"
		if p.Role == "vet" {
			kind = "vet"
		}
		out = append(out, core.SearchItem{ID: "pro:" + itoa(p.ID), Title: p.Name, Kind: kind, URL: "/pros/" + itoa(p.ID),
			Snippet: dots(kindWord(proRoleWords, p.Role), p.Company, p.Phone, p.Address, p.Notes), Score: score(has(p.Name), true)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ---------- day ----------

// pocketDay answers Pocket Day: what was written in the health log that
// day, the weighings and the birthdays. Food and supplies and care that was
// only due are left out, as in Pocket Day's own reading of /day: the journal
// is what happened. Days here are plain dates, so the time zone is not used.
func (s *Server) pocketDay(r *http.Request, date string, _ *time.Location) (*core.Day, error) {
	ctx := r.Context()
	uid := actorID(ctx)
	d, err := s.dayOf(ctx, uid, s.myShares(ctx), date)
	if err != nil {
		return nil, err
	}
	st, _ := s.store.GetSettings(ctx, uid)
	day := &core.Day{Date: date}
	var logged, weighed, parts []string
	for _, rec := range d.recs {
		if rec.Kind == "purchase" {
			continue
		}
		it := core.DayItem{ID: "record:" + itoa(rec.ID), Title: recordTitle(rec), Sub: rec.ProName, Kind: recordKindWords[rec.Kind], Note: rec.Notes,
			URL: "/log/" + itoa(rec.ID)}
		if it.Sub == "" {
			it.Sub, it.Note = rec.Notes, ""
		}
		if rec.Cost > 0 {
			it.Amount, it.Currency = rec.Cost, rec.Currency
		}
		day.Items = append(day.Items, it)
		logged = append(logged, rec.PetName)
	}
	for _, w := range d.weights {
		it := core.DayItem{ID: "weight:" + itoa(w.ID), Title: w.PetName + " weighed " + weightWords(w.Kg, st.WeightUnit), Sub: w.Note, Kind: "weight",
			URL: "/pets/" + itoa(w.PetID)}
		if w.Change != nil && math.Abs(*w.Change) >= 0.005 {
			than := " more than last time"
			if *w.Change < 0 {
				than = " less than last time"
			}
			it.Sub, it.Note = weightWords(math.Abs(*w.Change), st.WeightUnit)+than, w.Note
		}
		day.Items = append(day.Items, it)
		weighed = append(weighed, w.PetName)
	}
	if n := len(logged); n > 0 {
		entries := "entries"
		if n == 1 {
			entries = "entry"
		}
		parts = append(parts, fmt.Sprintf("%d log %s for %s", n, entries, nameList(logged)))
	}
	if len(weighed) > 0 {
		parts = append(parts, nameList(weighed)+" weighed")
	}
	for _, b := range d.bdays {
		name, _ := b["name"].(string)
		pet, _ := b["pet_id"].(int64)
		it := core.DayItem{ID: "pet:" + itoa(pet), Title: name + "'s birthday", Kind: "birthday", URL: "/pets/" + itoa(pet)}
		if turns, _ := b["turns"].(*int); turns != nil && *turns > 0 {
			it.Sub = fmt.Sprintf("%d year%s old", *turns, plural(*turns))
		}
		day.Items = append(day.Items, it)
		parts = append(parts, it.Title)
	}
	if len(day.Items) == 0 {
		return nil, nil
	}
	day.Summary = upperFirst(strings.Join(parts, "; "))
	return day, nil
}

// ---------- widget ----------

// pocketWidget answers Pocket Hub: the care that needs doing, as on the
// first page — overdue first (the longest wait on top), then due today,
// then due soon. Someone without pets gets nothing to show.
func (s *Server) pocketWidget(r *http.Request) (*core.WidgetData, error) {
	ctx := r.Context()
	uid := actorID(ctx)
	shares := s.myShares(ctx)
	pets, err := s.store.ListPetsFor(ctx, uid, shares)
	if err != nil {
		return nil, err
	}
	if len(pets) == 0 {
		return nil, nil
	}
	care, err := s.store.ListCare(ctx, uid, store.CareFilter{Until: store.AddDays(store.Today(), 60), Shares: shares})
	if err != nil {
		return nil, err
	}
	w := &core.WidgetData{URL: "/care"}
	counts := map[string]int{}
	for _, j := range care {
		switch j.Status {
		case store.StatusOverdue, store.StatusDue, store.StatusSoon:
			counts[j.Status]++
			w.Items = append(w.Items, core.WidgetItem{ID: "care:" + itoa(j.ID), Title: careTitle(j), Detail: dueWords(j), URL: "/care/" + itoa(j.ID)})
		}
	}
	var parts []string
	for _, c := range []struct{ status, label string }{{store.StatusOverdue, "Overdue"}, {store.StatusDue, "Due today"}, {store.StatusSoon, "Due soon"}} {
		n := counts[c.status]
		w.Metrics = append(w.Metrics, core.Metric{Label: c.label, Value: strconv.Itoa(n)})
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ToLower(c.label)))
		}
	}
	w.Line = firstNonEmpty(strings.Join(parts, ", "), "Nothing needs doing right now")
	return w, nil
}

// ---------- capture ----------

// capturePet finds the pet a quick line is about and what is left to write
// down. The line may start with one of the person's pets' names (capitals
// do not matter; the longest name wins, a pet that is still around before
// one that is not). "Mia: threw up" and "Mia, threw up" use the name as a
// label, so it is dropped and the entry reads "Threw up"; "Mia threw up" is a
// sentence about her and stays whole. Without a name the line goes to
// the only pet, when there is exactly one to look after (or one at all).
func capturePet(pets []store.Pet, line string) (*store.Pet, string) {
	byName := make([]*store.Pet, 0, len(pets))
	var around []*store.Pet
	for i := range pets {
		byName = append(byName, &pets[i])
		if !pets[i].Archived && pets[i].PassedOn == "" {
			around = append(around, &pets[i])
		}
	}
	// ListPets has the pets that are still around first; keep that among equal lengths
	sort.SliceStable(byName, func(i, j int) bool { return len(byName[i].Name) > len(byName[j].Name) })
	text := []rune(line)
	for _, p := range byName {
		name := []rune(strings.TrimSpace(p.Name))
		if len(name) == 0 || len(text) <= len(name) || !strings.EqualFold(string(text[:len(name)]), string(name)) {
			continue
		}
		rest := strings.TrimSpace(string(text[len(name)+1:]))
		switch sep := text[len(name)]; {
		case rest == "":
		case sep == ':' || sep == ',':
			return p, upperFirst(rest)
		case unicode.IsSpace(sep):
			return p, upperFirst(line)
		}
	}
	switch {
	case len(around) == 1:
		return around[0], line
	case len(around) == 0 && len(pets) == 1:
		return &pets[0], line
	}
	return nil, line
}

// captured is the answer for a kept line: the entry with its pet in front,
// so the person sees where it went.
func captured(r *store.Record) *core.CaptureResult {
	return &core.CaptureResult{ID: "record:" + itoa(r.ID), Title: recordTitle(*r), URL: "/log/" + itoa(r.ID)}
}

// pocketCapture keeps a quick line from Pocket Hub as an entry in a pet's
// health log, kind "other", on the given day or today. Like POST /records
// with an external_id: the same request_id again answers with the entry made
// the first time and adds nothing.
func (s *Server) pocketCapture(r *http.Request, in core.CaptureInput) (*core.CaptureResult, error) {
	ctx := r.Context()
	uid := actorID(ctx)
	rec := store.Record{Date: firstNonEmpty(in.Date, store.Today()), Kind: "other", Source: firstNonEmpty(linkApp(ctx), "web"), ExternalID: "capture:" + in.RequestID}
	old, err := s.store.RecordByExternalID(ctx, uid, rec.ExternalID)
	if err == nil {
		return captured(old), nil // an identical retry
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	// the first line is the entry, anything after it the notes
	line, notes := in.Title, in.Text
	if line == "" {
		line, notes, _ = strings.Cut(in.Text, "\n")
	}
	line, notes = strings.Join(strings.Fields(line), " "), strings.TrimSpace(notes)
	pets, err := s.store.ListPetsFor(ctx, uid, s.myShares(ctx)) // shared pets may be logged too
	if err != nil {
		return nil, err
	}
	if len(pets) == 0 {
		return nil, fmt.Errorf("%w: add a pet in Pocket Pets first", core.ErrCapture)
	}
	pet, title := capturePet(pets, line)
	if pet == nil {
		return nil, fmt.Errorf("%w: start with the pet's name, e.g. \"Mia: …\"", core.ErrCapture)
	}
	if len(title) > 200 { // a long line: the start is the title, all of it is in the notes
		cut := title[:197]
		for !utf8.ValidString(cut) {
			cut = cut[:len(cut)-1]
		}
		title, notes = strings.TrimSpace(cut)+"…", strings.TrimSpace(title+"\n"+notes)
	}
	rec.PetID, rec.Title, rec.Notes, rec.Currency = pet.ID, title, notes, pet.Currency
	owner := pet.UserID // kept under the pet's owner, with who wrote it
	if !pet.Mine {
		rec.ByUserID = &uid
	}
	if err := s.store.CreateRecord(ctx, owner, &rec); err != nil {
		if errors.Is(err, store.ErrConflict) { // the same request, at the same moment
			if old, err := s.store.RecordByExternalID(ctx, uid, rec.ExternalID); err == nil {
				return captured(old), nil
			}
		}
		return nil, err
	}
	nr, err := s.store.GetRecord(ctx, owner, rec.ID)
	if err != nil {
		return nil, err
	}
	s.publish(ctx, owner, "pets.record_added", "record:"+itoa(rec.ID), byPayload(ctx, &petAccess{pet: pet, owner: owner, mine: pet.Mine}, recordPayload(nr)))
	return captured(nr), nil
}
