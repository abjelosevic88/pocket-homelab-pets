package server

import (
	"context"
	"math"
	"math/rand"

	"github.com/abjelosevic88/pocket-homelab-pets/internal/store"
)

// seedDemo fills the owner's account with three pets, their vets and
// sitter, care in every state, two years of health log and weights
// (DEMO_DATA, for `make run`, the CI smoke test and the screenshots). Dates
// are relative to today, so the demo always looks current.
func (s *Server) seedDemo(ctx context.Context, uid int64) error {
	// with AUTH_MODE=none this runs inside the first request; finish even
	// when that client goes away
	ctx = context.WithoutCancel(ctx)
	if ps, _ := s.store.ListPets(ctx, uid); len(ps) > 0 {
		return nil
	}
	rng := rand.New(rand.NewSource(42))
	today := store.Today()
	day := func(n int) string { return store.AddDays(today, n) }
	i64 := func(v int64) *int64 { return &v }

	pros := map[string]*store.Pro{
		"vet":    {Name: "Dr. Amra Hodžić", Role: "vet", Company: "Animal Clinic Ilidža", Phone: "+387 33 771 120", Email: "clinic@example.com", Address: "Butmirska cesta 18", Rating: 5, Notes: "Book online; Saturday mornings too."},
		"er":     {Name: "Vet Emergency 24/7", Role: "vet", Company: "VetCentar", Phone: "+387 33 200 911", Address: "Zmaja od Bosne 90", Emergency: true, Rating: 4},
		"groom":  {Name: "Paws & Bubbles", Role: "groomer", Phone: "+387 61 330 452", Website: "https://example.com", Rating: 5},
		"sitter": {Name: "Lejla Kovačević", Role: "sitter", Phone: "+387 62 118 774", Rating: 5, Notes: "Has a key. Feeds twice a day and walks Luna."},
	}
	for _, k := range []string{"vet", "er", "groom", "sitter"} {
		if err := s.store.CreatePro(ctx, uid, pros[k]); err != nil {
			return err
		}
	}
	vet := &pros["vet"].ID

	luna := store.Pet{Name: "Luna", Species: "dog", Breed: "Border Collie", Sex: "female", Neutered: true, BornOn: day(-365*4 - 40), Color: "Black and white",
		Microchip: "977200009876543", PassportNo: "BA-01-0045123", Food: "Dry food, 2 × 140 g a day; a raw carrot as a treat", Allergies: "",
		Insurer: "Allianz Pet", PolicyNo: "PET-2208-114", InsuredUntil: day(24), VetID: vet, Currency: "EUR", MoneyTag: "luna",
		Notes: "Afraid of fireworks: keep her inside on New Year's Eve. Loves the frisbee."}
	mici := store.Pet{Name: "Mici", Species: "cat", Breed: "European Shorthair", Sex: "male", Neutered: true, BornOn: day(-365*11 + 3), Color: "Grey tabby",
		Microchip: "977200001234987", Food: "Renal wet food, 3 pouches a day", Conditions: "Early kidney disease: renal diet, blood test twice a year.",
		VetID: vet, Currency: "EUR", MoneyTag: "mici", Sort: 1}
	kiki := store.Pet{Name: "Kiki", Species: "rabbit", Breed: "Netherland Dwarf", Sex: "female", BornOn: day(-365*2 + 150), Color: "White",
		Food: "Hay without limit, a handful of greens, a spoon of pellets", VetID: vet, Currency: "EUR", Sort: 2}
	for _, p := range []*store.Pet{&luna, &mici, &kiki} {
		if err := s.store.CreatePet(ctx, uid, p); err != nil {
			return err
		}
	}

	type cr struct {
		pet  *store.Pet
		c    store.Care
		cost int64 // what doing it usually costs
	}
	care := []cr{
		{&luna, store.Care{Kind: "vaccine", Title: "Rabies vaccine", EveryN: 1, EveryUnit: "year", DueOn: day(19), SoonDays: 21, ProID: vet, EstCost: i64(3500)}, 3500},
		{&luna, store.Care{Kind: "vaccine", Title: "DHPPi + Lepto vaccine", EveryN: 1, EveryUnit: "year", DueOn: day(19), SoonDays: 21, ProID: vet, EstCost: i64(4500)}, 4500},
		{&luna, store.Care{Kind: "worming", Title: "Worming tablet", EveryN: 3, EveryUnit: "month", DueOn: day(-4), SoonDays: 7}, 1200},
		{&luna, store.Care{Kind: "flea_tick", Title: "Flea and tick tablet", EveryN: 1, EveryUnit: "month", DueOn: day(0), SoonDays: 3}, 2300},
		{&luna, store.Care{Kind: "nails", Title: "Trim the nails", EveryN: 1, EveryUnit: "month", DueOn: day(12), SoonDays: 3}, 0},
		{&luna, store.Care{Kind: "grooming", Title: "Grooming and bath", EveryN: 3, EveryUnit: "month", DueOn: day(38), SoonDays: 7, ProID: &pros["groom"].ID, EstCost: i64(3000)}, 3000},
		{&mici, store.Care{Kind: "checkup", Title: "Kidney blood test", EveryN: 6, EveryUnit: "month", DueOn: day(5), SoonDays: 14, ProID: vet, EstCost: i64(6500),
			Notes: "Creatinine, SDMA and urine. Bring a urine sample if you can."}, 6500},
		{&mici, store.Care{Kind: "vaccine", Title: "Cat flu and enteritis vaccine", EveryN: 1, EveryUnit: "year", DueOn: day(140), SoonDays: 21, ProID: vet}, 3800},
		{&mici, store.Care{Kind: "flea_tick", Title: "Flea spot-on", EveryN: 1, EveryUnit: "month", DueOn: day(9), SoonDays: 3}, 1400},
		{&mici, store.Care{Kind: "medication", Title: "Kidney supplement", EveryN: 1, EveryUnit: "day", DueOn: day(0), SoonDays: 0, Notes: "Half a scoop in the morning food."}, 0},
		{&kiki, store.Care{Kind: "vaccine", Title: "Myxomatosis and RHD vaccine", EveryN: 1, EveryUnit: "year", DueOn: day(-9), SoonDays: 21, ProID: vet, EstCost: i64(4000)}, 4000},
		{&kiki, store.Care{Kind: "nails", Title: "Trim the nails", EveryN: 2, EveryUnit: "month", DueOn: day(26), SoonDays: 7}, 0},
		{&kiki, store.Care{Kind: "other", Title: "Clean the hutch", EveryN: 1, EveryUnit: "week", DueOn: day(2), SoonDays: 1}, 0},
	}
	for i := range care {
		c := &care[i]
		c.c.PetID, c.c.Source = c.pet.ID, "demo"
		if err := s.store.CreateCare(ctx, uid, &c.c); err != nil {
			return err
		}
	}

	// the history: each recurring care done on time-ish back two years
	logRec := func(r store.Record) {
		r.Source, r.Currency = "demo", "EUR"
		_ = s.store.CreateRecord(ctx, uid, &r)
	}
	for _, c := range care {
		if !c.c.Recurring() || c.c.EveryUnit == "day" || c.c.EveryUnit == "week" {
			continue
		}
		due := c.c.DueOn
		for n := 0; n < 30; n++ {
			due = back(due, c.c.EveryN, c.c.EveryUnit)
			if store.DaysBetween(due, today) > 730 {
				break
			}
			done := store.AddDays(due, rng.Intn(5)-2)
			if done > today {
				continue
			}
			cid := c.c.ID
			r := store.Record{PetID: c.pet.ID, CareID: &cid, ProID: c.c.ProID, Date: done, Kind: recordKindFor(c.c.Kind), Title: c.c.Title, Cost: c.cost}
			if r.Kind == "vaccine" {
				r.ValidUntil = store.AddInterval(done, c.c.EveryN, c.c.EveryUnit)
			}
			logRec(r)
			c.c.LastDone, c.c.DoneCount = maxDate(c.c.LastDone, done), c.c.DoneCount+1
		}
		if c.c.LastDone != "" {
			_ = s.store.UpdateCare(ctx, uid, &c.c)
		}
	}
	logRec(store.Record{PetID: luna.ID, ProID: vet, Date: day(-162), Kind: "vet_visit", Title: "Limping on the front left leg", Cost: 4800,
		Notes: "Soft tissue strain. Rest for ten days, short walks on the lead, anti-inflammatory for five days."})
	logRec(store.Record{PetID: luna.ID, ProID: &pros["er"].ID, Date: day(-415), Kind: "vet_visit", Title: "Ate a sock — emergency visit", Cost: 18500,
		Notes: "Vomiting induced; sock out. Bland food for two days."})
	logRec(store.Record{PetID: mici.ID, ProID: vet, Date: day(-190), Kind: "test", Title: "Kidney blood test", Cost: 6500, Notes: "Creatinine 168 µmol/L, SDMA 16. Stable, IRIS stage 2. Keep the renal diet."})
	logRec(store.Record{PetID: mici.ID, ProID: vet, Date: day(-33), Kind: "surgery", Title: "Dental clean under anaesthesia", Cost: 22000, Notes: "Two teeth removed. Soft food for a week."})
	logRec(store.Record{PetID: kiki.ID, Date: day(-58), Kind: "purchase", Title: "New hutch and run", Cost: 14900})
	logRec(store.Record{PetID: kiki.ID, ProID: vet, Date: day(-120), Kind: "symptom", Title: "Not eating for half a day", Notes: "Gut stasis scare. Gave critical care food and a tummy massage; eating again by evening."})
	for m := 0; m < 24; m++ {
		logRec(store.Record{PetID: luna.ID, Date: day(-m*30 - rng.Intn(6)), Kind: "purchase", Title: "Dog food, 12 kg bag", Cost: 5900 + int64(rng.Intn(4))*100})
	}
	for m := 0; m < 12; m++ {
		logRec(store.Record{PetID: mici.ID, Date: day(-m*30 - 3 - rng.Intn(5)), Kind: "purchase", Title: "Renal wet food, 3 boxes", Cost: 4200})
	}

	// weights: Luna steady, Mici slowly losing, Kiki grew up
	addW := func(p *store.Pet, from int, every int, start, drift, wobble float64) {
		for d, i := from, 0; d <= 0; d, i = d+every, i+1 {
			kg := start + drift*float64(i) + (rng.Float64()-.5)*wobble
			_ = s.store.CreateWeight(ctx, uid, &store.Weight{PetID: p.ID, WeighedOn: day(d), Kg: math.Round(kg*100) / 100, Source: "demo"})
		}
	}
	addW(&luna, -720, 60, 17.8, 0.04, 0.5)
	addW(&mici, -540, 45, 5.4, -0.045, 0.12)
	addW(&kiki, -400, 40, 0.75, 0.05, 0.04)
	return nil
}

// back moves a date n units into the past.
func back(date string, n int, unit string) string {
	t, err := store.ParseDate(date)
	if err != nil {
		return date
	}
	switch unit {
	case "day":
		t = t.AddDate(0, 0, -n)
	case "week":
		t = t.AddDate(0, 0, -7*n)
	case "year":
		t = t.AddDate(-n, 0, 0)
	default:
		t = t.AddDate(0, -n, 0)
	}
	return t.Format("2006-01-02")
}

func maxDate(a, b string) string {
	if b > a {
		return b
	}
	return a
}
