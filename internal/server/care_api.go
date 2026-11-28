package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

type careInput struct {
	PetID     *int64  `json:"pet_id"`
	ProID     *int64  `json:"pro_id"`
	Kind      *string `json:"kind"`
	Title     *string `json:"title"`
	Notes     *string `json:"notes"`
	EveryN    *int    `json:"every_n"`
	EveryUnit *string `json:"every_unit"`
	DueOn     *string `json:"due_on"`
	SoonDays  *int    `json:"soon_days"`
	EstCost   *int64  `json:"est_cost"`
	Paused    *bool   `json:"paused"`
	LastDone  *string `json:"last_done"`
}

func (in careInput) apply(j *store.Care, keys map[string]bool) string {
	if in.PetID != nil {
		j.PetID = *in.PetID
	}
	trimP(&j.Kind, in.Kind)
	if keys["pro_id"] {
		j.ProID = in.ProID
	}
	trimP(&j.Title, in.Title)
	trimP(&j.Notes, in.Notes)
	if in.EveryN != nil {
		j.EveryN = *in.EveryN
	}
	if in.EveryUnit != nil {
		j.EveryUnit = *in.EveryUnit
	}
	trimP(&j.DueOn, in.DueOn)
	trimP(&j.LastDone, in.LastDone)
	if in.SoonDays != nil {
		j.SoonDays = *in.SoonDays
	}
	if keys["est_cost"] {
		j.EstCost = in.EstCost
	}
	if in.Paused != nil {
		j.Paused = *in.Paused
	}
	switch {
	case j.PetID <= 0:
		return "choose the pet"
	case !oneOf(j.Kind, careKinds):
		return "unknown kind of care"
	case j.Title == "" || len(j.Title) > 160:
		return "care needs a title (up to 160 characters)"
	case j.EveryN < 0 || j.EveryN > 1000:
		return "repeat every 1 to 1000 units, or 0 for once"
	case !store.ValidUnit(j.EveryUnit):
		return "the repeat unit is day, week, month or year"
	case j.DueOn == "" || !validDate(j.DueOn):
		return "the due date is YYYY-MM-DD"
	case !validDate(j.LastDone):
		return "the last done date is YYYY-MM-DD"
	case j.SoonDays < 0 || j.SoonDays > 365:
		return "remind 0 to 365 days before"
	case j.EstCost != nil && *j.EstCost < 0:
		return "the cost can't be negative"
	}
	return ""
}

func (s *Server) handleListCare(w http.ResponseWriter, r *http.Request) {
	js, err := s.store.ListCare(r.Context(), actorID(r.Context()), store.CareFilter{PetID: int64(queryInt(r, "pet_id")), Kind: r.URL.Query().Get("kind"),
		Q: strings.TrimSpace(r.URL.Query().Get("q")), All: queryBool(r, "all"), Shares: s.myShares(r.Context())})
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	writeJSON(w, http.StatusOK, js)
}

// handleDue is what needs doing: overdue, due today, due soon, and the next
// ?days (default 30) — the briefing's pet care section.
func (s *Server) handleDue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	days := queryInt(r, "days")
	if days <= 0 || days > 366 {
		days = 30
	}
	today := store.Today()
	js, err := s.store.ListCare(ctx, actorID(ctx), store.CareFilter{PetID: int64(queryInt(r, "pet_id")), Until: store.AddDays(today, days), Shares: s.myShares(ctx)})
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	out := map[string][]store.Care{"overdue": {}, "due": {}, "soon": {}, "upcoming": {}}
	for _, j := range js {
		switch j.Status {
		case store.StatusOverdue, store.StatusDue, store.StatusSoon:
			out[j.Status] = append(out[j.Status], j)
		default:
			out["upcoming"] = append(out["upcoming"], j)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"today": today, "days": days, "overdue": out["overdue"], "due": out["due"], "soon": out["soon"], "upcoming": out["upcoming"],
		"counts": map[string]int{"overdue": len(out["overdue"]), "due": len(out["due"]), "soon": len(out["soon"]), "upcoming": len(out["upcoming"])}})
}

func (s *Server) handleGetCare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, a, err := s.accessCare(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	recs, _, _ := s.store.ListRecords(ctx, a.owner, store.RecordFilter{CareID: j.ID, Limit: 50})
	for i := range recs {
		recs[i].Mine = a.mine
	}
	out := map[string]any{"care": j, "records": recs, "task_url": "", "calendar_url": ""}
	if j.TaskID != nil && a.mine { // the owner's task and calendar, not the viewer's
		out["task_url"] = s.siblingLink(ctx, uid, appTasks, "/tasks/"+itoa(*j.TaskID))
	}
	if j.CalEventID != nil && a.mine {
		out["calendar_url"] = s.siblingLink(ctx, uid, appCalendar, "/?date="+j.DueOn)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) newCare(ctx context.Context, uid int64, in careInput, keys map[string]bool) (*store.Care, string, error) {
	j := store.Care{Kind: "other", EveryUnit: "month", SoonDays: 7, Source: firstNonEmpty(linkApp(ctx), "web")}
	if in.PetID == nil {
		if ps, _ := s.store.ListPets(ctx, uid); len(ps) == 1 {
			j.PetID = ps[0].ID
		}
	}
	if in.DueOn == nil || *in.DueOn == "" {
		j.DueOn = store.Today()
		if in.LastDone != nil && validDate(*in.LastDone) && *in.LastDone != "" && in.EveryN != nil && *in.EveryN > 0 {
			j.DueOn = store.AddInterval(*in.LastDone, *in.EveryN, firstNonEmpty(strPtr(in.EveryUnit), "month"))
		}
	}
	if msg := in.apply(&j, keys); msg != "" {
		return nil, msg, nil
	}
	if _, err := s.ownPet(ctx, j.PetID); err != nil { // the care plan is the owner's
		return nil, "", err
	}
	if err := s.store.CreateCare(ctx, uid, &j); err != nil {
		return nil, "", err
	}
	nj, err := s.store.GetCare(ctx, uid, j.ID)
	return nj, "", err
}

func strPtr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) handleCreateCare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var in careInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	j, msg, err := s.newCare(ctx, uid, in, keys)
	if msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err != nil {
		s.fail(w, err, "add care")
		return
	}
	s.syncCalendarSoon(uid)
	writeJSON(w, http.StatusCreated, j)
}

// handleCreateCareBulk adds several at once (suggestions picked for a pet).
func (s *Server) handleCreateCareBulk(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var in struct {
		Care []map[string]any `json:"care"`
	}
	if err := decode(r, &in); err != nil || len(in.Care) == 0 || len(in.Care) > 50 {
		writeErr(w, http.StatusBadRequest, "send 1 to 50 pieces of care")
		return
	}
	out := []store.Care{}
	for _, raw := range in.Care {
		var ji careInput
		keys := map[string]bool{}
		for k := range raw {
			keys[k] = true
		}
		if err := remarshal(raw, &ji); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid care")
			return
		}
		j, msg, err := s.newCare(ctx, uid, ji, keys)
		if msg != "" {
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
		if err != nil {
			s.fail(w, err, "add care")
			return
		}
		out = append(out, *j)
	}
	s.syncCalendarSoon(uid)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) handleUpdateCare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, err := s.ownCare(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	var in careInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := in.apply(j, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.UpdateCare(ctx, uid, j); err != nil {
		s.fail(w, err, "save care")
		return
	}
	_ = s.store.SetCareCalendar(ctx, uid, j.ID, j.CalEventID, "")
	s.syncCalendarSoon(uid)
	nj, _ := s.store.GetCare(ctx, uid, j.ID)
	writeJSON(w, http.StatusOK, nj)
}

func (s *Server) handleDeleteCare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, err := s.ownCare(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	if err := s.store.DeleteCare(ctx, uid, j.ID); err != nil {
		s.fail(w, err, "delete care")
		return
	}
	s.dropCalendarEvents(uid, []store.Care{*j})
	w.WriteHeader(http.StatusNoContent)
}

// doneInput is "I did it": when, and what to write in the log.
type doneInput struct {
	Date       string  `json:"date"`
	Log        *bool   `json:"log"` // default true
	Title      string  `json:"title"`
	Kind       string  `json:"kind"`
	Notes      string  `json:"notes"`
	ValidUntil string  `json:"valid_until"` // a vaccine holds until (default: the next due date)
	Cost       int64   `json:"cost"`
	ProID      *int64  `json:"pro_id"`
	Money      *bool   `json:"money"` // book the cost in Pocket Money (default: the setting)
	AccountID  int64   `json:"account_id"`
	CategoryID int64   `json:"category_id"`
	ExternalID string  `json:"external_id"`
	Reading    *string `json:"-"`
}

// handleCareDone marks care done: a log entry (with its cost booked in
// Pocket Money when asked) and, for care that comes back, the next date.
func (s *Server) handleCareDone(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, a, err := s.accessCare(ctx, idParam(r, "id")) // the owner and anyone the pet is shared with
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	owner := a.owner
	var in doneInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if in.Date == "" {
		in.Date = store.Today()
	}
	if !validDate(in.Date) || in.Date > store.AddDays(store.Today(), 1) {
		writeErr(w, http.StatusBadRequest, "the date is YYYY-MM-DD, today or earlier")
		return
	}
	if j.FinishedAt != "" {
		writeErr(w, http.StatusConflict, "this was done already")
		return
	}
	var rec *store.Record
	if in.Log == nil || *in.Log {
		kind := firstNonEmpty(in.Kind, recordKindFor(j.Kind))
		if !oneOf(kind, recordKinds) || in.Cost < 0 || !validDate(in.ValidUntil) {
			writeErr(w, http.StatusBadRequest, "unknown kind, a negative cost or a wrong date")
			return
		}
		pro := in.ProID
		if pro == nil {
			pro = j.ProID
		}
		pro = s.ownersPro(ctx, owner, pro)
		valid := in.ValidUntil
		if valid == "" && kind == "vaccine" && j.Recurring() {
			valid = store.AddInterval(in.Date, j.EveryN, j.EveryUnit)
		}
		rec = &store.Record{PetID: j.PetID, CareID: &j.ID, ProID: pro, Date: in.Date, Kind: kind, ValidUntil: valid,
			Title: firstNonEmpty(strings.TrimSpace(in.Title), j.Title), Notes: strings.TrimSpace(in.Notes), Cost: in.Cost, Currency: j.Currency,
			Source: firstNonEmpty(linkApp(ctx), "web"), ExternalID: strings.TrimSpace(in.ExternalID), ByUserID: byMe(ctx, a)}
	}
	if err := s.store.CompleteCare(ctx, owner, j, in.Date, rec); err != nil {
		s.fail(w, err, "mark done")
		return
	}
	out := map[string]any{"care": j}
	if rec != nil {
		nr, _ := s.store.GetRecord(ctx, owner, rec.ID)
		out["record"] = nr
		if rec.Cost > 0 && s.wantsMoney(ctx, uid, in.Money) { // booked in the Money of whoever paid
			out["money"] = s.bookRecord(ctx, uid, nr, in.AccountID, in.CategoryID)
		}
		s.publish(ctx, owner, "pets.record_added", "record:"+itoa(rec.ID), byPayload(ctx, a, recordPayload(nr)))
	}
	nj, _ := s.store.GetCare(ctx, owner, j.ID)
	nj.Mine = a.mine
	out["care"] = nj
	s.publish(ctx, owner, "pets.care_done", "care:"+itoa(j.ID), byPayload(ctx, a, map[string]any{"care_id": j.ID, "kind": j.Kind, "title": j.Title, "pet": j.PetName,
		"date": in.Date, "next_due": nj.DueOn, "recurring": j.Recurring(), "cost": in.Cost, "currency": j.Currency}))
	s.syncCalendarSoon(owner)
	writeJSON(w, http.StatusOK, out)
}

// handleCareSkip moves recurring care on by one interval without a log entry.
func (s *Server) handleCareSkip(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, err := s.ownCare(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	if !j.Recurring() {
		writeErr(w, http.StatusBadRequest, "only care that comes back can be skipped")
		return
	}
	j.DueOn = store.AddInterval(j.DueOn, j.EveryN, j.EveryUnit)
	for j.DueOn < store.Today() {
		j.DueOn = store.AddInterval(j.DueOn, j.EveryN, j.EveryUnit)
	}
	if err := s.store.UpdateCare(ctx, uid, j); err != nil {
		s.fail(w, err, "skip")
		return
	}
	_ = s.store.SetCareCalendar(ctx, uid, j.ID, j.CalEventID, "")
	s.syncCalendarSoon(uid)
	nj, _ := s.store.GetCare(ctx, uid, j.ID)
	writeJSON(w, http.StatusOK, nj)
}

// handleCareSnooze moves the due date by ?days (from today when overdue).
func (s *Server) handleCareSnooze(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, err := s.ownCare(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	var in struct {
		Days int `json:"days"`
	}
	if err := decode(r, &in); err != nil || in.Days < 1 || in.Days > 365 {
		writeErr(w, http.StatusBadRequest, "snooze 1 to 365 days")
		return
	}
	from := j.DueOn
	if from < store.Today() {
		from = store.Today()
	}
	j.DueOn = store.AddDays(from, in.Days)
	if err := s.store.UpdateCare(ctx, uid, j); err != nil {
		s.fail(w, err, "snooze")
		return
	}
	_ = s.store.SetCareCalendar(ctx, uid, j.ID, j.CalEventID, "")
	s.syncCalendarSoon(uid)
	nj, _ := s.store.GetCare(ctx, uid, j.ID)
	writeJSON(w, http.StatusOK, nj)
}

// handleCareTask adds the care to the person's Pocket Tasks.
func (s *Server) handleCareTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	j, err := s.ownCare(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "care")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, err := s.clients(cctx, uid).conn(cctx, appTasks, scopeTasksWrite)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	title := careTitle(*j)
	notes := strings.TrimSpace(j.Notes + "\n\n" + fmt.Sprintf("From Pocket Pets (%s).", j.PetName))
	t, err := conn.client.CreateTask(cctx, title, notes, j.DueOn, s.cfg.BaseURL+"/care/"+itoa(j.ID))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "Pocket Tasks: "+err.Error())
		return
	}
	_ = s.store.SetCareTask(ctx, uid, j.ID, &t.ID)
	writeJSON(w, http.StatusOK, map[string]any{"task_id": t.ID, "task_url": strings.TrimRight(conn.public, "/") + "/tasks/" + itoa(t.ID), "via": conn.via})
}

// careTitle is the care's title with the pet's name in front, unless it is
// already in it: "Luna: Rabies booster".
func careTitle(j store.Care) string {
	if j.PetName != "" && !strings.Contains(strings.ToLower(j.Title), strings.ToLower(j.PetName)) {
		return j.PetName + ": " + j.Title
	}
	return j.Title
}
