package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// owns reports ErrNotFound unless the row exists and belongs to the person.
// table is one of ours, never user input.
func (s *Store) owns(ctx context.Context, table string, uid int64, id *int64) error {
	if id == nil || *id == 0 {
		return nil
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM `+table+` WHERE id = ? AND user_id = ?`, *id, uid).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// OwnsPet is owns for a pet id.
func (s *Store) OwnsPet(ctx context.Context, uid, id int64) error {
	return s.owns(ctx, "pets", uid, &id)
}

func nullID(p *int64) any {
	if p == nil || *p == 0 {
		return nil
	}
	return *p
}

func scanID(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return conflict(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- pets ----------

const petCols = `p.id, p.user_id, p.name, p.species, p.breed, p.sex, p.neutered, p.born_on, p.color, p.microchip, p.passport_no, p.food, p.allergies,
	p.conditions, p.insurer, p.policy_no, p.insured_until, p.vet_id, p.currency, p.money_tag, p.notes, p.passed_on, p.archived, p.sort, p.created_at, p.updated_at,
	p.share, COALESCE(NULLIF(u.name, ''), u.email, ''), COALESCE(v.name, ''), COALESCE(v.phone, '')`

const petFrom = ` FROM pets p LEFT JOIN pros v ON v.id = p.vet_id LEFT JOIN users u ON u.id = p.user_id`

func scanPet(row interface{ Scan(...any) error }) (*Pet, error) {
	var p Pet
	var vet sql.NullInt64
	if err := row.Scan(&p.ID, &p.UserID, &p.Name, &p.Species, &p.Breed, &p.Sex, &p.Neutered, &p.BornOn, &p.Color, &p.Microchip, &p.PassportNo, &p.Food, &p.Allergies,
		&p.Conditions, &p.Insurer, &p.PolicyNo, &p.InsuredUntil, &vet, &p.Currency, &p.MoneyTag, &p.Notes, &p.PassedOn, &p.Archived, &p.Sort, &p.CreatedAt, &p.UpdatedAt,
		&p.Share, &p.OwnerName, &p.VetName, &p.VetPhone); err != nil {
		return nil, err
	}
	p.VetID = scanID(vet)
	return &p, nil
}

// Age is how old someone born on born is on today, in whole years and the
// months beyond them; nil without a birth date.
func Age(born, today string) (*int, *int) {
	b, err1 := ParseDate(born)
	t, err2 := ParseDate(today)
	if err1 != nil || err2 != nil || t.Before(b) {
		return nil, nil
	}
	months := (t.Year()-b.Year())*12 + int(t.Month()) - int(b.Month())
	if t.Day() < b.Day() {
		months--
	}
	y, m := months/12, months%12
	return &y, &m
}

// NextBirthday is the next date (today included) the pet turns a year older.
func NextBirthday(born, today string) string {
	b, err1 := ParseDate(born)
	t, err2 := ParseDate(today)
	if err1 != nil || err2 != nil {
		return ""
	}
	for y := t.Year(); y <= t.Year()+1; y++ {
		d := time.Date(y, b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
		if d.Month() != b.Month() { // 29 February in a short year
			d = time.Date(y, 3, 1, 0, 0, 0, 0, time.UTC)
		}
		if !d.Before(t) && d.After(b) {
			return d.Format("2006-01-02")
		}
	}
	return ""
}

// petFigures fills what is counted for a pet. Everything under a pet is
// kept under its owner, so the owner's id is used, whoever asks.
func (s *Store) petFigures(ctx context.Context, p *Pet) {
	uid := p.UserID
	today := Today()
	var next sql.NullString
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1),
		COALESCE(SUM(CASE WHEN due_on < ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN due_on >= ? AND julianday(due_on) - julianday(?) <= soon_days THEN 1 ELSE 0 END), 0),
		MIN(due_on)
		FROM care WHERE user_id = ? AND pet_id = ? AND paused = 0 AND finished_at = ''`, today, today, today, uid, p.ID).Scan(&p.Open, &p.Overdue, &p.DueSoon, &next)
	p.NextDue = next.String
	var last sql.NullString
	_ = s.DB.QueryRowContext(ctx, `SELECT MAX(date) FROM records WHERE user_id = ? AND pet_id = ? AND kind IN ('vet_visit', 'vaccine', 'surgery', 'test')`, uid, p.ID).Scan(&last)
	p.LastVisit = last.String
	_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(cost), 0) FROM records WHERE user_id = ? AND pet_id = ? AND date >= ?`, uid, p.ID, today[:4]+"-01-01").Scan(&p.Spent)
	if ws, err := s.ListWeights(ctx, uid, p.ID, 1); err == nil && len(ws) > 0 {
		p.Weight = &ws[0]
	}
	end := today
	if p.PassedOn != "" {
		end = p.PassedOn
	}
	p.AgeYears, p.AgeMonths = Age(p.BornOn, end)
	if p.PassedOn == "" && !p.Archived {
		p.Birthday = NextBirthday(p.BornOn, today)
	}
}

// ListPets lists a person's own pets with their figures (archived last).
func (s *Store) ListPets(ctx context.Context, uid int64) ([]Pet, error) {
	return s.ListPetsFor(ctx, uid, nil)
}

// ListPetsFor lists the person's pets and the pets others shared into one of
// the spaces in shares (the person's own first among equals).
func (s *Store) ListPetsFor(ctx context.Context, uid int64, shares []string) ([]Pet, error) {
	where, args := visible("p", "p", uid, shares)
	args = append(args, uid)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+petCols+petFrom+` WHERE `+where+` ORDER BY p.archived, p.passed_on <> '', p.user_id <> ?, p.sort, p.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []Pet{}
	for rows.Next() {
		p, err := scanPet(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Mine = out[i].UserID == uid
		s.petFigures(ctx, &out[i])
	}
	return out, nil
}

// GetPet reads one of the person's own pets.
func (s *Store) GetPet(ctx context.Context, uid, id int64) (*Pet, error) {
	p, err := scanPet(s.DB.QueryRowContext(ctx, `SELECT `+petCols+petFrom+` WHERE p.id = ? AND p.user_id = ?`, id, uid))
	if err != nil {
		return nil, notFound(err)
	}
	p.Mine = true
	s.petFigures(ctx, p)
	return p, nil
}

// GetPetAny reads a pet whoever owns it, for the sharing check (the server
// decides who may see it; Mine is left false).
func (s *Store) GetPetAny(ctx context.Context, id int64) (*Pet, error) {
	p, err := scanPet(s.DB.QueryRowContext(ctx, `SELECT `+petCols+petFrom+` WHERE p.id = ?`, id))
	if err != nil {
		return nil, notFound(err)
	}
	s.petFigures(ctx, p)
	return p, nil
}

// CreatePet adds a pet.
func (s *Store) CreatePet(ctx context.Context, uid int64, p *Pet) error {
	if err := s.owns(ctx, "pros", uid, p.VetID); err != nil {
		return err
	}
	if p.Currency == "" {
		p.Currency = "EUR"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO pets (user_id, name, species, breed, sex, neutered, born_on, color, microchip, passport_no, food, allergies,
		conditions, insurer, policy_no, insured_until, vet_id, currency, money_tag, notes, passed_on, archived, sort, share)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uid, p.Name, p.Species, p.Breed, p.Sex, boolInt(p.Neutered), p.BornOn, p.Color, p.Microchip, p.PassportNo, p.Food, p.Allergies,
		p.Conditions, p.Insurer, p.PolicyNo, p.InsuredUntil, nullID(p.VetID), p.Currency, p.MoneyTag, p.Notes, p.PassedOn, boolInt(p.Archived), p.Sort, p.Share)
	if err != nil {
		return err
	}
	p.ID, _ = res.LastInsertId()
	p.UserID = uid
	return nil
}

// UpdatePet saves a pet.
func (s *Store) UpdatePet(ctx context.Context, uid int64, p *Pet) error {
	if err := s.owns(ctx, "pros", uid, p.VetID); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE pets SET name = ?, species = ?, breed = ?, sex = ?, neutered = ?, born_on = ?, color = ?, microchip = ?, passport_no = ?,
		food = ?, allergies = ?, conditions = ?, insurer = ?, policy_no = ?, insured_until = ?, vet_id = ?, currency = ?, money_tag = ?, notes = ?, passed_on = ?,
		archived = ?, sort = ?, share = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		p.Name, p.Species, p.Breed, p.Sex, boolInt(p.Neutered), p.BornOn, p.Color, p.Microchip, p.PassportNo, p.Food, p.Allergies, p.Conditions, p.Insurer,
		p.PolicyNo, p.InsuredUntil, nullID(p.VetID), p.Currency, p.MoneyTag, p.Notes, p.PassedOn, boolInt(p.Archived), p.Sort, p.Share, Now(), p.ID, uid)
	if err := affected(res, err); err != nil {
		return err
	}
	if p.PassedOn != "" || p.Archived {
		// no more reminders for a pet that is gone
		_, err = s.DB.ExecContext(ctx, `UPDATE care SET paused = 1, cal_synced = '' WHERE user_id = ? AND pet_id = ? AND paused = 0 AND finished_at = ''`, uid, p.ID)
	}
	return err
}

// DeletePet removes a pet with everything about it.
func (s *Store) DeletePet(ctx context.Context, uid, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, q := range []string{
		`DELETE FROM attachments WHERE user_id = ? AND owner_kind = 'record' AND owner_id IN (SELECT id FROM records WHERE pet_id = ?)`,
		`DELETE FROM attachments WHERE user_id = ? AND owner_kind = 'pet' AND owner_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, uid, id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM pets WHERE id = ? AND user_id = ?`, id, uid)
	if err := affected(res, err); err != nil {
		return err
	}
	return tx.Commit()
}

// Breeds lists the breeds the person has used for a species.
func (s *Store) Breeds(ctx context.Context, uid int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT breed FROM pets WHERE user_id = ? AND breed <> '' GROUP BY breed ORDER BY COUNT(1) DESC, breed`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ---------- pros ----------

const proCols = `id, user_id, name, role, company, phone, email, website, address, notes, rating, emergency, contact_id, created_at, updated_at`

func scanPro(row interface{ Scan(...any) error }) (*Pro, error) {
	var p Pro
	var c sql.NullInt64
	if err := row.Scan(&p.ID, &p.UserID, &p.Name, &p.Role, &p.Company, &p.Phone, &p.Email, &p.Website, &p.Address, &p.Notes, &p.Rating, &p.Emergency, &c,
		&p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.ContactID = scanID(c)
	return &p, nil
}

// ListPros lists the person's vets, groomers and sitters with their visits.
func (s *Store) ListPros(ctx context.Context, uid int64, q string) ([]Pro, error) {
	query := `SELECT ` + proCols + ` FROM pros WHERE user_id = ?`
	args := []any{uid}
	if q != "" {
		like := "%" + strings.ToLower(q) + "%"
		query += ` AND (lower(name) LIKE ? OR lower(role) LIKE ? OR lower(company) LIKE ? OR lower(notes) LIKE ? OR lower(address) LIKE ?)`
		args = append(args, like, like, like, like, like)
	}
	rows, err := s.DB.QueryContext(ctx, query+` ORDER BY name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	out := []Pro{}
	for rows.Next() {
		p, err := scanPro(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		s.proFigures(ctx, uid, &out[i])
	}
	return out, nil
}

func (s *Store) proFigures(ctx context.Context, uid int64, p *Pro) {
	var last sql.NullString
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(1), MAX(date), COALESCE(SUM(cost), 0) FROM records WHERE user_id = ? AND pro_id = ?`, uid, p.ID).Scan(&p.Visits, &last, &p.Spent)
	p.LastVisit = last.String
}

// GetPro reads one pro.
func (s *Store) GetPro(ctx context.Context, uid, id int64) (*Pro, error) {
	p, err := scanPro(s.DB.QueryRowContext(ctx, `SELECT `+proCols+` FROM pros WHERE id = ? AND user_id = ?`, id, uid))
	if err != nil {
		return nil, notFound(err)
	}
	s.proFigures(ctx, uid, p)
	return p, nil
}

// CreatePro adds a pro.
func (s *Store) CreatePro(ctx context.Context, uid int64, p *Pro) error {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO pros (user_id, name, role, company, phone, email, website, address, notes, rating, emergency, contact_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uid, p.Name, p.Role, p.Company, p.Phone, p.Email, p.Website, p.Address, p.Notes, p.Rating, boolInt(p.Emergency), nullID(p.ContactID))
	if err != nil {
		return err
	}
	p.ID, _ = res.LastInsertId()
	return nil
}

// UpdatePro saves a pro.
func (s *Store) UpdatePro(ctx context.Context, uid int64, p *Pro) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE pros SET name = ?, role = ?, company = ?, phone = ?, email = ?, website = ?, address = ?, notes = ?, rating = ?,
		emergency = ?, contact_id = ?, updated_at = ? WHERE id = ? AND user_id = ?`, p.Name, p.Role, p.Company, p.Phone, p.Email, p.Website, p.Address, p.Notes,
		p.Rating, boolInt(p.Emergency), nullID(p.ContactID), Now(), p.ID, uid)
	return affected(res, err)
}

// DeletePro removes a pro; the visits stay in the log.
func (s *Store) DeletePro(ctx context.Context, uid, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM pros WHERE id = ? AND user_id = ?`, id, uid)
	return affected(res, err)
}

// ---------- attachments ----------

// ownerTable maps an attachment owner kind to its table.
var ownerTable = map[string]string{"pet": "pets", "record": "records"}

// ValidOwnerKind reports whether attachments can hang off this kind.
func ValidOwnerKind(k string) bool { _, ok := ownerTable[k]; return ok }

func (s *Store) attachments(ctx context.Context, q string, args ...any) ([]Attachment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, user_id, owner_kind, owner_id, kind, ref, title, url, created_at FROM attachments `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.UserID, &a.OwnerKind, &a.OwnerID, &a.Kind, &a.Ref, &a.Title, &a.URL, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAttachments lists what is kept with one owner.
func (s *Store) ListAttachments(ctx context.Context, uid int64, kind string, id int64) ([]Attachment, error) {
	return s.attachments(ctx, `WHERE user_id = ? AND owner_kind = ? AND owner_id = ? ORDER BY id`, uid, kind, id)
}

// AllAttachments lists every attachment of a person (the export).
func (s *Store) AllAttachments(ctx context.Context, uid int64) ([]Attachment, error) {
	return s.attachments(ctx, `WHERE user_id = ? ORDER BY id`, uid)
}

// CreateAttachment keeps a paper or link with something of the person's.
func (s *Store) CreateAttachment(ctx context.Context, uid int64, a *Attachment) error {
	t, ok := ownerTable[a.OwnerKind]
	if !ok {
		return ErrNotFound
	}
	if err := s.owns(ctx, t, uid, &a.OwnerID); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO attachments (user_id, owner_kind, owner_id, kind, ref, title, url) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uid, a.OwnerKind, a.OwnerID, a.Kind, a.Ref, a.Title, a.URL)
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	a.CreatedAt = Now()
	return nil
}

// DeleteAttachment removes one.
func (s *Store) DeleteAttachment(ctx context.Context, uid, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM attachments WHERE id = ? AND user_id = ?`, id, uid)
	return affected(res, err)
}
