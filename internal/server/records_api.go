package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/pocket"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

func remarshal(in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

type recordInput struct {
	PetID      *int64  `json:"pet_id"`
	CareID     *int64  `json:"care_id"`
	ProID      *int64  `json:"pro_id"`
	Date       *string `json:"date"`
	Kind       *string `json:"kind"`
	Title      *string `json:"title"`
	Notes      *string `json:"notes"`
	ValidUntil *string `json:"valid_until"`
	Cost       *int64  `json:"cost"`
	Currency   *string `json:"currency"`
	ExternalID *string `json:"external_id"`

	Money      *bool `json:"money"` // book in Pocket Money (create: default the setting)
	AccountID  int64 `json:"account_id"`
	CategoryID int64 `json:"category_id"`
}

func (in recordInput) apply(r *store.Record, keys map[string]bool) string {
	if in.PetID != nil {
		r.PetID = *in.PetID
	}
	if keys["care_id"] {
		r.CareID = in.CareID
	}
	if keys["pro_id"] {
		r.ProID = in.ProID
	}
	trimP(&r.Date, in.Date)
	trimP(&r.Kind, in.Kind)
	trimP(&r.Title, in.Title)
	trimP(&r.Notes, in.Notes)
	trimP(&r.ValidUntil, in.ValidUntil)
	if in.Cost != nil {
		r.Cost = *in.Cost
	}
	if in.Currency != nil && cleanCurrency(*in.Currency) != "" {
		r.Currency = cleanCurrency(*in.Currency)
	}
	switch {
	case r.PetID <= 0:
		return "choose the pet"
	case r.Title == "" || len(r.Title) > 200:
		return "a log entry needs a title (up to 200 characters)"
	case r.Date == "" || !validDate(r.Date):
		return "the date is YYYY-MM-DD"
	case !oneOf(r.Kind, recordKinds):
		return "kind is vet_visit, vaccine, treatment, medication, grooming, symptom, test, surgery, purchase or other"
	case !validDate(r.ValidUntil):
		return "valid until is YYYY-MM-DD"
	case r.Cost < 0 || r.Cost > 1e12:
		return "the cost looks wrong"
	}
	return ""
}

func recordPayload(r *store.Record) map[string]any {
	if r == nil {
		return map[string]any{}
	}
	return map[string]any{"record_id": r.ID, "pet_id": r.PetID, "date": r.Date, "kind": r.Kind, "title": r.Title, "pet": r.PetName, "species": r.PetSpecies,
		"pro": r.ProName, "valid_until": r.ValidUntil, "cost": r.Cost, "currency": r.Currency, "care_id": r.CareID}
}

func (s *Server) handleListRecords(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := queryInt(r, "limit")
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	from, to := q.Get("from"), q.Get("to")
	if !validDate(from) || !validDate(to) {
		writeErr(w, http.StatusBadRequest, "dates are YYYY-MM-DD")
		return
	}
	recs, total, err := s.store.ListRecords(r.Context(), actorID(r.Context()), store.RecordFilter{PetID: int64(queryInt(r, "pet_id")),
		ProID: int64(queryInt(r, "pro_id")), Kind: q.Get("kind"), From: from, To: to, Q: strings.TrimSpace(q.Get("q")), Limit: limit, Offset: queryInt(r, "offset"),
		Shares: s.myShares(r.Context())})
	if err != nil {
		s.fail(w, err, "log")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": recs, "total": total, "limit": limit, "offset": queryInt(r, "offset")})
}

func (s *Server) handleGetRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	rec, a, err := s.accessRecord(ctx, idParam(r, "id"), false)
	if err != nil {
		s.fail(w, err, "log entry")
		return
	}
	atts, _ := s.store.ListAttachments(ctx, a.owner, "record", rec.ID)
	out := map[string]any{"record": rec, "attachments": s.attachmentViews(ctx, uid, atts), "money_url": ""}
	if rec.MoneyTxID != nil && rec.MoneyUserID != nil && *rec.MoneyUserID == uid { // only the payer's own Money
		out["money_url"] = s.siblingLink(ctx, uid, appMoney, "/transactions/"+itoa(*rec.MoneyTxID))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var in recordInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	rec := store.Record{Date: store.Today(), Kind: "vet_visit", Source: firstNonEmpty(linkApp(ctx), "web")}
	shares := s.myShares(ctx)
	if in.ExternalID != nil {
		rec.ExternalID = strings.TrimSpace(*in.ExternalID)
		if rec.ExternalID != "" {
			if old, err := s.store.RecordByExternalID(ctx, uid, rec.ExternalID); err == nil {
				writeJSON(w, http.StatusOK, old) // an identical retry
				return
			}
		}
	}
	if in.CareID != nil && in.PetID == nil {
		if j, _, err := s.accessCare(ctx, *in.CareID); err == nil {
			rec.PetID = j.PetID
		}
	}
	if in.PetID == nil && rec.PetID == 0 {
		if ps, _ := s.store.ListPetsFor(ctx, uid, shares); len(ps) == 1 {
			rec.PetID = ps[0].ID
		}
	}
	if msg := in.apply(&rec, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	a, err := s.accessPet(ctx, rec.PetID) // own pet, or one shared with the person
	if err != nil {
		s.fail(w, err, "pet")
		return
	}
	owner := a.owner
	if rec.Currency == "" {
		rec.Currency = a.pet.Currency
	}
	if !a.mine {
		rec.ProID, rec.ByUserID = s.ownersPro(ctx, owner, rec.ProID), byMe(ctx, a)
	}
	if err := s.store.CreateRecord(ctx, owner, &rec); err != nil {
		s.fail(w, err, "add to the log")
		return
	}
	nr, _ := s.store.GetRecord(ctx, owner, rec.ID)
	nr.Mine = a.mine
	out := map[string]any{"record": nr}
	if nr.Cost > 0 && linkApp(ctx) == "" && s.wantsMoney(ctx, uid, in.Money) {
		out["money"] = s.bookRecord(ctx, uid, nr, in.AccountID, in.CategoryID)
		nr, _ = s.store.GetRecord(ctx, owner, rec.ID)
		nr.Mine = a.mine
		out["record"] = nr
	}
	s.publish(ctx, owner, "pets.record_added", "record:"+itoa(rec.ID), byPayload(ctx, a, recordPayload(nr)))
	writeJSON(w, http.StatusCreated, out)
}

// linkMayChange: a link token may only change what its own app logged.
func linkMayChange(ctx context.Context, source string) bool {
	app := linkApp(ctx)
	return app == "" || app == source
}

func (s *Server) handleUpdateRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	rec, a, err := s.accessRecord(ctx, idParam(r, "id"), true) // the owner, or whoever wrote it
	if err != nil {
		s.fail(w, err, "log entry")
		return
	}
	if !linkMayChange(ctx, rec.Source) {
		writeErr(w, http.StatusForbidden, "this app may change only what it logged itself")
		return
	}
	var in recordInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	pet := rec.PetID
	if msg := in.apply(rec, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if !a.mine {
		if rec.PetID != pet { // the entry stays with the shared pet
			s.fail(w, errOwnerOnly, "save log entry")
			return
		}
		if keys["pro_id"] {
			rec.ProID = s.ownersPro(ctx, a.owner, rec.ProID)
		}
	}
	if err := s.store.UpdateRecord(ctx, a.owner, rec); err != nil {
		s.fail(w, err, "save log entry")
		return
	}
	nr, _ := s.store.GetRecord(ctx, a.owner, rec.ID)
	nr.Mine = a.mine
	out := map[string]any{"record": nr}
	s.publish(ctx, a.owner, "pets.record_saved", "record:"+itoa(nr.ID), byPayload(ctx, a, recordPayload(nr)))
	switch {
	case nr.MoneyTxID != nil:
		out["money"] = s.syncRecordMoney(ctx, uid, nr)
	case in.Money != nil && *in.Money && nr.Cost > 0:
		out["money"] = s.bookRecord(ctx, uid, nr, in.AccountID, in.CategoryID)
	}
	nr, _ = s.store.GetRecord(ctx, a.owner, rec.ID)
	nr.Mine = a.mine
	out["record"] = nr
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	rec, a, err := s.accessRecord(ctx, idParam(r, "id"), true)
	if err != nil {
		s.fail(w, err, "log entry")
		return
	}
	if !linkMayChange(ctx, rec.Source) {
		writeErr(w, http.StatusForbidden, "this app may change only what it logged itself")
		return
	}
	var moneyNote string
	if rec.MoneyTxID != nil {
		if res := s.unbookRecord(ctx, uid, rec); !res.OK {
			moneyNote = res.Error
		}
	}
	if err := s.store.DeleteRecord(ctx, a.owner, rec.ID); err != nil {
		s.fail(w, err, "delete log entry")
		return
	}
	if moneyNote != "" {
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "money_error": moneyNote})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRecordMoney books an entry's cost in Pocket Money now.
func (s *Server) handleRecordMoney(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	rec, _, err := s.accessRecord(ctx, idParam(r, "id"), true)
	if err != nil {
		s.fail(w, err, "log entry")
		return
	}
	var in struct {
		AccountID  int64 `json:"account_id"`
		CategoryID int64 `json:"category_id"`
	}
	_ = decode(r, &in)
	if rec.Cost <= 0 {
		writeErr(w, http.StatusBadRequest, "there is no cost to book")
		return
	}
	if rec.MoneyTxID != nil {
		writeJSON(w, http.StatusOK, s.syncRecordMoney(ctx, uid, rec))
		return
	}
	writeJSON(w, http.StatusOK, s.bookRecord(ctx, uid, rec, in.AccountID, in.CategoryID))
}

// ---------- spending ----------

// handleSpending is what the pets cost: per month for ?months (default 12),
// per kind, per pet and per year, in each currency.
func (s *Server) handleSpending(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	months := queryInt(r, "months")
	if months <= 0 || months > 120 {
		months = 12
	}
	pet := int64(queryInt(r, "pet_id"))
	today := store.Today()
	t, _ := store.ParseDate(today)
	from := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0).Format("2006-01-02")
	shares := s.myShares(ctx)
	byMonth, err := s.store.Spending(ctx, uid, shares, pet, "month", from, today)
	if err != nil {
		s.fail(w, err, "spending")
		return
	}
	byKind, _ := s.store.Spending(ctx, uid, shares, pet, "kind", from, today)
	byPet, _ := s.store.Spending(ctx, uid, shares, pet, "pet", from, today)
	byYear, _ := s.store.Spending(ctx, uid, shares, pet, "year", "0000-01-01", today)
	sort.Slice(byPet, func(i, j int) bool { return byPet[i].Total > byPet[j].Total })
	monthsList := []string{}
	for m := from[:7]; m <= today[:7]; {
		monthsList = append(monthsList, m)
		mt, _ := store.ParseDate(m + "-01")
		m = mt.AddDate(0, 1, 0).Format("2006-01")
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": today, "months": monthsList, "by_month": byMonth, "by_kind": byKind, "by_pet": byPet, "by_year": byYear})
}

// ---------- Pocket Money ----------

// moneyResult says what happened to a booking.
type moneyResult struct {
	OK      bool   `json:"ok"`
	TxID    int64  `json:"tx_id,omitempty"`
	Account string `json:"account,omitempty"`
	URL     string `json:"url,omitempty"`
	Via     string `json:"via,omitempty"`
	Error   string `json:"error,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
}

// wantsMoney is the person's choice for this cost: the form's tick, else
// the setting — and only when Money is connected at all.
func (s *Server) wantsMoney(ctx context.Context, uid int64, asked *bool) bool {
	st, _ := s.store.GetSettings(ctx, uid)
	mode, _, token, _ := connSettings(st, appMoney)
	if s.connMode(mode, token) == modeOff {
		return false
	}
	if asked != nil {
		return *asked
	}
	return st.MoneyBook
}

// petCategoryWords match a Money category for pet costs by name.
var petCategoryWords = []string{"pets", "pet", "pet care", "animals", "vet", "veterinary", "ljubimci", "kućni ljubimci", "kucni ljubimci", "životinje", "zivotinje", "veterinar", "dog", "cat"}

func pickAccount(accts []pocket.Account, want, setting int64) *pocket.Account {
	for _, id := range []int64{want, setting} {
		for i := range accts {
			if id > 0 && accts[i].ID == id {
				return &accts[i]
			}
		}
	}
	for i := range accts {
		if accts[i].Everyday {
			return &accts[i]
		}
	}
	if len(accts) > 0 {
		return &accts[0]
	}
	return nil
}

func pickCategory(cats []pocket.Category, want, setting int64) int64 {
	for _, id := range []int64{want, setting} {
		for _, c := range cats {
			if id > 0 && c.ID == id {
				return c.ID
			}
		}
	}
	for _, w := range petCategoryWords {
		for _, c := range cats {
			if strings.EqualFold(c.Name, w) {
				return c.ID
			}
		}
	}
	for _, w := range petCategoryWords {
		for _, c := range cats {
			if strings.Contains(strings.ToLower(c.FullName+" "+c.Name), w) {
				return c.ID
			}
		}
	}
	return 0
}

func (s *Server) moneyTx(ctx context.Context, uid int64, rec *store.Record) pocket.Tx {
	desc := rec.Title
	if rec.PetName != "" && !strings.Contains(strings.ToLower(desc), strings.ToLower(rec.PetName)) {
		desc = rec.PetName + ": " + desc
	}
	tags := []string{"pets"}
	if p, err := s.store.GetPet(ctx, rec.UserID, rec.PetID); err == nil && p.MoneyTag != "" {
		tags = append(tags, p.MoneyTag)
	}
	return pocket.Tx{Date: rec.Date, Amount: rec.Cost, Currency: rec.Currency, Description: desc, Payee: rec.ProName, Tags: tags,
		Notes: strings.TrimSpace(fmt.Sprintf("Pocket Pets — %s (%s). %s", rec.PetName, strings.ReplaceAll(rec.Kind, "_", " "), rec.Notes)), ExternalID: fmt.Sprintf("pets:record:%d", rec.ID)}
}

// bookRecord creates the transaction for an entry's cost, as the person,
// and remembers it. Errors come back as text; the entry itself is kept.
func (s *Server) bookRecord(ctx context.Context, uid int64, rec *store.Record, accountID, categoryID int64) moneyResult {
	s.moneyMu.Lock()
	defer s.moneyMu.Unlock()
	if rec.MoneyTxID != nil {
		return moneyResult{OK: true, TxID: *rec.MoneyTxID, Skipped: true}
	}
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	c := s.clients(cctx, uid)
	conn, err := c.conn(cctx, appMoney, scopeAccountsRead, scopeTxWrite)
	if err != nil {
		return moneyResult{Error: err.Error()}
	}
	accts, err := conn.client.Accounts(cctx)
	if err != nil {
		return moneyResult{Error: "Pocket Money: " + err.Error(), Via: conn.via}
	}
	acct := pickAccount(accts, accountID, c.st.MoneyAccountID)
	if acct == nil {
		return moneyResult{Error: "Pocket Money has no account you can book on", Via: conn.via}
	}
	cats, _ := conn.client.Categories(cctx, acct.ID)
	tx := s.moneyTx(cctx, uid, rec)
	tx.AccountID, tx.CategoryID = acct.ID, pickCategory(cats, categoryID, c.st.MoneyCategoryID)
	id, err := conn.client.CreateTx(cctx, tx)
	if err != nil {
		return moneyResult{Error: "Pocket Money: " + err.Error(), Via: conn.via}
	}
	_ = s.store.SetRecordMoney(ctx, rec.UserID, rec.ID, &id, uid)
	return moneyResult{OK: true, TxID: id, Account: acct.Name, Via: conn.via, URL: strings.TrimRight(conn.public, "/") + "/transactions/" + itoa(id)}
}

// syncRecordMoney carries an edited entry over to its transaction; a cost
// of 0 removes the transaction.
func (s *Server) syncRecordMoney(ctx context.Context, uid int64, rec *store.Record) moneyResult {
	if rec.MoneyTxID == nil {
		return moneyResult{Skipped: true}
	}
	if !paidBy(rec, uid) { // booked in someone else's Pocket Money: theirs to change
		return moneyResult{Skipped: true}
	}
	if rec.Cost == 0 {
		return s.unbookRecord(ctx, uid, rec)
	}
	s.moneyMu.Lock()
	defer s.moneyMu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	conn, err := s.clients(cctx, uid).conn(cctx, appMoney, scopeTxWrite)
	if err != nil {
		return moneyResult{Error: err.Error()}
	}
	err = conn.client.UpdateTx(cctx, *rec.MoneyTxID, s.moneyTx(cctx, uid, rec))
	if errors.Is(err, pocket.ErrNotFound) {
		// deleted in Money meanwhile: forget it
		_ = s.store.SetRecordMoney(ctx, rec.UserID, rec.ID, nil, uid)
		return moneyResult{OK: true, Skipped: true}
	}
	if err != nil {
		return moneyResult{Error: "Pocket Money: " + err.Error(), Via: conn.via}
	}
	return moneyResult{OK: true, TxID: *rec.MoneyTxID, Via: conn.via}
}

// unbookRecord removes an entry's transaction.
func (s *Server) unbookRecord(ctx context.Context, uid int64, rec *store.Record) moneyResult {
	if rec.MoneyTxID == nil {
		return moneyResult{OK: true, Skipped: true}
	}
	if !paidBy(rec, uid) {
		return moneyResult{Error: "the cost stays in the Pocket Money of whoever booked it"}
	}
	s.moneyMu.Lock()
	defer s.moneyMu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	conn, err := s.clients(cctx, uid).conn(cctx, appMoney, scopeTxWrite)
	if err != nil {
		return moneyResult{Error: err.Error()}
	}
	if err := conn.client.DeleteTx(cctx, *rec.MoneyTxID); err != nil {
		return moneyResult{Error: "Pocket Money: " + err.Error(), Via: conn.via}
	}
	_ = s.store.SetRecordMoney(ctx, rec.UserID, rec.ID, nil, uid)
	return moneyResult{OK: true, Via: conn.via}
}

// paidBy reports whether a booked cost sits in this person's Pocket Money
// (bookings made before sharing existed have no payer: the owner's).
func paidBy(rec *store.Record, uid int64) bool {
	if rec.MoneyUserID == nil {
		return rec.UserID == uid
	}
	return *rec.MoneyUserID == uid
}
