# API

JSON over HTTP at `/api/v1`. Authenticate with the session cookie, a personal token (`Authorization: Bearer ppt_…`, Settings → API & shortcuts), a Pocket Core device or user token, or a Pocket Core app-link token. Everything is per person: another person's ids answer 404. Money is in **minor units** (cents) of the home's currency; dates are `YYYY-MM-DD`. PUT bodies are partial: only the keys you send change.

## Overview

| Route | What |
|---|---|
| `GET /overview?pet_id` | Counts (overdue, due, soon), what needs doing, the next two months, recent log, vaccines and insurance that run out, birthdays, trips from Pocket Travel with the care due while away, spending this year vs last year to date |
| `GET /due?days=30&pet_id` | `{overdue, due, soon, upcoming, counts}` — what the Pocket AI briefing reads |
| `GET /day/{date}` | One day: log entries, weights, care due and birthdays that day (Pocket Day) |
| `GET /search?q&limit` | Pets, care, log entries and vets/sitters matching `q` |
| `GET /spending?months=12&pet_id` | Spent per month, per kind, per pet and per year |
| `GET /trips?days=90` | Coming trips from Pocket Travel with the care due during each (`{trips, error}`) |

## Pets, vets and sitters

| Route | What |
|---|---|
| `GET/POST /pets`, `GET/PUT/DELETE /pets/{id}` | `name`, `species` (dog, cat, rabbit, rodent, bird, fish, reptile, horse, other), `breed`, `sex` (male, female, ""), `neutered`, `born_on`, `color`, `microchip`, `passport_no`, `food`, `allergies`, `conditions`, `insurer`, `policy_no`, `insured_until`, `vet_id`, `currency`, `money_tag`, `notes`, `passed_on` (pauses its care), `archived`, `sort`, `share` (see Sharing). GET adds its care, log, weights, the latest vaccine of each name, insurance state, attachments and suggestions; every pet says `mine` and `owner_name` |
| `POST /pets/{id}/weights` | `{kg, weighed_on, note}` |
| `GET /weights?pet_id&limit`, `PUT/DELETE /weights/{id}` | Newest first, each with `change` (kg since the one before) |
| `GET /templates?pet_id` or `?species` | The usual care for the species (senior check-ups for older dogs and cats) |
| `POST /pets/{id}/suggest` | Care suggestions from the AI for this pet (nothing saved) |
| `GET /breeds` | Breeds used so far |
| `GET/POST /pros`, `GET/PUT/DELETE /pros/{id}`, `POST /pros/from-contact {contact_id, role}` | `name`, `role` (vet, groomer, sitter, walker, boarding, trainer, shop, other), `company`, `phone`, `email`, `website`, `address`, `emergency` (24/7), `rating` 0–5, `notes`, `contact_id` |
| `POST /attachments`, `DELETE /attachments/{id}` | `{owner_kind: pet|record, owner_id, kind: document|url, ref (Pocket Documents id) or url, title}` |

## Sharing

A pet's `share` is who else sees it, the same in every Pocket app (Pocket Core `docs/spaces.md`): `""` only you (the default), `"household"` everyone with an account on the box, `"space:<n>"` a space made in Core (a partner, the kids). Everything under the pet — care, log entries, weights, papers — follows the pet and stays the owner's.

- Lists, search, the day, the widget, quick capture, spending, the overview and the daily message include the pets shared with you; Core is asked once per request (cached 30 s), so someone taken out of a space loses the pet within half a minute. Without Core nothing is shared.
- People the pet is shared with may read everything and **look after it**: `POST /care/{id}/done`, `POST /records`, `POST /pets/{id}/weights`, and change or delete the entries and weighings they wrote. Log entries and weighings carry `by_user_id` and `by_name`; a cost they enter is booked in their own Pocket Money.
- **The owner only**: changing or deleting the pet and its `share`, the care plan (add, change, skip, snooze, delete, add to Tasks), papers and links, and changing anyone else's entries. Someone the pet is shared with gets `403`; anyone else `404`.
- Exports, imports (a `share` in a file is dropped) and calendar events stay per person; events about a shared pet go to its owner, with `by_email` when someone else did it.
- `GET /pocket/spaces` answers the share picker (`{choices: [{value, label, detail}]}`), `GET /pocket/backlinks?kind=pet&id=` the "Linked from" list.

## Care

| Route | What |
|---|---|
| `GET /care?pet_id&kind&q&all=1` | Soonest first, each with `status` (overdue, due, soon, ok, paused, done) and `days_left` |
| `POST /care`, `POST /care/bulk {care: […]}` | `title`, `pet_id`, `kind` (vaccine, worming, flea_tick, checkup, dental, grooming, nails, medication, other), `every_n` (0 = once), `every_unit` (day, week, month, year), `due_on` (or `last_done` to count from), `soon_days`, `pro_id`, `est_cost`, `notes`, `paused` |
| `GET/PUT/DELETE /care/{id}` | |
| `POST /care/{id}/done` | `{date, cost, pro_id, notes, valid_until, log: true, money: true, account_id, category_id}` → a log entry (a vaccine holds until the next due date unless `valid_until` says otherwise; booked in Pocket Money when asked) and the next due date, counted from `date` |
| `POST /care/{id}/skip`, `POST /care/{id}/snooze {days}` | Next interval without a log entry; move the date |
| `POST /care/{id}/task` | Add it to Pocket Tasks |

## The health log

| Route | What |
|---|---|
| `GET /records?pet_id&pro_id&kind&from&to&q&limit&offset` | Newest first, `{records, total}` |
| `POST /records` | `title`, `date`, `kind` (vet_visit, vaccine, treatment, medication, grooming, symptom, test, surgery, purchase, other), `valid_until`, `cost`, `pet_id`, `care_id`, `pro_id`, `notes`, `external_id` (a repeat returns the first), `money` (book in Pocket Money; default: the setting) |
| `GET/PUT/DELETE /records/{id}` | Changes to the date, cost, title and vet follow to the Money transaction; a cost of 0 or DELETE removes it |
| `POST /records/{id}/money` | Book it in Pocket Money now |

## The other Pocket apps

`GET /links/money/accounts`, `/links/money/categories?account_id`, `/links/calendar/calendars`, `/links/contacts?q`, `/links/documents?q` answer `{connected, detail, items}` from the person's own connection. `POST /links/calendar/sync` brings the calendar up to date now.

## Pocket Core app links

Pets offers `pets:read` (overview, due, day, search, spending, pets, care, log, weights, vets and sitters) and `pets:write` (`POST /records`, `PUT/DELETE /records/{id}` and `PUT/DELETE /weights/{id}` for what that app added, `POST /pets/{id}/weights`, `POST /care/{id}/done`). Everything else answers 403 to a link token.

## Pocket Search, Pocket Day and Pocket Hub

Pets answers the four routes every Pocket app can offer (`docs/capabilities.md` in Pocket Core), so Pocket Search, Pocket Day and Pocket Hub find it on their own. Each has its own link scope that opens that one route and nothing else; a signed-in person or a personal token can call them too. Addresses (`url`) are paths in the app.

| Route | Scope | What |
|---|---|---|
| `GET /pocket/search?q&limit` | `pocket:search` | `{items}`: pets, care, log entries and vets and sitters matching `q`, the closest first. Each has `id`, `title`, `snippet` (which pet, what, who), `kind` (pet, care, record, vet, helper), `date` (care: when it is due, log entry: its day) and `url` |
| `GET /pocket/day/{date}` | `pocket:day` | `{date, summary, items}`: the log entries of that day (food and supplies left out), the weighings and the birthdays. An item has `title` ("Rex: Check-up"), `sub` (the vet or the note), `kind`, `amount` and `currency` when it cost something, `url` |
| `GET /pocket/widget` | `pocket:widget` | `{line, metrics, items, url}`: care that is overdue, due today or due soon. `line` is "1 overdue, 2 due soon" or "Nothing needs doing right now"; the items are the late ones first, then the soonest, with `detail` "3 days overdue" or "In 2 days" |
| `POST /pocket/capture` | `pocket:capture` | `{request_id, kind: "record", text, date}` adds a log entry of kind `other`, today unless `date` says otherwise, and answers `201 {id, title, url}`. With one pet it is hers. With more, start with the pet's name: "Mia: threw up after dinner" is kept for Mia as "Threw up after dinner", "Mia threw up after dinner" is kept whole; without a name the answer is `400`. More lines become the notes. The same `request_id` again answers the same and adds nothing |

It uses Pocket Money (`accounts:read`, `transactions:write`), Pocket Calendar (`calendar:read`, `calendar:write`), Pocket Tasks (`tasks:write`), Pocket Contacts (`contacts:read`), Pocket Documents (`documents:read`), Pocket Travel (`trips:read`) and Pocket AI inference. Events, each with `user_email`: `pets.care_done`, `pets.care_due`, `pets.record_added`, `pets.record_saved` (an edit), `pets.weight_added`, `pets.pet_saved` (subject `pet:<id>`; `pet_id`, `name`, `species`, `insurer`, `insured_until`, `born_on`, `passed_on`, `archived` — Pocket Renewals picks up the insurance from it) and `pets.ending` (a vaccine or the insurance runs out within 30 days).

## Settings, data

`GET/PUT /settings`, `GET /settings/system`, `POST /integrations/test {which}`, `POST /notify/test`, `POST /notify/check` (run the daily check now), `GET/POST/DELETE /tokens`, `GET /backup` (admin), `GET /export.json`, `GET /export.csv`, `POST /import` (an export; importing the same file twice adds nothing), `GET /pocket/portable` (Pocket Move can copy your pets out and bring them in: `move:export` / `move:import` links). Health: `GET /healthz`, `/readyz`, `/metrics`.
