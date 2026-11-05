package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/ai"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// aiFor is the person's AI: Pocket AI through Core, their own
// OpenAI-compatible key, or nil with why.
func (s *Server) aiFor(ctx context.Context, uid int64, st store.Settings) (*ai.Client, string, string) {
	email := ""
	if u, err := s.store.GetUser(ctx, uid); err == nil {
		email = u.Email
	}
	pocket, status := s.core.SelectAI(ctx, email, st.AIProvider, st.OpenAIKey != "")
	if pocket != nil {
		if !status.Ready {
			return nil, "", "Pocket AI: " + status.Detail
		}
		c := ai.New("", "", "", 150*time.Second)
		c.Pocket = pocket.WithModel(st.AIPocketModel)
		return c, "pocket", ""
	}
	if st.OpenAIKey == "" {
		return nil, "", status.Detail
	}
	return ai.New(st.OpenAIBaseURL, st.OpenAIKey, st.OpenAIModel, 150*time.Second), "openai", ""
}

func (s *Server) handleAIStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	st, _ := s.store.GetSettings(ctx, actorID(ctx))
	cl, used, why := s.aiFor(ctx, actorID(ctx), st)
	writeJSON(w, http.StatusOK, map[string]any{"ready": cl != nil, "provider": used, "detail": why})
}

func (s *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, status := s.core.SelectAI(ctx, userFrom(ctx).Email, "pocket", false)
	if c == nil || !status.Ready {
		writeErr(w, http.StatusServiceUnavailable, status.Detail)
		return
	}
	models, err := c.Models(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models)
}

func validAIProvider(v string) bool { return core.ValidAIProvider(v) }

func validPocketModel(v string) bool { return core.ValidInferenceModel(v) }

const aiVoice = `You are a practical, plain-spoken adviser on everyday pet care. You suggest recurring care for one pet: what to do, how often, and a one-line why. Base it on the species, breed, age and what is known about its health; follow common European veterinary guidance and never invent facts you are not fairly sure of. Vaccines, medicines and doses are the vet's decision: say "ask your vet" rather than give a dose. No emojis, no exclamation marks.`

// handleSuggest asks the AI for care for a pet: a few routines with their
// interval, nothing saved until the person picks them.
func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	p, err := s.store.GetPet(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "pet")
		return
	}
	st, _ := s.store.GetSettings(ctx, uid)
	cl, used, why := s.aiFor(ctx, uid, st)
	if cl == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": why})
		return
	}
	have, _ := s.store.ListCare(ctx, uid, store.CareFilter{PetID: p.ID})
	var b strings.Builder
	fmt.Fprintf(&b, "Pet: %s, a %s\n", p.Name, p.Species)
	age := ""
	if p.AgeYears != nil {
		age = fmt.Sprintf("%d years %d months", *p.AgeYears, *p.AgeMonths)
	}
	neutered := ""
	if p.Neutered {
		neutered = "yes"
	}
	weight := ""
	if p.Weight != nil {
		weight = fmt.Sprintf("%.1f kg", p.Weight.Kg)
	}
	for _, kv := range [][2]string{{"Breed", p.Breed}, {"Sex", p.Sex}, {"Neutered", neutered}, {"Age", age}, {"Weight", weight}, {"Food", p.Food},
		{"Allergies", p.Allergies}, {"Health", p.Conditions}, {"Notes", p.Notes}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", kv[0], kv[1])
		}
	}
	if len(have) > 0 {
		b.WriteString("Care already planned (do not repeat):\n")
		for _, j := range have {
			fmt.Fprintf(&b, "- %s (every %d %s)\n", j.Title, j.EveryN, j.EveryUnit)
		}
	}
	b.WriteString(`
Suggest 2 to 6 pieces of recurring care for this pet. Answer with JSON only: {"suggestions":[{"kind":"vaccine|worming|flea_tick|checkup|dental|grooming|nails|medication|other","title":"short title","every_n":1,"every_unit":"day|week|month|year","soon_days":7,"notes":"one or two plain sentences: how, and why"}]}`)
	var out struct {
		Suggestions []suggestion `json:"suggestions"`
	}
	if err := cl.JSON(ctx, aiVoice, b.String(), &out); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	clean := []suggestion{}
	for _, sgn := range out.Suggestions {
		sgn.Title = strings.TrimSpace(sgn.Title)
		if sgn.Title == "" || len(sgn.Title) > 160 || sgn.EveryN < 1 || sgn.EveryN > 100 || !store.ValidUnit(sgn.EveryUnit) {
			continue
		}
		if !oneOf(sgn.Kind, careKinds) {
			sgn.Kind = "other"
		}
		if sgn.SoonDays < 0 || sgn.SoonDays > 90 {
			sgn.SoonDays = 7
		}
		clean = append(clean, sgn)
		if len(clean) == 6 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": used, "suggestions": clean})
}
