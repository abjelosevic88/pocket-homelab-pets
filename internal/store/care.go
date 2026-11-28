package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Units care can repeat in.
var Units = []string{"day", "week", "month", "year"}

// ValidUnit reports whether u is a repeat unit.
func ValidUnit(u string) bool {
	for _, x := range Units {
		if x == u {
			return true
		}
	}
	return false
}

// AddInterval moves a date on by n units. Months and years keep the day,
// clamped to the end of a shorter month (31 Jan + 1 month = 28/29 Feb).
func AddInterval(date string, n int, unit string) string {
	t, err := ParseDate(date)
	if err != nil || n <= 0 {
		return date
	}
	switch unit {
	case "day":
		t = t.AddDate(0, 0, n)
	case "week":
		t = t.AddDate(0, 0, 7*n)
	case "year":
		t = addMonths(t, 12*n)
	default:
		t = addMonths(t, n)
	}
	return t.Format("2006-01-02")
}

func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// DaysBetween is b - a in whole days.
func DaysBetween(a, b string) int {
	ta, err1 := ParseDate(a)
	tb, err2 := ParseDate(b)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

// Statuses, most urgent first.
const (
	StatusOverdue = "overdue"
	StatusDue     = "due"
	StatusSoon    = "soon"
	StatusOK      = "ok"
	StatusPaused  = "paused"
	StatusDone    = "done"
)

// StatusRank orders statuses by urgency (lower = more urgent).
func StatusRank(s string) int {
	switch s {
	case StatusOverdue:
		return 0
	case StatusDue:
		return 1
	case StatusSoon:
		return 2
	case StatusOK:
		return 3
	case StatusPaused:
		return 4
	}
	return 5
}

// SetStatus fills Status and DaysLeft from the due date and today.
func (j *Care) SetStatus(today string) {
	j.DaysLeft = DaysBetween(today, j.DueOn)
	switch {
	case j.FinishedAt != "":
		j.Status = StatusDone
	case j.Paused:
		j.Status = StatusPaused
	case j.DaysLeft < 0:
		j.Status = StatusOverdue
	case j.DaysLeft == 0:
		j.Status = StatusDue
	case j.DaysLeft <= j.SoonDays:
		j.Status = StatusSoon
	default:
		j.Status = StatusOK
	}
}

const careCols = `j.id, j.user_id, j.pet_id, j.pro_id, j.kind, j.title, j.notes, j.every_n, j.every_unit, j.due_on, j.soon_days, j.est_cost, j.last_done,
	j.done_count, j.paused, j.finished_at, j.notified_level, j.notified_on, j.cal_event_id, j.cal_synced, j.task_id, j.source, j.created_at, j.updated_at,
	h.name, h.species, h.currency, COALESCE(p.name, '')`

const careFrom = ` FROM care j JOIN pets h ON h.id = j.pet_id LEFT JOIN pros p ON p.id = j.pro_id`

func scanCare(row interface{ Scan(...any) error }) (*Care, error) {
	var j Care
	var pro, est, cal, task sql.NullInt64
	if err := row.Scan(&j.ID, &j.UserID, &j.PetID, &pro, &j.Kind, &j.Title, &j.Notes, &j.EveryN, &j.EveryUnit, &j.DueOn, &j.SoonDays, &est, &j.LastDone,
		&j.DoneCount, &j.Paused, &j.FinishedAt, &j.NotifiedLevel, &j.NotifiedOn, &cal, &j.CalSynced, &task, &j.Source, &j.CreatedAt, &j.UpdatedAt,
		&j.PetName, &j.PetSpecies, &j.Currency, &j.ProName); err != nil {
		return nil, err
	}
	j.ProID, j.EstCost, j.CalEventID, j.TaskID = scanID(pro), scanID(est), scanID(cal), scanID(task)
	j.SetStatus(Today())
	return &j, nil
}

// CareFilter narrows the care list.
type CareFilter struct {
	PetID int64
	Kind  string
	Q     string
	All   bool // include finished one-offs
	Until string
	// Shares adds the care of pets shared into these spaces (Core spaces).
	Shares []string
}

// ListCare lists a person's care, soonest first.
func (s *Store) ListCare(ctx context.Context, uid int64, f CareFilter) ([]Care, error) {
	where, args := visible("j", "h", uid, f.Shares)
	q := `SELECT ` + careCols + careFrom + ` WHERE ` + where
	if f.PetID > 0 {
		q += ` AND j.pet_id = ?`
		args = append(args, f.PetID)
	}
	if f.Kind != "" {
		q += ` AND j.kind = ?`
		args = append(args, f.Kind)
	}
	if !f.All {
		q += ` AND j.finished_at = ''`
	}
	if f.Until != "" {
		q += ` AND j.due_on <= ? AND j.paused = 0`
		args = append(args, f.Until)
	}
	if f.Q != "" {
		like := "%" + strings.ToLower(f.Q) + "%"
		q += ` AND (lower(j.title) LIKE ? OR lower(j.notes) LIKE ? OR lower(h.name) LIKE ?)`
		args = append(args, like, like, like)
	}
	q += ` ORDER BY j.finished_at <> '', j.paused, j.due_on, j.id`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Care{}
	for rows.Next() {
		j, err := scanCare(rows)
		if err != nil {
			return nil, err
		}
		j.Mine = j.UserID == uid
		out = append(out, *j)
	}
	return out, rows.Err()
}

// ActiveCare lists a person's open care (the daily check).
func (s *Store) ActiveCare(ctx context.Context, uid int64) ([]Care, error) {
	return s.ListCare(ctx, uid, CareFilter{})
}

// GetCare reads one piece of the person's own care.
func (s *Store) GetCare(ctx context.Context, uid, id int64) (*Care, error) {
	j, err := scanCare(s.DB.QueryRowContext(ctx, `SELECT `+careCols+careFrom+` WHERE j.id = ? AND j.user_id = ?`, id, uid))
	if j != nil {
		j.Mine = true
	}
	return j, notFound(err)
}

// GetCareAny reads care whoever owns it, for the sharing check.
func (s *Store) GetCareAny(ctx context.Context, id int64) (*Care, error) {
	j, err := scanCare(s.DB.QueryRowContext(ctx, `SELECT `+careCols+careFrom+` WHERE j.id = ?`, id))
	return j, notFound(err)
}

func (s *Store) careRefs(ctx context.Context, uid int64, j *Care) error {
	if err := s.OwnsPet(ctx, uid, j.PetID); err != nil {
		return err
	}
	return s.owns(ctx, "pros", uid, j.ProID)
}

// CreateCare adds care.
func (s *Store) CreateCare(ctx context.Context, uid int64, j *Care) error {
	if err := s.careRefs(ctx, uid, j); err != nil {
		return err
	}
	if j.Source == "" {
		j.Source = "web"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO care (user_id, pet_id, pro_id, kind, title, notes, every_n, every_unit, due_on, soon_days, est_cost, last_done, done_count, paused, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, uid, j.PetID, nullID(j.ProID), j.Kind, j.Title, j.Notes, j.EveryN, j.EveryUnit, j.DueOn,
		j.SoonDays, nullID(j.EstCost), j.LastDone, j.DoneCount, boolInt(j.Paused), j.Source)
	if err != nil {
		return err
	}
	j.ID, _ = res.LastInsertId()
	return nil
}

// UpdateCare saves care's own fields (not what Done/Calendar/Tasks keep).
func (s *Store) UpdateCare(ctx context.Context, uid int64, j *Care) error {
	if err := s.careRefs(ctx, uid, j); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE care SET pet_id = ?, pro_id = ?, kind = ?, title = ?, notes = ?, every_n = ?, every_unit = ?, due_on = ?, soon_days = ?,
		est_cost = ?, paused = ?, finished_at = ?, last_done = ?, done_count = ?, notified_level = CASE WHEN due_on <> ? THEN '' ELSE notified_level END, updated_at = ?
		WHERE id = ? AND user_id = ?`, j.PetID, nullID(j.ProID), j.Kind, j.Title, j.Notes, j.EveryN, j.EveryUnit, j.DueOn, j.SoonDays,
		nullID(j.EstCost), boolInt(j.Paused), j.FinishedAt, j.LastDone, j.DoneCount, j.DueOn, Now(), j.ID, uid)
	return affected(res, err)
}

// DeleteCare removes care; what was logged for it stays.
func (s *Store) DeleteCare(ctx context.Context, uid, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM care WHERE id = ? AND user_id = ?`, id, uid)
	return affected(res, err)
}

// SetCareNotified remembers the last push for care.
func (s *Store) SetCareNotified(ctx context.Context, uid, id int64, level, on string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE care SET notified_level = ?, notified_on = ? WHERE id = ? AND user_id = ?`, level, on, id, uid)
	return err
}

// SetCareCalendar remembers the care's calendar event and what it shows.
func (s *Store) SetCareCalendar(ctx context.Context, uid, id int64, event *int64, synced string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE care SET cal_event_id = ?, cal_synced = ? WHERE id = ? AND user_id = ?`, nullID(event), synced, id, uid)
	return err
}

// SetCareTask remembers the task made for care in Pocket Tasks.
func (s *Store) SetCareTask(ctx context.Context, uid, id int64, task *int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE care SET task_id = ? WHERE id = ? AND user_id = ?`, nullID(task), id, uid)
	return err
}

// CompleteCare marks care done on a date: recurring care moves to its next
// due date (counted from the day it was done), a one-off is finished. The
// log entry, if any, is written in the same transaction.
func (s *Store) CompleteCare(ctx context.Context, uid int64, j *Care, date string, rec *Record) error {
	// one connection: check before the transaction holds it
	if rec != nil {
		if err := s.recordRefs(ctx, uid, rec); err != nil {
			return err
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if rec != nil {
		if err := s.insertRecord(ctx, tx, uid, rec); err != nil {
			return err
		}
	}
	j.LastDone, j.DoneCount = date, j.DoneCount+1
	if j.Recurring() {
		j.DueOn = AddInterval(date, j.EveryN, j.EveryUnit)
	} else {
		j.FinishedAt = Now()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE care SET last_done = ?, done_count = ?, due_on = ?, finished_at = ?, notified_level = '', cal_synced = '', updated_at = ? WHERE id = ? AND user_id = ?`,
		j.LastDone, j.DoneCount, j.DueOn, j.FinishedAt, Now(), j.ID, uid); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	j.SetStatus(Today())
	return nil
}

// ---------- the health log ----------

const recordCols = `r.id, r.user_id, r.pet_id, r.care_id, r.pro_id, r.date, r.kind, r.title, r.notes, r.valid_until, r.cost, r.currency, r.money_tx_id, r.money_user_id,
	r.source, r.external_id, r.created_at, r.updated_at, r.by_user_id, COALESCE(NULLIF(bu.name, ''), bu.email, ''), h.name, h.species, COALESCE(p.name, ''), COALESCE(j.title, '')`

const recordFrom = ` FROM records r JOIN pets h ON h.id = r.pet_id LEFT JOIN pros p ON p.id = r.pro_id LEFT JOIN care j ON j.id = r.care_id
	LEFT JOIN users bu ON bu.id = COALESCE(r.by_user_id, r.user_id)`

func scanRecord(row interface{ Scan(...any) error }) (*Record, error) {
	var r Record
	var care, pro, tx, txu, by sql.NullInt64
	if err := row.Scan(&r.ID, &r.UserID, &r.PetID, &care, &pro, &r.Date, &r.Kind, &r.Title, &r.Notes, &r.ValidUntil, &r.Cost, &r.Currency, &tx, &txu,
		&r.Source, &r.ExternalID, &r.CreatedAt, &r.UpdatedAt, &by, &r.ByName, &r.PetName, &r.PetSpecies, &r.ProName, &r.CareTitle); err != nil {
		return nil, err
	}
	r.CareID, r.ProID, r.MoneyTxID, r.MoneyUserID, r.ByUserID = scanID(care), scanID(pro), scanID(tx), scanID(txu), scanID(by)
	return &r, nil
}

// RecordFilter narrows the log.
type RecordFilter struct {
	PetID  int64
	ProID  int64
	CareID int64
	Kind   string
	From   string
	To     string
	Q      string
	Limit  int
	Offset int
	// Shares adds the log of pets shared into these spaces (Core spaces).
	Shares []string
}

// ListRecords lists the log, newest first, with the total count.
func (s *Store) ListRecords(ctx context.Context, uid int64, f RecordFilter) ([]Record, int, error) {
	vis, args := visible("r", "h", uid, f.Shares)
	where := ` WHERE ` + vis
	add := func(cond string, v any) { where += cond; args = append(args, v) }
	if f.PetID > 0 {
		add(` AND r.pet_id = ?`, f.PetID)
	}
	if f.ProID > 0 {
		add(` AND r.pro_id = ?`, f.ProID)
	}
	if f.CareID > 0 {
		add(` AND r.care_id = ?`, f.CareID)
	}
	if f.Kind != "" {
		add(` AND r.kind = ?`, f.Kind)
	}
	if f.From != "" {
		add(` AND r.date >= ?`, f.From)
	}
	if f.To != "" {
		add(` AND r.date <= ?`, f.To)
	}
	if f.Q != "" {
		like := "%" + strings.ToLower(f.Q) + "%"
		where += ` AND (lower(r.title) LIKE ? OR lower(r.notes) LIKE ? OR lower(h.name) LIKE ? OR lower(COALESCE(p.name, '')) LIKE ?)`
		args = append(args, like, like, like, like)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(1)`+recordFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT ` + recordCols + recordFrom + where + ` ORDER BY r.date DESC, r.id DESC`
	if f.Limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, f.Limit, f.Offset)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		r.Mine = r.UserID == uid
		out = append(out, *r)
	}
	return out, total, rows.Err()
}

// GetRecord reads one log entry kept under the person (the pet's owner).
func (s *Store) GetRecord(ctx context.Context, uid, id int64) (*Record, error) {
	r, err := scanRecord(s.DB.QueryRowContext(ctx, `SELECT `+recordCols+recordFrom+` WHERE r.id = ? AND r.user_id = ?`, id, uid))
	if r != nil {
		r.Mine = true
	}
	return r, notFound(err)
}

// GetRecordAny reads a log entry whoever owns the pet, for the sharing check.
func (s *Store) GetRecordAny(ctx context.Context, id int64) (*Record, error) {
	r, err := scanRecord(s.DB.QueryRowContext(ctx, `SELECT `+recordCols+recordFrom+` WHERE r.id = ?`, id))
	return r, notFound(err)
}

// RecordByExternalID finds an imported entry the person wrote: on their own
// pet, or on a pet shared with them.
func (s *Store) RecordByExternalID(ctx context.Context, uid int64, ext string) (*Record, error) {
	r, err := scanRecord(s.DB.QueryRowContext(ctx, `SELECT `+recordCols+recordFrom+` WHERE r.external_id = ?
		AND ((r.user_id = ? AND (r.by_user_id IS NULL OR r.by_user_id = ?)) OR r.by_user_id = ?) ORDER BY r.id LIMIT 1`, ext, uid, uid, uid))
	if r != nil {
		r.Mine = r.UserID == uid
	}
	return r, notFound(err)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (s *Store) recordRefs(ctx context.Context, uid int64, r *Record) error {
	if err := s.OwnsPet(ctx, uid, r.PetID); err != nil {
		return err
	}
	if err := s.owns(ctx, "care", uid, r.CareID); err != nil {
		return err
	}
	return s.owns(ctx, "pros", uid, r.ProID)
}

// insertRecord writes a checked entry (recordRefs first).
func (s *Store) insertRecord(ctx context.Context, x execer, uid int64, r *Record) error {
	if r.Source == "" {
		r.Source = "web"
	}
	res, err := x.ExecContext(ctx, `INSERT INTO records (user_id, pet_id, care_id, pro_id, date, kind, title, notes, valid_until, cost, currency, source, external_id, by_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, uid, r.PetID, nullID(r.CareID), nullID(r.ProID), r.Date, r.Kind, r.Title, r.Notes, r.ValidUntil,
		r.Cost, r.Currency, r.Source, r.ExternalID, nullID(r.ByUserID))
	if err != nil {
		return conflict(err)
	}
	r.ID, _ = res.LastInsertId()
	return nil
}

// CreateRecord adds a log entry.
func (s *Store) CreateRecord(ctx context.Context, uid int64, r *Record) error {
	if err := s.recordRefs(ctx, uid, r); err != nil {
		return err
	}
	return s.insertRecord(ctx, s.DB, uid, r)
}

// UpdateRecord saves a log entry.
func (s *Store) UpdateRecord(ctx context.Context, uid int64, r *Record) error {
	if err := s.recordRefs(ctx, uid, r); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE records SET pet_id = ?, care_id = ?, pro_id = ?, date = ?, kind = ?, title = ?, notes = ?, valid_until = ?, cost = ?, currency = ?,
		updated_at = ? WHERE id = ? AND user_id = ?`, r.PetID, nullID(r.CareID), nullID(r.ProID), r.Date, r.Kind, r.Title, r.Notes, r.ValidUntil, r.Cost, r.Currency, Now(), r.ID, uid)
	return affected(res, err)
}

// SetRecordMoney remembers (or forgets, with nil) the Pocket Money booking.
// uid is the pet's owner (whose row it is), payer the person in whose Pocket
// Money the cost was booked.
func (s *Store) SetRecordMoney(ctx context.Context, uid, id int64, tx *int64, payer int64) error {
	var who any
	if tx != nil {
		who = payer
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE records SET money_tx_id = ?, money_user_id = ? WHERE id = ? AND user_id = ?`, nullID(tx), who, id, uid)
	return err
}

// DeleteRecord removes a log entry and what was kept with it.
func (s *Store) DeleteRecord(ctx context.Context, uid, id int64) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM attachments WHERE user_id = ? AND owner_kind = 'record' AND owner_id = ?`, uid, id); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM records WHERE id = ? AND user_id = ?`, id, uid)
	return affected(res, err)
}

// SpendRow is the money spent in one bucket.
type SpendRow struct {
	Key      string `json:"key"`
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	Count    int    `json:"count"`
}

// Spending sums the log by month, kind or pet between two dates.
// by is "month" | "kind" | "year" | "pet"; never user input in SQL.
// shares adds the pets shared into those spaces (Core spaces).
func (s *Store) Spending(ctx context.Context, uid int64, shares []string, petID int64, by, from, to string) ([]SpendRow, error) {
	key := map[string]string{"month": "substr(r.date, 1, 7)", "year": "substr(r.date, 1, 4)", "kind": "r.kind", "pet": "h.name"}[by]
	if key == "" {
		key = "substr(r.date, 1, 7)"
	}
	vis, args := visible("r", "h", uid, shares)
	q := `SELECT ` + key + `, r.currency, COALESCE(SUM(r.cost), 0), COUNT(1) FROM records r JOIN pets h ON h.id = r.pet_id
		WHERE ` + vis + ` AND r.date >= ? AND r.date <= ? AND r.cost > 0`
	args = append(args, from, to)
	if petID > 0 {
		q += ` AND r.pet_id = ?`
		args = append(args, petID)
	}
	rows, err := s.DB.QueryContext(ctx, q+` GROUP BY 1, 2 ORDER BY 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SpendRow{}
	for rows.Next() {
		var r SpendRow
		if err := rows.Scan(&r.Key, &r.Currency, &r.Total, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
