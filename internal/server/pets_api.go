package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// The kinds the API accepts; the UI names them.
var (
	species     = []string{"dog", "cat", "rabbit", "rodent", "bird", "fish", "reptile", "horse", "other"}
	sexes       = []string{"", "male", "female"}
	careKinds   = []string{"vaccine", "worming", "flea_tick", "checkup", "dental", "grooming", "nails", "medication", "other"}
	recordKinds = []string{"vet_visit", "vaccine", "treatment", "medication", "grooming", "symptom", "test", "surgery", "purchase", "other"}
	proRoles    = []string{"vet", "groomer", "sitter", "walker", "boarding", "trainer", "shop", "other"}
	attachKinds = []string{"document", "url"}
)

// recordKindFor is the log kind written when care of this kind is done.
func recordKindFor(careKind string) string {
	switch careKind {
	case "vaccine":
		return "vaccine"
	case "checkup", "dental":
		return "vet_visit"
	case "grooming", "nails":
		return "grooming"
	case "medication":
		return "medication"
	case "worming", "flea_tick":
		return "treatment"
	}
	return "other"
}

func oneOf(v string, allowed []string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// cleanURL keeps http(s) links only ("" stays "").
func cleanURL(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return v, true
}

func trimP(dst *string, v *string) {
	if v != nil {
		*dst = strings.TrimSpace(*v)
	}
}

func cleanCurrency(v string) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	if len(v) != 3 {
		return ""
	}
	for _, c := range v {
		if c < 'A' || c > 'Z' {
			return ""
		}
	}
	return v
}

// ---------- pets ----------

type petInput struct {
	Name         *string `json:"name"`
	Species      *string `json:"species"`
	Breed        *string `json:"breed"`
	Sex          *string `json:"sex"`
	Neutered     *bool   `json:"neutered"`
	BornOn       *string `json:"born_on"`
	Color        *string `json:"color"`
	Microchip    *string `json:"microchip"`
	PassportNo   *string `json:"passport_no"`
	Food         *string `json:"food"`
	Allergies    *string `json:"allergies"`
	Conditions   *string `json:"conditions"`
	Insurer      *string `json:"insurer"`
	PolicyNo     *string `json:"policy_no"`
	InsuredUntil *string `json:"insured_until"`
	VetID        *int64  `json:"vet_id"`
	Currency     *string `json:"currency"`
	MoneyTag     *string `json:"money_tag"`
	Notes        *string `json:"notes"`
	PassedOn     *string `json:"passed_on"`
	Archived     *bool   `json:"archived"`
	Sort         *int    `json:"sort"`
	Share        *string `json:"share"`
}

func (in petInput) apply(p *store.Pet, keys map[string]bool) string {
	trimP(&p.Name, in.Name)
	trimP(&p.Species, in.Species)
	trimP(&p.Breed, in.Breed)
	trimP(&p.Sex, in.Sex)
	trimP(&p.BornOn, in.BornOn)
	trimP(&p.Color, in.Color)
	trimP(&p.Microchip, in.Microchip)
	trimP(&p.PassportNo, in.PassportNo)
	trimP(&p.Food, in.Food)
	trimP(&p.Allergies, in.Allergies)
	trimP(&p.Conditions, in.Conditions)
	trimP(&p.Insurer, in.Insurer)
	trimP(&p.PolicyNo, in.PolicyNo)
	trimP(&p.InsuredUntil, in.InsuredUntil)
	trimP(&p.MoneyTag, in.MoneyTag)
	trimP(&p.Notes, in.Notes)
	trimP(&p.PassedOn, in.PassedOn)
	if in.Neutered != nil {
		p.Neutered = *in.Neutered
	}
	if keys["vet_id"] {
		p.VetID = in.VetID
	}
	if in.Currency != nil {
		p.Currency = cleanCurrency(*in.Currency)
	}
	if in.Archived != nil {
		p.Archived = *in.Archived
	}
	if in.Sort != nil {
		p.Sort = *in.Sort
	}
	if in.Share != nil {
		p.Share = strings.TrimSpace(*in.Share)
	}
	switch {
	case !core.ValidShare(p.Share):
		return "share is \"\" (only me), \"household\" or \"space:<n>\""
	case p.Name == "" || len(p.Name) > 80:
		return "a pet needs a name (up to 80 characters)"
	case !oneOf(p.Species, species):
		return "species is dog, cat, rabbit, rodent, bird, fish, reptile, horse or other"
	case !oneOf(p.Sex, sexes):
		return "sex is male, female or empty"
	case p.Currency == "":
		return "currency is a three-letter code like EUR"
	case !validDate(p.BornOn) || !validDate(p.InsuredUntil) || !validDate(p.PassedOn):
		return "dates are YYYY-MM-DD"
	case p.BornOn > store.Today():
		return "the birthday can't be in the future"
	case len(p.Microchip) > 40 || len(p.PassportNo) > 40 || len(p.PolicyNo) > 60:
		return "a number is too long"
	}
	return ""
}

func (s *Server) handleListPets(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.ListPetsFor(r.Context(), actorID(r.Context()), s.myShares(r.Context()))
	if err != nil {
		s.fail(w, err, "pets")
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

// insuranceState is "" (none), "active", "ending" (within 30 days) or "ended".
func insuranceState(until, today string) string {
	switch {
	case until == "":
		return ""
	case until < today:
		return "ended"
	case store.DaysBetween(today, until) <= 30:
		return "ending"
	}
	return "active"
}

// vaccineViews are the latest vaccine of each name for a pet, with how long
// it still holds — what a border check or a kennel asks for.
func vaccineViews(recs []store.Record, today string) []map[string]any {
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, r := range recs { // newest first
		if r.Kind != "vaccine" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(r.Title))
		if seen[key] {
			continue
		}
		seen[key] = true
		v := map[string]any{"record_id": r.ID, "title": r.Title, "date": r.Date, "valid_until": r.ValidUntil, "state": insuranceState(r.ValidUntil, today)}
		if r.ValidUntil != "" {
			v["days_left"] = store.DaysBetween(today, r.ValidUntil)
		}
		out = append(out, v)
	}
	return out
}

func (s *Server) handleGetPet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	a, err := s.accessPet(ctx, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "pet")
		return
	}
	p, owner := a.pet, a.owner // everything under the pet is kept under its owner
	today := store.Today()
	care, _ := s.store.ListCare(ctx, owner, store.CareFilter{PetID: p.ID, All: true})
	recs, _, _ := s.store.ListRecords(ctx, owner, store.RecordFilter{PetID: p.ID, Limit: 200})
	weights, _ := s.store.ListWeights(ctx, owner, p.ID, 0)
	atts, _ := s.store.ListAttachments(ctx, owner, "pet", p.ID)
	for i := range care {
		care[i].Mine = a.mine
	}
	for i := range recs {
		recs[i].Mine = a.mine
	}
	for i := range weights {
		weights[i].Mine = a.mine
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": p, "care": care, "records": recs, "weights": weights, "vaccines": vaccineViews(recs, today),
		"insurance": insuranceState(p.InsuredUntil, today), "attachments": s.attachmentViews(ctx, uid, atts), "suggestions": templatesFor(p)})
}

func (s *Server) handleCreatePet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var in petInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	st, _ := s.store.GetSettings(ctx, uid)
	p := store.Pet{Species: "dog", Currency: firstNonEmpty(st.Currency, "EUR")}
	if msg := in.apply(&p, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.CreatePet(ctx, uid, &p); err != nil {
		s.fail(w, err, "add pet")
		return
	}
	np, _ := s.store.GetPet(ctx, uid, p.ID)
	s.petSaved(ctx, uid, np)
	writeJSON(w, http.StatusCreated, np)
}

func (s *Server) handleUpdatePet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	if _, err := s.ownPet(ctx, idParam(r, "id")); err != nil { // the pet and its share are the owner's
		s.fail(w, err, "pet")
		return
	}
	p, err := s.store.GetPet(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "pet")
		return
	}
	var in petInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := in.apply(p, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.UpdatePet(ctx, uid, p); err != nil {
		s.fail(w, err, "save pet")
		return
	}
	np, _ := s.store.GetPet(ctx, uid, p.ID)
	s.syncCalendarSoon(uid)
	s.petSaved(ctx, uid, np)
	writeJSON(w, http.StatusOK, np)
}

// petSaved tells the Core bus a pet was added or changed, so apps such as
// Pocket Renewals pick up the insurance end date right away.
func (s *Server) petSaved(ctx context.Context, uid int64, p *store.Pet) {
	if p == nil {
		return
	}
	if u := userFrom(ctx); u != nil && s.core.Configured() { // what the pet's notes point to, for "Linked from" elsewhere
		go func(email string, from core.RefFrom, to []string) {
			_, _ = s.core.SetRefs(context.WithoutCancel(ctx), email, from, to)
		}(u.Email, core.RefFrom{URI: core.URI("pets", "pet", itoa(p.ID)), Title: p.Name}, core.FindLinks(p.Notes))
	}
	s.publish(ctx, uid, "pets.pet_saved", "pet:"+itoa(p.ID), map[string]any{"pet_id": p.ID, "name": p.Name, "species": p.Species,
		"insurer": p.Insurer, "insured_until": p.InsuredUntil, "born_on": p.BornOn, "passed_on": p.PassedOn, "archived": p.Archived})
}

func (s *Server) handleDeletePet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	id := idParam(r, "id")
	if _, err := s.ownPet(ctx, id); err != nil {
		s.fail(w, err, "pet")
		return
	}
	care, _ := s.store.ListCare(ctx, uid, store.CareFilter{PetID: id, All: true})
	if err := s.store.DeletePet(ctx, uid, id); err != nil {
		s.fail(w, err, "delete pet")
		return
	}
	s.dropCalendarEvents(uid, care)
	if u := userFrom(ctx); u != nil && s.core.Configured() {
		go func(email, uri string) { _ = s.core.DropRefs(context.WithoutCancel(ctx), email, uri) }(u.Email, core.URI("pets", "pet", itoa(id)))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBreeds(w http.ResponseWriter, r *http.Request) {
	bs, err := s.store.Breeds(r.Context(), actorID(r.Context()))
	if err != nil {
		s.fail(w, err, "breeds")
		return
	}
	writeJSON(w, http.StatusOK, bs)
}

// handleTemplates lists the usual care for a pet (?pet_id) or a species (?species).
func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := &store.Pet{Species: firstNonEmpty(r.URL.Query().Get("species"), "other"), BornOn: r.URL.Query().Get("born_on")}
	if id := int64(queryInt(r, "pet_id")); id > 0 {
		a, err := s.accessPet(ctx, id)
		if err != nil {
			s.fail(w, err, "pet")
			return
		}
		p = a.pet
	}
	writeJSON(w, http.StatusOK, templatesFor(p))
}

// ---------- pros ----------

type proInput struct {
	Name      *string `json:"name"`
	Role      *string `json:"role"`
	Address   *string `json:"address"`
	Emergency *bool   `json:"emergency"`
	Company   *string `json:"company"`
	Phone     *string `json:"phone"`
	Email     *string `json:"email"`
	Website   *string `json:"website"`
	Notes     *string `json:"notes"`
	Rating    *int    `json:"rating"`
	ContactID *int64  `json:"contact_id"`
}

func (in proInput) apply(p *store.Pro, keys map[string]bool) string {
	trimP(&p.Name, in.Name)
	trimP(&p.Role, in.Role)
	trimP(&p.Address, in.Address)
	if in.Emergency != nil {
		p.Emergency = *in.Emergency
	}
	trimP(&p.Company, in.Company)
	trimP(&p.Phone, in.Phone)
	trimP(&p.Email, in.Email)
	trimP(&p.Notes, in.Notes)
	if in.Rating != nil {
		p.Rating = *in.Rating
	}
	if keys["contact_id"] {
		p.ContactID = in.ContactID
	}
	if in.Website != nil {
		u, ok := cleanURL(*in.Website)
		if !ok && strings.TrimSpace(*in.Website) != "" {
			u, ok = cleanURL("https://" + strings.TrimSpace(*in.Website))
		}
		if !ok {
			return "the website must be a web address"
		}
		p.Website = u
	}
	switch {
	case p.Name == "" || len(p.Name) > 120:
		return "give them a name (up to 120 characters)"
	case !oneOf(p.Role, proRoles):
		return "role is vet, groomer, sitter, walker, boarding, trainer, shop or other"
	case p.Rating < 0 || p.Rating > 5:
		return "the rating is 0 to 5"
	}
	return ""
}

func (s *Server) handleListPros(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.ListPros(r.Context(), actorID(r.Context()), strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.fail(w, err, "pros")
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *Server) handleGetPro(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	p, err := s.store.GetPro(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "pro")
		return
	}
	recs, _, _ := s.store.ListRecords(ctx, uid, store.RecordFilter{ProID: p.ID, Limit: 100})
	pets := []store.Pet{}
	if all, err := s.store.ListPets(ctx, uid); err == nil {
		for _, x := range all {
			if x.VetID != nil && *x.VetID == p.ID {
				pets = append(pets, x)
			}
		}
	}
	out := map[string]any{"pro": p, "records": recs, "pets": pets, "contact_url": ""}
	if p.ContactID != nil {
		out["contact_url"] = s.siblingLink(ctx, uid, appContacts, "/contacts/"+itoa(*p.ContactID))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreatePro(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in proInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	p := store.Pro{Role: "vet"}
	if msg := in.apply(&p, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.CreatePro(ctx, actorID(ctx), &p); err != nil {
		s.fail(w, err, "create pro")
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePro(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	p, err := s.store.GetPro(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "pro")
		return
	}
	var in proInput
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := in.apply(p, keys); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.UpdatePro(ctx, uid, p); err != nil {
		s.fail(w, err, "save pro")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePro(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.store.DeletePro(ctx, actorID(ctx), idParam(r, "id")); err != nil {
		s.fail(w, err, "delete pro")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- attachments ----------

// attachmentView is an attachment with the link to open it.
type attachmentView struct {
	store.Attachment
	Open string `json:"open_url"`
}

func (s *Server) attachmentViews(ctx context.Context, uid int64, atts []store.Attachment) []attachmentView {
	out := make([]attachmentView, 0, len(atts))
	var docs string
	for _, a := range atts {
		v := attachmentView{Attachment: a, Open: a.URL}
		if a.Kind == "document" && a.Ref != "" {
			if docs == "" {
				docs = s.siblingLink(ctx, uid, appDocuments, "")
			}
			if docs != "" {
				v.Open = docs + "/documents/" + url.PathEscape(a.Ref)
			}
		}
		out = append(out, v)
	}
	return out
}

func (s *Server) handleCreateAttachment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var a store.Attachment
	if err := decode(r, &a); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	a.Title = strings.TrimSpace(a.Title)
	if !store.ValidOwnerKind(a.OwnerKind) || !oneOf(a.Kind, attachKinds) {
		writeErr(w, http.StatusBadRequest, "attach to a pet or a log entry; a document or a link")
		return
	}
	if a.Kind == "url" {
		u, ok := cleanURL(a.URL)
		if !ok || u == "" {
			writeErr(w, http.StatusBadRequest, "the link must start with http:// or https://")
			return
		}
		a.URL, a.Ref = u, ""
		if a.Title == "" {
			if pu, err := url.Parse(u); err == nil {
				a.Title = pu.Host
			}
		}
	} else {
		a.Ref = strings.TrimSpace(a.Ref)
		if a.Ref == "" {
			writeErr(w, http.StatusBadRequest, "choose a document")
			return
		}
		a.URL = ""
	}
	if a.Title == "" || len(a.Title) > 200 {
		writeErr(w, http.StatusBadRequest, "give it a title (up to 200 characters)")
		return
	}
	if err := s.store.CreateAttachment(ctx, uid, &a); err != nil {
		s.fail(w, err, "attach")
		return
	}
	writeJSON(w, http.StatusCreated, s.attachmentViews(ctx, uid, []store.Attachment{a})[0])
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.store.DeleteAttachment(ctx, actorID(ctx), idParam(r, "id")); err != nil {
		s.fail(w, err, "remove")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
