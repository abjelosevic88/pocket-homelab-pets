<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Pocket Pets</h1>
<p align="center">Look after your pets on your own server: a profile for each with the microchip, passport, food, allergies, vet and insurance; care that comes back (vaccines, worming, flea and tick, nails, medicine) with a reminder before it is due; a health log of vet visits, vaccines, treatments and what they cost; weight over time; and the vets, groomers and sitters you rely on. Mark care done and the log is written and the next date set. Vet bills book themselves in Pocket Money, due dates show up in Pocket Calendar, the passport scan comes from Pocket Documents, a trip in Pocket Travel reminds you to find a sitter, and Pocket AI can tell you when the next vaccine is due.<br>One Go binary, one SQLite file, one volume. Part of the Pocket apps; works on its own too.</p>
<p align="center">
  <a href="https://github.com/abjelosevic88/pocket-homelab-pets/actions"><img src="https://github.com/abjelosevic88/pocket-homelab-pets/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/abjelosevic88/pocket-homelab-pets/pkgs/container/pocket-homelab-pets"><img src="https://img.shields.io/badge/ghcr.io-amd64%20%7C%20arm64%20%7C%20armv7-blue" alt="image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT"></a>
</p>

---

<p align="center"><img src="docs/screenshots/desktop-overview.png" width="900" alt="The overview: your pets, what needs doing, what is coming up, what runs out, what it cost this year"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-pet.png" alt="A pet: care, the health log, details, vaccines and weight"></td>
    <td width="50%"><img src="docs/screenshots/desktop-log.png" alt="The health log: spending per month and by kind, every entry"></td>
  </tr>
  <tr>
    <td align="center"><sub>Every pet with its care, health log, vaccines, weight, papers and a page for the sitter.</sub></td>
    <td align="center"><sub>The health log: vet visits, vaccines, treatments and food, with what they cost per month and by kind.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/phone-overview.png" alt="The overview on a phone"></td>
    <td width="50%"><img src="docs/screenshots/phone-pet-dark.png" alt="A pet on a phone, dark mode"></td>
  </tr>
  <tr>
    <td align="center"><sub>Made for the phone too: the + button adds to the log, adds care or weighs.</sub></td>
    <td align="center"><sub>Light and dark follow the system.</sub></td>
  </tr>
</table>

## What it does

- **A profile for each pet**: animal, breed, birthday and age, sex and neutered, colour, microchip and passport number, food and amounts, allergies, ongoing health matters, the vet, the insurance with its end date, notes. Pets that passed away stay, in memory, without reminders.
- **Care that comes back**: every N days, weeks, months or years, or once. Due soon, due today, overdue; mark it done (with the cost and who did it) and the next date is counted from that day. Skip once or move it later.
- **The usual care**: pick a pet and get the usual care for its species — rabies and core vaccines, worming, flea and tick, check-ups (twice a year for older dogs and cats), nails, the hutch, the aquarium water — or ask Pocket AI about this pet.
- **The health log**: vet visits, vaccines (with how long they hold), treatments, medicine, grooming, symptoms, tests, surgery, food and supplies; spending per month, by kind and per pet.
- **Vaccines and insurance that run out**, a month ahead; **birthdays**; and **trips** from Pocket Travel with the care that falls due while you are away.
- **Weight over time**, with the change since last time and a chart.
- **For the sitter**: one page with food, medicine, what is due, allergies, the vet and the 24/7 emergency clinic — copy it or print it.
- **Vets & sitters**: the vet, the emergency clinic, groomer, sitter, walker, boarding — call, email or map in one tap, with their visits and what they cost.
- **One message a day** when care becomes due, a vaccine or the insurance runs out, a birthday comes or a trip needs a sitter (Apprise, ntfy or a JSON webhook).
- **Everyone their own**: each person has their own pets, settings and connections; admins see no one else's.
- **Share a pet** with your partner, a space or everyone at home (Pocket Core spaces, "Shared with" in the pet's form). They see the pet with its care, log and weights, mark care done, log and weigh — each entry shows who wrote it — and get the care in their own daily message. Changing the pet, its care plan, its papers and who it is shared with stays with you; exports and calendar events stay per person.
- **Export and import** as JSON (idempotent), the health log as CSV, a whole-database backup for admins.

## Run it

```sh
docker run -d --name pocket-pets -p 8080:8080 -v ./data:/data \
  -e BASE_URL=https://pets.example.com -e SECURE_COOKIES=true \
  ghcr.io/abjelosevic88/pocket-homelab-pets:latest
```

or `docker compose up -d` with [docker-compose.yml](docker-compose.yml). Open it, create the first account and add your pet. All options: [docs/configuration.md](docs/configuration.md). API: [docs/api.md](docs/api.md).

## With Pocket Core

Set `CORE_URL` and `CORE_REGISTRATION_KEY` and Pets joins the box: people sign in with Pocket Core, and through app links each person's pets reach their own Pocket apps with nothing to paste:

| App | What Pets does there | Scopes |
|---|---|---|
| Pocket Money | a vet bill in the log becomes a transaction on your account; edits follow, delete removes it | `accounts:read`, `transactions:write` |
| Pocket Calendar | care due dates as all-day events, moved when the date changes | `calendar:read`, `calendar:write` |
| Pocket Tasks | “Add to my tasks” on care, with its due date and a link back | `tasks:write` |
| Pocket Contacts | pick the vet or the sitter from your address book | `contacts:read` |
| Pocket Documents | keep the passport scan, lab results or an invoice with a pet or a visit | `documents:read` |
| Pocket Travel | coming trips with the care due while you are away, and a sitter reminder | `trips:read` |
| Pocket AI | care suggestions for this pet; the Ask button on every page | inference |

Other apps can read your pets (`pets:read`: Pocket AI's “when is Luna's next vaccine?”, Pocket Day's journal, Pocket Renewals' list of what runs out) or log for you (`pets:write`: a vet bill booked elsewhere, a smart scale's weight). Events on the bus: `pets.care_done`, `pets.care_due`, `pets.record_added`, `pets.record_saved`, `pets.weight_added`, `pets.pet_saved`, `pets.ending`. Without Core every connection can be made directly with a URL and a token; the Core-only choices stay visible, greyed out.

Pocket Search and Pocket Hub find Pets on their own, with nothing to set up in either: your pets, their care, the health log and your vets and sitters turn up in Search (`!pets rabies`), Hub shows a "Pet care" widget with what is overdue or due soon, and a quick line typed in Hub lands in the health log ("Mia: threw up after dinner"; with one pet the name is not needed). The pets' day is offered the same way (Pocket Day keeps its own, fuller reading through `pets:read` for now). The routes are in [docs/api.md](docs/api.md#pocket-search-pocket-day-and-pocket-hub).

A pet has a Pocket address (`pocket://pets/pet/<id>`, opened at `/pets/<id>`): a note or a task that links to it shows under "Linked from" on the pet, and the links in a pet's notes count the other way.

## Develop

```sh
make dev     # API on :8080 with demo data + Vite on :5173
make test    # go vet, go test, tsc
make         # web + binary
```

MIT licensed. Care suggestions are general guidance; your vet's advice and the dates in the passport come first.
