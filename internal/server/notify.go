package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/notify"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// pushes runs every minute; once a day, at each person's own hour, it sends
// one message with the care that became due (soon → due → overdue, plus a
// Monday reminder for what is still overdue), vaccines and insurance ending
// within 30 days, birthdays and trips that need a sitter.
func (s *Server) pushes(ctx context.Context) {
	ids, err := s.store.SettingsUsers(ctx)
	if err != nil {
		return
	}
	now := time.Now()
	for _, uid := range ids {
		st, err := s.store.GetSettings(ctx, uid)
		if err != nil || now.Hour() != st.NotifyHour || now.Minute() > 10 {
			continue
		}
		key := fmt.Sprintf("push:%d:%s", uid, store.Today())
		if _, _, done := s.store.CacheGet(ctx, key); done {
			continue
		}
		_ = s.store.CachePut(ctx, key, "1")
		s.dailyCheck(ctx, uid, st, now)
	}
}

var levelRank = map[string]int{"": 0, store.StatusOK: 0, store.StatusSoon: 1, store.StatusDue: 2, store.StatusOverdue: 3}

// once reports whether key is new, and remembers it.
func (s *Server) once(ctx context.Context, key string) bool {
	if _, _, done := s.store.CacheGet(ctx, key); done {
		return false
	}
	_ = s.store.CachePut(ctx, key, "1")
	return true
}

// dailyCheck builds and sends one person's daily message; it also publishes
// pets.care_due and pets.ending, notifications on or off.
func (s *Server) dailyCheck(ctx context.Context, uid int64, st store.Settings, now time.Time) (string, bool) {
	today := store.Today()
	var lines []string
	worst := "info"
	// pets shared with the person count in their message too; what is
	// published on the bus and remembered on the care stays the owner's
	var shares []string
	if u, err := s.store.GetUser(ctx, uid); err == nil {
		shares = s.sharesOf(ctx, u.Email)
	}
	{
		care, _ := s.store.ListCare(ctx, uid, store.CareFilter{Shares: shares})
		monday := now.Weekday() == time.Monday
		for _, j := range care {
			if j.Paused || levelRank[j.Status] == 0 {
				continue
			}
			if !j.Mine {
				// someone else's pet: once per person for each step (soon, due, overdue) of each due date
				if !st.NotifyCare || !s.once(ctx, fmt.Sprintf("shared-care:%d:%d:%s:%s", uid, j.ID, j.DueOn, j.Status)) {
					continue
				}
				lines = append(lines, careLine(j))
				if j.Status == store.StatusOverdue {
					worst = "warning"
				}
				continue
			}
			rose := levelRank[j.Status] > levelRank[j.NotifiedLevel]
			again := j.Status == store.StatusOverdue && monday && j.NotifiedOn != today
			if !rose && !again {
				continue
			}
			_ = s.store.SetCareNotified(ctx, uid, j.ID, j.Status, today)
			if rose && j.Status != store.StatusSoon {
				s.publish(ctx, uid, "pets.care_due", "care:"+itoa(j.ID), map[string]any{"care_id": j.ID, "kind": j.Kind, "title": j.Title, "pet": j.PetName,
					"due_on": j.DueOn, "status": j.Status, "days_left": j.DaysLeft})
			}
			if !st.NotifyCare {
				continue
			}
			lines = append(lines, careLine(j))
			if j.Status == store.StatusOverdue {
				worst = "warning"
			}
		}
	}
	pets, _ := s.store.ListPetsFor(ctx, uid, shares)
	for _, e := range s.endings(ctx, pets, 30) {
		if e.DaysLeft < 0 || !s.once(ctx, fmt.Sprintf("ending:%d:%s:%d:%s:%s", uid, e.Kind, e.PetID, e.Title, e.Until)) {
			continue
		}
		if e.mine {
			s.publish(ctx, uid, "pets.ending", "pet:"+itoa(e.PetID), map[string]any{"kind": e.Kind, "pet_id": e.PetID, "pet": e.Pet, "title": e.Title, "until": e.Until})
		}
		if st.NotifyEnding {
			what := e.Pet + "'s " + strings.ToLower(e.Title)
			if e.Kind == "insurance" {
				what = e.Pet + "'s insurance (" + e.Title + ")"
			}
			lines = append(lines, fmt.Sprintf("• %s runs out on %s", what, e.Until))
		}
	}
	if st.NotifyBirthdays {
		for _, b := range birthdays(pets, 0) {
			turns := b["turns"].(*int)
			if turns != nil && *turns > 0 {
				lines = append(lines, fmt.Sprintf("• %s turns %d today", b["name"], *turns))
			} else {
				lines = append(lines, fmt.Sprintf("• It is %s's birthday today", b["name"]))
			}
		}
	}
	if st.NotifyAway {
		away, _ := s.tripsAway(ctx, uid, shares, 14)
		for _, t := range away {
			if t.DaysUntil < 0 || !s.once(ctx, fmt.Sprintf("away:%d:%d:%s", uid, t.TripID, t.Start)) {
				continue
			}
			line := fmt.Sprintf("• %s starts on %s: who looks after the pets?", firstNonEmpty(t.Name, t.Destination, "Your trip"), t.Start)
			if len(t.Due) > 0 {
				names := []string{}
				for _, c := range t.Due {
					names = append(names, careTitle(c))
				}
				line += " Due while you are away: " + strings.Join(names, ", ") + "."
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 || st.NotifyURL == "" {
		return "", false
	}
	body := strings.Join(lines, "\n")
	n := notify.New(st.NotifyURL, st.NotifyFormat)
	if err := n.Send(ctx, notify.Message{Title: "Your pets today", Body: body, Priority: worst, Tags: []string{"paw_prints"}, Link: s.cfg.BaseURL + "/"}); err != nil {
		s.log.Warn("notify", "user", uid, "err", err)
		return body, false
	}
	return body, true
}

// careLine is one line of the daily message.
func careLine(j store.Care) string {
	name := careTitle(j)
	switch j.Status {
	case store.StatusOverdue:
		return fmt.Sprintf("• %s — overdue by %d %s", name, -j.DaysLeft, dayWord(-j.DaysLeft))
	case store.StatusDue:
		return "• " + name + " — due today"
	}
	return fmt.Sprintf("• %s — due in %d %s", name, j.DaysLeft, dayWord(j.DaysLeft))
}

func dayWord(n int) string {
	if n == 1 {
		return "day"
	}
	return "days"
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	st, _ := s.store.GetSettings(ctx, actorID(ctx))
	n := notify.New(st.NotifyURL, st.NotifyFormat)
	if err := n.Send(ctx, notify.Message{Title: "Pocket Pets", Body: notifyTestBody, Priority: "info", Tags: []string{"paw_prints"}}); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

const notifyTestBody = "Notifications work. Care that falls due, vaccines and insurance that run out, birthdays and trips that need a sitter will arrive here."
