package server

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// endingItem is something that runs out: a vaccine, the insurance.
type endingItem struct {
	Kind     string `json:"kind"` // vaccine | insurance
	PetID    int64  `json:"pet_id"`
	Pet      string `json:"pet"`
	Title    string `json:"title"`
	Until    string `json:"until"`
	DaysLeft int    `json:"days_left"`
	RecordID int64  `json:"record_id,omitempty"`
}

// endings lists vaccines and insurance that end within days (or ended in
// the last 30), soonest first — only the latest vaccine of each name counts.
func (s *Server) endings(ctx context.Context, uid int64, pets []store.Pet, days int) []endingItem {
	today := store.Today()
	out := []endingItem{}
	in := func(until string) bool {
		if until == "" {
			return false
		}
		d := store.DaysBetween(today, until)
		return d <= days && d >= -30
	}
	for _, p := range pets {
		if p.Archived || p.PassedOn != "" {
			continue
		}
		if in(p.InsuredUntil) {
			out = append(out, endingItem{Kind: "insurance", PetID: p.ID, Pet: p.Name, Title: firstNonEmpty(p.Insurer, "Insurance"), Until: p.InsuredUntil,
				DaysLeft: store.DaysBetween(today, p.InsuredUntil)})
		}
		recs, _, _ := s.store.ListRecords(ctx, uid, store.RecordFilter{PetID: p.ID, Kind: "vaccine"})
		for _, v := range vaccineViews(recs, today) {
			until, _ := v["valid_until"].(string)
			if in(until) {
				out = append(out, endingItem{Kind: "vaccine", PetID: p.ID, Pet: p.Name, Title: v["title"].(string), Until: until,
					DaysLeft: store.DaysBetween(today, until), RecordID: v["record_id"].(int64)})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Until < out[j].Until })
	return out
}

// birthdays are the pets turning a year older within days.
func birthdays(pets []store.Pet, days int) []map[string]any {
	today := store.Today()
	out := []map[string]any{}
	for _, p := range pets {
		if p.Birthday == "" || store.DaysBetween(today, p.Birthday) > days {
			continue
		}
		age, _ := store.Age(p.BornOn, p.Birthday)
		out = append(out, map[string]any{"pet_id": p.ID, "name": p.Name, "species": p.Species, "date": p.Birthday, "turns": age, "days_left": store.DaysBetween(today, p.Birthday)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["date"].(string) < out[j]["date"].(string) })
	return out
}

// awayView is a coming trip from Pocket Travel with the care that falls due
// while the person is away.
type awayView struct {
	TripID      int64        `json:"trip_id"`
	Name        string       `json:"name"`
	Destination string       `json:"destination"`
	Start       string       `json:"start"`
	End         string       `json:"end"`
	DaysUntil   int          `json:"days_until"`
	Due         []store.Care `json:"due"`
	URL         string       `json:"url"`
}

// tripsAway asks Pocket Travel for trips starting within days (or under way).
// Not connected = nothing, quietly; the second value says why when it failed.
func (s *Server) tripsAway(ctx context.Context, uid int64, days int) ([]awayView, string) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := optional(s.clients(cctx, uid).conn(cctx, appTravel, scopeTripsRead))
	if err != nil {
		return []awayView{}, err.Error()
	}
	if conn == nil {
		return []awayView{}, ""
	}
	trips, err := conn.client.Trips(cctx)
	if err != nil {
		return []awayView{}, "Pocket Travel: " + err.Error()
	}
	today := store.Today()
	care, _ := s.store.ListCare(ctx, uid, store.CareFilter{Until: store.AddDays(today, days+60)})
	out := []awayView{}
	for _, t := range trips {
		if t.Archived || t.StartDate == "" || !validDate(t.StartDate) || !validDate(t.EndDate) {
			continue
		}
		end := firstNonEmpty(t.EndDate, t.StartDate)
		if end < today || store.DaysBetween(today, t.StartDate) > days || strings.EqualFold(t.Status, "cancelled") {
			continue
		}
		v := awayView{TripID: t.ID, Name: t.Name, Destination: t.Destination, Start: t.StartDate, End: end, DaysUntil: store.DaysBetween(today, t.StartDate),
			Due: []store.Care{}, URL: strings.TrimRight(conn.public, "/") + "/trips/" + itoa(t.ID)}
		for _, c := range care {
			if c.DueOn >= t.StartDate && c.DueOn <= end {
				v.Due = append(v.Due, c)
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, ""
}

// handleOverview is the first page: what needs doing, what is coming, what
// runs out, birthdays, trips, what was done lately and what it cost.
func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	pet := int64(queryInt(r, "pet_id"))
	today := store.Today()
	pets, err := s.store.ListPets(ctx, uid)
	if err != nil {
		s.fail(w, err, "overview")
		return
	}
	scope := pets
	if pet > 0 {
		scope = []store.Pet{}
		for _, p := range pets {
			if p.ID == pet {
				scope = append(scope, p)
			}
		}
	}
	care, _ := s.store.ListCare(ctx, uid, store.CareFilter{PetID: pet, Until: store.AddDays(today, 60)})
	attention, upcoming := []store.Care{}, []store.Care{}
	counts := map[string]int{"overdue": 0, "due": 0, "soon": 0}
	for _, j := range care {
		switch j.Status {
		case store.StatusOverdue, store.StatusDue, store.StatusSoon:
			attention = append(attention, j)
			counts[j.Status]++
		default:
			upcoming = append(upcoming, j)
		}
	}
	if len(upcoming) > 8 {
		upcoming = upcoming[:8]
	}
	recent, _, _ := s.store.ListRecords(ctx, uid, store.RecordFilter{PetID: pet, Limit: 6})
	away, awayErr := s.tripsAway(ctx, uid, 45)
	yearFrom := today[:4] + "-01-01"
	spentYear, _ := s.store.Spending(ctx, uid, pet, "year", yearFrom, today)
	lastYear, _ := s.store.Spending(ctx, uid, pet, "year", store.AddDays(yearFrom, -365)[:4]+"-01-01", store.AddDays(today, -365))
	writeJSON(w, http.StatusOK, map[string]any{"today": today, "pets": pets, "counts": counts, "attention": attention, "upcoming": upcoming, "recent": recent,
		"ending": s.endings(ctx, uid, scope, 60), "birthdays": birthdays(scope, 30), "away": away, "away_error": awayErr,
		"spent_year": spentYear, "spent_last_year_to_date": lastYear})
}

// handleDay is one day with the pets: what was done, weighed and due — what
// Pocket Day writes into the journal.
func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	date := chi.URLParam(r, "date")
	if !validDate(date) || date == "" {
		writeErr(w, http.StatusBadRequest, "the date is YYYY-MM-DD")
		return
	}
	recs, _, err := s.store.ListRecords(ctx, uid, store.RecordFilter{From: date, To: date})
	if err != nil {
		s.fail(w, err, "day")
		return
	}
	weights := []store.Weight{}
	all, _ := s.store.ListWeights(ctx, uid, 0, 0)
	for _, wt := range all {
		if wt.WeighedOn == date {
			weights = append(weights, wt)
		}
	}
	due, _ := s.store.ListCare(ctx, uid, store.CareFilter{Until: date})
	dueThat := []store.Care{}
	for _, j := range due {
		if j.DueOn == date {
			dueThat = append(dueThat, j)
		}
	}
	bdays := []map[string]any{}
	if pets, err := s.store.ListPets(ctx, uid); err == nil {
		for _, p := range pets {
			if p.BornOn != "" && len(p.BornOn) == 10 && p.BornOn[5:] == date[5:] && p.BornOn < date && p.PassedOn == "" {
				age, _ := store.Age(p.BornOn, date)
				bdays = append(bdays, map[string]any{"pet_id": p.ID, "name": p.Name, "turns": age})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": date, "records": recs, "weights": weights, "due": dueThat, "birthdays": bdays})
}

// handleSearch looks through pets, care, the log and the vets and sitters.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 200 {
		writeErr(w, http.StatusBadRequest, "search for 1 to 200 characters")
		return
	}
	limit := queryInt(r, "limit")
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	lq := strings.ToLower(q)
	pets := []store.Pet{}
	ps, _ := s.store.ListPets(ctx, uid)
	for _, p := range ps {
		hay := strings.ToLower(strings.Join([]string{p.Name, p.Species, p.Breed, p.Color, p.Microchip, p.PassportNo, p.Insurer, p.PolicyNo, p.Food,
			p.Allergies, p.Conditions, p.Notes}, " "))
		if strings.Contains(hay, lq) {
			pets = append(pets, p)
		}
	}
	care, _ := s.store.ListCare(ctx, uid, store.CareFilter{Q: q})
	recs, _, _ := s.store.ListRecords(ctx, uid, store.RecordFilter{Q: q, Limit: limit})
	pros, _ := s.store.ListPros(ctx, uid, q)
	cut := func(n int) int {
		if n > limit {
			return limit
		}
		return n
	}
	writeJSON(w, http.StatusOK, map[string]any{"query": q, "pets": pets[:cut(len(pets))], "care": care[:cut(len(care))], "records": recs, "pros": pros[:cut(len(pros))]})
}
