package server

import (
	"net/http"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

type weightInput struct {
	WeighedOn *string  `json:"weighed_on"`
	Kg        *float64 `json:"kg"`
	Note      *string  `json:"note"`
}

func (in weightInput) apply(wt *store.Weight) string {
	trimP(&wt.WeighedOn, in.WeighedOn)
	trimP(&wt.Note, in.Note)
	if in.Kg != nil {
		wt.Kg = *in.Kg
	}
	switch {
	case wt.WeighedOn == "" || !validDate(wt.WeighedOn) || wt.WeighedOn > store.AddDays(store.Today(), 1):
		return "the date is YYYY-MM-DD, today or earlier"
	case wt.Kg <= 0 || wt.Kg > 2000:
		return "the weight is in kilograms, more than 0 and up to 2000"
	case len(wt.Note) > 500:
		return "the note is too long"
	}
	return ""
}

// handleListWeights lists the weighings of one pet (?pet_id) or all pets, newest first.
func (s *Server) handleListWeights(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	pet := int64(queryInt(r, "pet_id"))
	if pet > 0 {
		if _, err := s.accessPet(ctx, pet); err != nil {
			s.fail(w, err, "pet")
			return
		}
	}
	ws, err := s.store.ListWeightsFor(ctx, uid, s.myShares(ctx), pet, queryInt(r, "limit"))
	if err != nil {
		s.fail(w, err, "weights")
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

// handleCreateWeight adds a weighing to a pet.
func (s *Server) handleCreateWeight(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, err := s.accessPet(ctx, idParam(r, "id")) // the owner and anyone the pet is shared with
	if err != nil {
		s.fail(w, err, "pet")
		return
	}
	p := a.pet
	var in weightInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	wt := store.Weight{PetID: p.ID, WeighedOn: store.Today(), Source: firstNonEmpty(linkApp(ctx), "web"), ByUserID: byMe(ctx, a)}
	if msg := in.apply(&wt); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.CreateWeight(ctx, a.owner, &wt); err != nil {
		s.fail(w, err, "add weight")
		return
	}
	wt.Mine = a.mine
	if u := userFrom(ctx); u != nil {
		wt.ByName = firstNonEmpty(u.Name, u.Email)
	}
	s.publish(ctx, a.owner, "pets.weight_added", "weight:"+itoa(wt.ID), byPayload(ctx, a, map[string]any{"weight_id": wt.ID, "pet_id": p.ID, "pet": p.Name, "kg": wt.Kg, "weighed_on": wt.WeighedOn}))
	writeJSON(w, http.StatusCreated, wt)
}

func (s *Server) handleUpdateWeight(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wt, a, err := s.accessWeight(ctx, idParam(r, "id"), true) // the owner, or whoever weighed
	if err != nil {
		s.fail(w, err, "weight")
		return
	}
	if !linkMayChange(ctx, wt.Source) {
		writeErr(w, http.StatusForbidden, "this app may change only what it added itself")
		return
	}
	var in weightInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if msg := in.apply(wt); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.UpdateWeight(ctx, a.owner, wt); err != nil {
		s.fail(w, err, "save weight")
		return
	}
	writeJSON(w, http.StatusOK, wt)
}

func (s *Server) handleDeleteWeight(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wt, a, err := s.accessWeight(ctx, idParam(r, "id"), true) // the owner, or whoever weighed
	if err != nil {
		s.fail(w, err, "weight")
		return
	}
	if !linkMayChange(ctx, wt.Source) {
		writeErr(w, http.StatusForbidden, "this app may change only what it added itself")
		return
	}
	if err := s.store.DeleteWeight(ctx, a.owner, wt.ID); err != nil {
		s.fail(w, err, "delete weight")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
