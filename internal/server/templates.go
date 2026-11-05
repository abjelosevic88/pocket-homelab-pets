package server

import (
	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// suggestion is a piece of care offered for a pet; nothing is saved until
// the person picks it.
type suggestion struct {
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	EveryN    int    `json:"every_n"`
	EveryUnit string `json:"every_unit"`
	SoonDays  int    `json:"soon_days"`
	Notes     string `json:"notes"`
}

func sg(kind, title string, n int, unit string, soon int, notes string) suggestion {
	return suggestion{Kind: kind, Title: title, EveryN: n, EveryUnit: unit, SoonDays: soon, Notes: notes}
}

// templatesBySpecies is the usual care in Europe; the vet's advice wins.
var templatesBySpecies = map[string][]suggestion{
	"dog": {
		sg("vaccine", "Rabies vaccine", 1, "year", 21, "Needed to travel and often by law. Some vaccines hold for three years: set the interval to what your vet wrote in the passport."),
		sg("vaccine", "Core vaccine (distemper, parvo, hepatitis, leptospirosis)", 1, "year", 21, "Leptospirosis every year; the others often every three years after the first boosters."),
		sg("worming", "Worming tablet", 3, "month", 7, "Every three months for most adult dogs; monthly where there is lungworm or the dog eats everything."),
		sg("flea_tick", "Flea and tick treatment", 1, "month", 3, "Spot-on or tablet, by the product's interval (one to three months)."),
		sg("checkup", "Yearly check-up", 1, "year", 21, "Weight, teeth, heart, joints. Twice a year from about eight years old."),
		sg("nails", "Trim the nails", 1, "month", 3, ""),
		sg("dental", "Brush the teeth", 1, "week", 1, "A few times a week keeps a vet dental clean further away."),
	},
	"cat": {
		sg("vaccine", "Cat flu and enteritis vaccine", 1, "year", 21, "Indoor cats often every three years after the first boosters; ask your vet."),
		sg("vaccine", "Rabies vaccine", 1, "year", 21, "Needed to travel; outdoor cats in many places."),
		sg("worming", "Worming tablet", 3, "month", 7, "Every three months for hunters; less for indoor cats."),
		sg("flea_tick", "Flea treatment", 1, "month", 3, ""),
		sg("checkup", "Yearly check-up", 1, "year", 21, "Twice a year from about ten years old: kidneys and thyroid."),
		sg("nails", "Check and trim the claws", 1, "month", 3, ""),
		sg("other", "Change the litter completely", 1, "week", 1, "Scoop daily; wash the tray when you change it."),
	},
	"rabbit": {
		sg("vaccine", "Myxomatosis and RHD vaccine", 1, "year", 21, "Every year, both diseases; RHD2 is covered by the combined vaccine."),
		sg("checkup", "Check teeth and weight", 6, "month", 14, "Overgrown teeth are the most common rabbit problem."),
		sg("nails", "Trim the nails", 2, "month", 7, ""),
		sg("other", "Clean the hutch", 1, "week", 1, ""),
	},
	"rodent": {
		sg("other", "Clean the cage", 1, "week", 1, ""),
		sg("checkup", "Check teeth, nails and weight", 1, "month", 3, ""),
	},
	"bird": {
		sg("other", "Clean the cage", 1, "week", 1, ""),
		sg("checkup", "Avian vet check-up", 1, "year", 21, ""),
		sg("nails", "Check the claws and beak", 2, "month", 7, ""),
	},
	"fish": {
		sg("other", "Partial water change", 1, "week", 1, "About a quarter of the water, dechlorinated and at the same temperature."),
		sg("other", "Clean the filter", 1, "month", 3, "Rinse the media in old tank water, never under the tap."),
		sg("other", "Test the water", 2, "week", 2, "Ammonia, nitrite, nitrate and pH."),
	},
	"reptile": {
		sg("other", "Replace the UVB bulb", 6, "month", 14, "UVB fades long before the bulb stops glowing."),
		sg("other", "Deep clean the enclosure", 1, "month", 3, ""),
		sg("checkup", "Reptile vet check-up", 1, "year", 21, ""),
	},
	"horse": {
		sg("vaccine", "Equine flu and tetanus vaccine", 1, "year", 21, "Competition rules often ask for a booster every six months for flu."),
		sg("worming", "Worm egg count", 3, "month", 7, "Treat on the count rather than by the calendar."),
		sg("other", "Farrier", 6, "week", 7, "Trim or shoes every six to eight weeks."),
		sg("dental", "Dental check", 1, "year", 21, ""),
	},
	"other": {
		sg("checkup", "Yearly check-up", 1, "year", 21, ""),
	},
}

// templatesFor offers the usual care for a pet by its species; older dogs
// and cats see their check-up twice a year.
func templatesFor(p *store.Pet) []suggestion {
	list, ok := templatesBySpecies[p.Species]
	if !ok {
		list = templatesBySpecies["other"]
	}
	y, _ := store.Age(p.BornOn, store.Today())
	senior := y != nil && ((p.Species == "dog" && *y >= 8) || (p.Species == "cat" && *y >= 10))
	out := make([]suggestion, 0, len(list))
	for _, s := range list {
		if senior && s.Kind == "checkup" {
			s.Title, s.EveryN, s.EveryUnit = "Senior check-up", 6, "month"
		}
		out = append(out, s)
	}
	return out
}
