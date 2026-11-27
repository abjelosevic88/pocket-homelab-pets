package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// Pocket Core app links (docs/links.md in pocket-homelab-core), Pets as the
// target: another Pocket app the person allowed in Core may act here for
// them with a pcx_ token, only within these scopes. Every route not listed
// in linkRoutes, portable or capabilities stays closed to it (403).

var linkOffers = []core.Offer{
	{Scope: "pets:read", Name: "See your pets", Description: "Read your pets, their care and when it is due, the health log with vet visits, vaccines and what they cost, weights, vets and sitters — for your journal, calendar, renewals, dashboards and Pocket AI."},
	{Scope: "pets:write", Name: "Log pet care", Description: "Add log entries and weights and mark care done (a vet bill booked elsewhere, a smart scale). It may change only what that app added itself."},
}

// portable is what Pocket Move may copy out and bring in for a person
// (docs/move.md in pocket-homelab-core); Register adds move:export/import.
var portable = &core.Portable{
	Exports: []core.PortableExport{
		{Path: "/api/v1/export.json", File: "pets.json", Kind: core.KindPocket, Title: "Your pets with their care plan, health records, weights, vets and other helpers"},
		{Path: "/api/v1/export.csv", File: "pets.csv", Kind: core.KindCSV, Title: "Your pets' health records as a table"},
	},
	Imports: []core.PortableImport{
		{Path: "/api/v1/import", Kind: core.KindPocket, ContentType: "application/json", MaxBytes: 32 << 20, Title: "Adds the pets, care, records, weights and helpers from another box; what came in before is left alone"},
	},
}

// capabilities are what Pocket Search, Pocket Day and Pocket Hub may ask
// Pets (docs/capabilities.md in pocket-homelab-core); Register adds the
// pocket:* offers. The routes are in capabilities.go.
var capabilities = core.Capabilities{
	Search: &core.Searchable{What: "Your pets, their care, the health log and your vets and sitters",
		Kinds: []string{"pet", "care", "record", "vet", "helper"}, Bangs: []string{"pets", "pet"}},
	Day: &core.DayFeed{Label: "Pets", One: "entry", Many: "entries", Unit: "count",
		What: "What you wrote in the health log that day, the weighings and your pets' birthdays"},
	Widget: &core.Widget{Title: "Pet care", What: "Care that is overdue, due today or due soon"},
	Capture: &core.QuickCapture{Kinds: []core.CaptureKind{{Kind: "record", Label: "Log entry",
		What: "A new entry in a pet's health log; with more than one pet, start with its name", Fields: []string{"date"}}}},
}

type linkRoute struct {
	methods string
	path    *regexp.Regexp
	scope   string // "" = any linked app
}

var linkRoutes = []linkRoute{
	{"GET", regexp.MustCompile(`^/api/v1/auth/me$`), ""},
	{"GET", regexp.MustCompile(`^/api/v1/(overview|due|pets|care|records|weights|pros|search|spending|day/\d{4}-\d{2}-\d{2})$`), "pets:read"},
	{"GET", regexp.MustCompile(`^/api/v1/(pets|care|records|pros)/\d+$`), "pets:read"},
	{"POST", regexp.MustCompile(`^/api/v1/records$`), "pets:write"},
	{"PUT DELETE", regexp.MustCompile(`^/api/v1/records/\d+$`), "pets:write"},
	{"POST", regexp.MustCompile(`^/api/v1/pets/\d+/weights$`), "pets:write"},
	{"PUT DELETE", regexp.MustCompile(`^/api/v1/weights/\d+$`), "pets:write"},
	{"POST", regexp.MustCompile(`^/api/v1/care/\d+/done$`), "pets:write"},
}

var errLinkScope = errors.New("outside the link's scope")

// linkAllows reports whether a link token with these scopes may make this request.
func linkAllows(scopes []string, r *http.Request) bool {
	if portable.LinkAllows(scopes, r) || capabilities.LinkAllows(scopes, r) {
		return true
	}
	for _, lr := range linkRoutes {
		if !strings.Contains(" "+lr.methods+" ", " "+r.Method+" ") || !lr.path.MatchString(r.URL.Path) {
			continue
		}
		if lr.scope == "" {
			return true
		}
		for _, sc := range scopes {
			if sc == lr.scope {
				return true
			}
		}
	}
	return false
}

// linkUser validates a pcx_ token, checks the route against its scopes and
// maps it to the person it acts for. The second value is the acting app's slug.
func (s *Server) linkUser(ctx context.Context, tok string, r *http.Request) (*store.User, string, error) {
	in, err := s.core.Introspect(ctx, tok)
	if err != nil {
		return nil, "", err
	}
	if !in.Active || !in.Delegated() || in.User == nil || in.User.Email == "" || in.App == nil || in.App.Slug == "" {
		return nil, "", http.ErrNoCookie
	}
	if !linkAllows(strings.Fields(in.Scope), r) {
		return nil, "", errLinkScope
	}
	u, err := s.coreIdentityUser(ctx, in)
	return u, in.App.Slug, err
}

const linkAppKey ctxKey = 2

// linkApp is the acting app's slug when the request came in on a link token.
func linkApp(ctx context.Context) string {
	a, _ := ctx.Value(linkAppKey).(string)
	return a
}
