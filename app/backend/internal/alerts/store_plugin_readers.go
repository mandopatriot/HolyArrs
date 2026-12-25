package alerts

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// readerRow is a reader as stored.
type readerRow struct {
	id, userID int64 // userID is 0 for an address without an account
	address    string
	on         bool
	leftAt     *time.Time
}

func readerRows(ctx context.Context, q database.Lister) ([]readerRow, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, coalesce(user_id, 0), address, active, coalesce(left_at, '') FROM plugin_readers ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []readerRow
	for rows.Next() {
		var x readerRow
		var left string
		if err := rows.Scan(&x.id, &x.userID, &x.address, &x.on, &left); err != nil {
			return nil, err
		}
		if at, err := time.Parse(database.TimeLayout, left); err == nil {
			x.leftAt = &at
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// setPersonReader is the owner's switch for a person. It counts more than
// theirs: once it is off, they can't come back by themselves.
func setPersonReader(tx *sql.Tx, userID int64, on bool) error {
	_, err := tx.Exec(`INSERT INTO plugin_readers (user_id, active) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET active = excluded.active, left_at = NULL`, userID, on)
	return err
}

func addReader(tx *sql.Tx, address string) error {
	_, err := tx.Exec("INSERT INTO plugin_readers (address) VALUES (?)", address)
	return err
}

// setReader is the owner's switch for an address without an account.
func setReader(tx *sql.Tx, id int64, on bool) (found bool, err error) {
	return changed(tx.Exec("UPDATE plugin_readers SET active = ?, left_at = NULL WHERE id = ? AND user_id IS NULL", on, id))
}

func deleteReader(tx *sql.Tx, id int64) (found bool, err error) {
	return changed(tx.Exec("DELETE FROM plugin_readers WHERE id = ? AND user_id IS NULL", id))
}

func changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// MyPluginEmail says whether a person gets emails from plugins. It is nil
// while the owner has it off for them: only the owner can turn it on then.
func MyPluginEmail(ctx context.Context, q database.Querier, userID int64) (*bool, error) {
	var on, left bool
	err := q.QueryRowContext(ctx, "SELECT active, left_at IS NOT NULL FROM plugin_readers WHERE user_id = ?", userID).Scan(&on, &left)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !on && !left {
		return nil, nil
	}
	return &on, err
}

// SaveMyPluginEmail is a person's own switch. They can leave, and come back
// after they left. It counts for their own line only: nobody checks that the
// email they typed is theirs.
func SaveMyPluginEmail(tx *sql.Tx, userID int64, on bool, now time.Time) error {
	if on {
		_, err := tx.Exec("UPDATE plugin_readers SET active = 1, left_at = NULL WHERE user_id = ? AND left_at IS NOT NULL", userID)
		return err
	}
	_, err := tx.Exec("UPDATE plugin_readers SET active = 0, left_at = ? WHERE active = 1 AND user_id = ?", database.FormatTime(now), userID)
	return err
}

// readerWho is what a row stands for: a person, or an address without one.
func readerWho(ctx context.Context, q *sql.DB, id int64) (userID int64, address string, err error) {
	err = q.QueryRowContext(ctx, "SELECT coalesce(user_id, 0), address FROM plugin_readers WHERE id = ?", id).Scan(&userID, &address)
	return userID, address, err
}

// leaveReader switches one reader off as if they did it in My account.
func leaveReader(tx *sql.Tx, id int64, now time.Time) (left bool, err error) {
	return changed(tx.Exec("UPDATE plugin_readers SET active = 0, left_at = ? WHERE id = ? AND active = 1", database.FormatTime(now), id))
}
