CREATE TABLE users (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  email         TEXT NOT NULL UNIQUE,
  name          TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL DEFAULT '',
  role          TEXT NOT NULL DEFAULT 'member',
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at    TEXT
);

CREATE TABLE sessions (
  id         TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE api_tokens (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name         TEXT NOT NULL DEFAULT '',
  token_hash   TEXT NOT NULL UNIQUE,
  prefix       TEXT NOT NULL DEFAULT '',
  last_used_at TEXT,
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

-- Box-wide settings (title, setup flag); everything else is personal.
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE user_settings (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, key)
);

CREATE TABLE cache (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL DEFAULT '',
  fetched_at TEXT NOT NULL
);


-- ---------- Pocket Pets: everything below is per person ----------

-- Someone who looks after the pets: the vet, a groomer, a sitter.
CREATE TABLE pros (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  role        TEXT NOT NULL DEFAULT 'vet',             -- vet | groomer | sitter | walker | boarding | trainer | shop | other
  company     TEXT NOT NULL DEFAULT '',                -- the clinic, the salon
  phone       TEXT NOT NULL DEFAULT '',
  email       TEXT NOT NULL DEFAULT '',
  website     TEXT NOT NULL DEFAULT '',
  address     TEXT NOT NULL DEFAULT '',
  notes       TEXT NOT NULL DEFAULT '',
  rating      INTEGER NOT NULL DEFAULT 0,              -- 0 none, 1–5
  emergency   INTEGER NOT NULL DEFAULT 0,              -- open around the clock
  contact_id  INTEGER,                                 -- the card in Pocket Contacts, if linked
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX pros_user ON pros(user_id, name);

-- A pet.
CREATE TABLE pets (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id        INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name           TEXT NOT NULL,
  species        TEXT NOT NULL DEFAULT 'dog',          -- dog | cat | rabbit | rodent | bird | fish | reptile | horse | other
  breed          TEXT NOT NULL DEFAULT '',
  sex            TEXT NOT NULL DEFAULT '',             -- male | female | ''
  neutered       INTEGER NOT NULL DEFAULT 0,
  born_on        TEXT NOT NULL DEFAULT '',             -- YYYY-MM-DD (a guess is fine)
  color          TEXT NOT NULL DEFAULT '',
  microchip      TEXT NOT NULL DEFAULT '',
  passport_no    TEXT NOT NULL DEFAULT '',
  food           TEXT NOT NULL DEFAULT '',             -- what and how much
  allergies      TEXT NOT NULL DEFAULT '',
  conditions     TEXT NOT NULL DEFAULT '',             -- ongoing health matters
  insurer        TEXT NOT NULL DEFAULT '',
  policy_no      TEXT NOT NULL DEFAULT '',
  insured_until  TEXT NOT NULL DEFAULT '',
  vet_id         INTEGER REFERENCES pros(id) ON DELETE SET NULL,
  currency       TEXT NOT NULL DEFAULT 'EUR',
  money_tag      TEXT NOT NULL DEFAULT '',             -- tag put on Pocket Money bookings
  notes          TEXT NOT NULL DEFAULT '',
  passed_on      TEXT NOT NULL DEFAULT '',             -- remembered, not deleted
  archived       INTEGER NOT NULL DEFAULT 0,
  sort           INTEGER NOT NULL DEFAULT 0,
  created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX pets_user ON pets(user_id, archived, sort);

-- Care that comes back (vaccines, worming, flea and tick, nails) or happens
-- once. Done -> a log entry and the next due date.
CREATE TABLE care (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  pet_id          INTEGER NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
  pro_id          INTEGER REFERENCES pros(id) ON DELETE SET NULL,
  kind            TEXT NOT NULL DEFAULT 'other',       -- vaccine | worming | flea_tick | checkup | dental | grooming | nails | medication | other
  title           TEXT NOT NULL,
  notes           TEXT NOT NULL DEFAULT '',
  every_n         INTEGER NOT NULL DEFAULT 0,          -- 0 = once
  every_unit      TEXT NOT NULL DEFAULT 'month',       -- day | week | month | year
  due_on          TEXT NOT NULL,                       -- YYYY-MM-DD
  soon_days       INTEGER NOT NULL DEFAULT 7,          -- "due soon" this many days before
  est_cost        INTEGER,                             -- minor units, a guess
  last_done       TEXT NOT NULL DEFAULT '',
  done_count      INTEGER NOT NULL DEFAULT 0,
  paused          INTEGER NOT NULL DEFAULT 0,
  finished_at     TEXT NOT NULL DEFAULT '',            -- a one-off that is done
  notified_level  TEXT NOT NULL DEFAULT '',            -- soon | due | overdue, the last push
  notified_on     TEXT NOT NULL DEFAULT '',
  cal_event_id    INTEGER,                             -- the event in Pocket Calendar
  cal_synced      TEXT NOT NULL DEFAULT '',            -- what the event shows, "" = needs a push
  task_id         INTEGER,                             -- a task in Pocket Tasks
  source          TEXT NOT NULL DEFAULT 'web',
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX care_user ON care(user_id, pet_id, due_on);

-- The health log: vet visits, vaccines given, treatments, what it cost.
CREATE TABLE records (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  pet_id        INTEGER NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
  care_id       INTEGER REFERENCES care(id) ON DELETE SET NULL,
  pro_id        INTEGER REFERENCES pros(id) ON DELETE SET NULL,
  date          TEXT NOT NULL,
  kind          TEXT NOT NULL DEFAULT 'vet_visit',     -- vet_visit | vaccine | treatment | medication | grooming | symptom | test | surgery | purchase | other
  title         TEXT NOT NULL,
  notes         TEXT NOT NULL DEFAULT '',
  valid_until   TEXT NOT NULL DEFAULT '',              -- a vaccine or treatment holds until
  cost          INTEGER NOT NULL DEFAULT 0,            -- minor units
  currency      TEXT NOT NULL DEFAULT 'EUR',
  money_tx_id   INTEGER,                               -- the booking in Pocket Money
  money_user_id INTEGER,
  source        TEXT NOT NULL DEFAULT 'web',           -- web | api | import | demo | <app slug>
  external_id   TEXT NOT NULL DEFAULT '',
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX records_user ON records(user_id, pet_id, date);
CREATE UNIQUE INDEX records_external ON records(user_id, external_id) WHERE external_id <> '';

-- Weight over time.
CREATE TABLE weights (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  pet_id      INTEGER NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
  weighed_on  TEXT NOT NULL,                           -- YYYY-MM-DD
  kg          REAL NOT NULL,
  note        TEXT NOT NULL DEFAULT '',
  source      TEXT NOT NULL DEFAULT 'web',
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX weights_pet ON weights(user_id, pet_id, weighed_on);

-- A paper or a link kept with a pet or a log entry: the pet passport, a
-- lab result, an invoice in Pocket Documents.
CREATE TABLE attachments (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  owner_kind  TEXT NOT NULL,                           -- pet | record
  owner_id    INTEGER NOT NULL,
  kind        TEXT NOT NULL DEFAULT 'url',             -- document | url
  ref         TEXT NOT NULL DEFAULT '',                -- the Pocket Documents id
  title       TEXT NOT NULL DEFAULT '',
  url         TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX attachments_owner ON attachments(user_id, owner_kind, owner_id);
