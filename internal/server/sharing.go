package server

import (
	"context"
	"errors"
	"net/http"
	"slices"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// Sharing (Pocket Core docs/spaces.md). A pet is private to the person who
// added it until they share it with a partner, a space or everyone at home
// (pets.share). Everything under the pet — care, the health log, weights,
// papers — follows the pet and stays the owner's rows.
//
// People the pet is shared with may see all of it and look after it: mark
// care done, add to the health log and weigh it (their own entries they may
// also change or remove; a cost they enter is booked in their own Pocket
// Money). The pet itself, its care plan (add, change, skip, snooze, delete,
// add to Tasks), its papers and who it is shared with stay with the owner.
// Exports, calendar events and the owner's reminders stay per person.

// errOwnerOnly: someone the pet is shared with tried what only the owner does.
var errOwnerOnly = errors.New("only the person who added this pet can change that")

// sharesOf lists the share values a person is in, from Core (cached 30 s per
// person in the SDK). Without Core, or before it answers, nothing is shared.
func (s *Server) sharesOf(ctx context.Context, email string) []string {
	if email == "" || !s.core.Configured() {
		return nil
	}
	spaces, err := s.core.Spaces(ctx, email)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(spaces))
	for _, sp := range spaces {
		if sp.ID != "" && core.ValidShare(sp.ID) {
			out = append(out, sp.ID)
		}
	}
	return out
}

// myShares is sharesOf for the person making the request.
func (s *Server) myShares(ctx context.Context) []string {
	if u := userFrom(ctx); u != nil {
		return s.sharesOf(ctx, u.Email)
	}
	return nil
}

// meEmail is the signed-in person's email for the Core handlers.
func meEmail(r *http.Request) string {
	if u := userFrom(r.Context()); u != nil {
		return u.Email
	}
	return ""
}

// petAccess is how the person asking may reach one pet.
type petAccess struct {
	pet   *store.Pet
	owner int64 // whose rows everything under the pet is
	mine  bool  // the person asking is the owner
}

// accessPet finds a pet the person owns or that is shared with them; any
// other pet is not found (never "forbidden": nobody learns it exists).
func (s *Server) accessPet(ctx context.Context, id int64) (*petAccess, error) {
	uid := actorID(ctx)
	p, err := s.store.GetPetAny(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.UserID == uid {
		p.Mine = true
		return &petAccess{pet: p, owner: uid, mine: true}, nil
	}
	if p.Share == "" || !slices.Contains(s.myShares(ctx), p.Share) {
		return nil, store.ErrNotFound
	}
	return &petAccess{pet: p, owner: p.UserID}, nil
}

// ownPet is accessPet for what only the owner does: someone the pet is
// shared with gets errOwnerOnly, anyone else not found.
func (s *Server) ownPet(ctx context.Context, id int64) (*petAccess, error) {
	a, err := s.accessPet(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.mine {
		return nil, errOwnerOnly
	}
	return a, nil
}

// accessCare reads care through its pet.
func (s *Server) accessCare(ctx context.Context, id int64) (*store.Care, *petAccess, error) {
	j, err := s.store.GetCareAny(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.accessPet(ctx, j.PetID)
	if err != nil {
		return nil, nil, err
	}
	j.Mine = a.mine
	return j, a, nil
}

// ownCare is accessCare for changing the care plan (the owner only).
func (s *Server) ownCare(ctx context.Context, id int64) (*store.Care, error) {
	j, a, err := s.accessCare(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.mine {
		return nil, errOwnerOnly
	}
	return j, nil
}

// accessRecord reads a log entry through its pet; write says it is about to
// be changed, which the owner may do and whoever wrote it.
func (s *Server) accessRecord(ctx context.Context, id int64, write bool) (*store.Record, *petAccess, error) {
	rec, err := s.store.GetRecordAny(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.accessPet(ctx, rec.PetID)
	if err != nil {
		return nil, nil, err
	}
	rec.Mine = a.mine
	if write && !a.mine && !wroteIt(rec.ByUserID, actorID(ctx)) {
		return nil, nil, errOwnerOnly
	}
	return rec, a, nil
}

// accessWeight is accessRecord for a weighing.
func (s *Server) accessWeight(ctx context.Context, id int64, write bool) (*store.Weight, *petAccess, error) {
	wt, err := s.store.GetWeightAny(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.accessPet(ctx, wt.PetID)
	if err != nil {
		return nil, nil, err
	}
	wt.Mine = a.mine
	if write && !a.mine && !wroteIt(wt.ByUserID, actorID(ctx)) {
		return nil, nil, errOwnerOnly
	}
	return wt, a, nil
}

func wroteIt(by *int64, uid int64) bool { return by != nil && *by == uid }

// byMe is the by_user_id for something the person writes on a pet: nil on
// their own pet (as before), their id on someone else's.
func byMe(ctx context.Context, a *petAccess) *int64 {
	if a.mine {
		return nil
	}
	uid := actorID(ctx)
	return &uid
}

// ownersPro keeps a vet or sitter only when it is one of the pet owner's:
// someone looking after a shared pet can't hang their own contacts on it.
func (s *Server) ownersPro(ctx context.Context, owner int64, pro *int64) *int64 {
	if pro == nil || *pro == 0 {
		return nil
	}
	if _, err := s.store.GetPro(ctx, owner, *pro); err != nil {
		return nil
	}
	return pro
}

// byPayload adds who did it to an event about a shared pet (events about a
// pet go to its owner).
func byPayload(ctx context.Context, a *petAccess, payload map[string]any) map[string]any {
	if u := userFrom(ctx); u != nil && !a.mine {
		payload["by_email"] = u.Email
	}
	return payload
}
