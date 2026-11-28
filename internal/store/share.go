package store

import "strings"

// visible is the WHERE part for "the person's own rows, plus everything
// under a pet shared into one of the spaces they are in" (Pocket Core
// spaces). row is the alias of the table with user_id, pet the alias of the
// pets table it joins (the same for the pets list). Rows under a pet always
// carry the pet owner's user_id, whoever wrote them. shares are the share
// values the person is in ("household", "space:<n>"), as Core lists them;
// without them only the person's own rows count.
func visible(row, pet string, uid int64, shares []string) (string, []any) {
	ok := make([]string, 0, len(shares))
	args := []any{uid}
	for _, s := range shares {
		if s == "" {
			continue // "" is "only the owner": never a way in
		}
		ok = append(ok, "?")
		args = append(args, s)
	}
	if len(ok) == 0 {
		return row + `.user_id = ?`, args
	}
	return `(` + row + `.user_id = ? OR ` + pet + `.share IN (` + strings.Join(ok, ", ") + `))`, args
}
