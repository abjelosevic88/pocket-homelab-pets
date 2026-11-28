package store

import (
	"context"
	"database/sql"
	"math"
)

// ListWeights lists a pet's weighings, newest first (limit 0 = all), each
// with the change since the one before.
func (s *Store) ListWeights(ctx context.Context, uid, petID int64, limit int) ([]Weight, error) {
	return s.ListWeightsFor(ctx, uid, nil, petID, limit)
}

// ListWeightsFor is ListWeights plus the pets shared into shares.
func (s *Store) ListWeightsFor(ctx context.Context, uid int64, shares []string, petID int64, limit int) ([]Weight, error) {
	where, args := visible("w", "p", uid, shares)
	q := `SELECT w.id, w.user_id, w.pet_id, w.weighed_on, w.kg, w.note, w.source, w.created_at, p.name, w.by_user_id, COALESCE(NULLIF(bu.name, ''), bu.email, '')
		FROM weights w JOIN pets p ON p.id = w.pet_id LEFT JOIN users bu ON bu.id = COALESCE(w.by_user_id, w.user_id) WHERE ` + where
	if petID > 0 {
		q += ` AND w.pet_id = ?`
		args = append(args, petID)
	}
	q += ` ORDER BY w.weighed_on DESC, w.id DESC`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []Weight{}
	for rows.Next() {
		var w Weight
		var by sql.NullInt64
		if err := rows.Scan(&w.ID, &w.UserID, &w.PetID, &w.WeighedOn, &w.Kg, &w.Note, &w.Source, &w.CreatedAt, &w.PetName, &by, &w.ByName); err != nil {
			return nil, err
		}
		w.ByUserID, w.Mine = scanID(by), w.UserID == uid
		all = append(all, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// the change to the weighing before, per pet
	next := map[int64]int{} // pet -> index of the newer weighing still waiting for its predecessor
	for i := range all {
		if j, ok := next[all[i].PetID]; ok {
			d := math.Round((all[j].Kg-all[i].Kg)*1000) / 1000
			all[j].Change = &d
		}
		next[all[i].PetID] = i
	}
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// GetWeight reads one weighing kept under the person (the pet's owner).
func (s *Store) GetWeight(ctx context.Context, uid, id int64) (*Weight, error) {
	w, err := s.GetWeightAny(ctx, id)
	if err != nil || w.UserID != uid {
		return nil, ErrNotFound
	}
	w.Mine = true
	return w, nil
}

// GetWeightAny reads a weighing whoever owns the pet, for the sharing check.
func (s *Store) GetWeightAny(ctx context.Context, id int64) (*Weight, error) {
	var w Weight
	var by sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT id, user_id, pet_id, weighed_on, kg, note, source, created_at, by_user_id FROM weights WHERE id = ?`, id).
		Scan(&w.ID, &w.UserID, &w.PetID, &w.WeighedOn, &w.Kg, &w.Note, &w.Source, &w.CreatedAt, &by)
	if err != nil {
		return nil, notFound(err)
	}
	w.ByUserID = scanID(by)
	return &w, nil
}

// CreateWeight adds a weighing for one of the person's pets.
func (s *Store) CreateWeight(ctx context.Context, uid int64, w *Weight) error {
	if err := s.OwnsPet(ctx, uid, w.PetID); err != nil {
		return err
	}
	if w.Source == "" {
		w.Source = "web"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO weights (user_id, pet_id, weighed_on, kg, note, source, by_user_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uid, w.PetID, w.WeighedOn, w.Kg, w.Note, w.Source, nullID(w.ByUserID))
	if err != nil {
		return err
	}
	w.ID, _ = res.LastInsertId()
	w.UserID = uid
	return nil
}

// UpdateWeight saves a weighing.
func (s *Store) UpdateWeight(ctx context.Context, uid int64, w *Weight) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE weights SET weighed_on = ?, kg = ?, note = ? WHERE id = ? AND user_id = ?`, w.WeighedOn, w.Kg, w.Note, w.ID, uid)
	return affected(res, err)
}

// DeleteWeight removes a weighing.
func (s *Store) DeleteWeight(ctx context.Context, uid, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM weights WHERE id = ? AND user_id = ?`, id, uid)
	return affected(res, err)
}
