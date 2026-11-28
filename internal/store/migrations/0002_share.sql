-- Spaces (Pocket Core docs/spaces.md): a pet can be shared with a partner, a
-- space or everyone at home. Everything under the pet (care, the health log,
-- weights, papers) follows the pet's share and stays the owner's rows.
-- '' = only the owner, 'household', 'space:<n>'.
ALTER TABLE pets ADD COLUMN share TEXT NOT NULL DEFAULT '';
CREATE INDEX pets_share ON pets(share) WHERE share <> '';

-- Who wrote a log entry or a weighing (someone the pet is shared with logs
-- it on the owner's pet); NULL = the owner, as before.
ALTER TABLE records ADD COLUMN by_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE weights ADD COLUMN by_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
