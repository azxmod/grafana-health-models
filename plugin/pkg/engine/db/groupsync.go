package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// GroupSync is the last result of a team's sync from its Entra ID group (hm_group_sync): when it ran, the group, what
// it did and why it did nothing. Kept are the logins of the team admins that were left in the team although they are not
// in the group.
type GroupSync struct {
	At          time.Time `json:"-"`
	Group       string    `json:"group"`
	Added       int       `json:"added"`
	Removed     int       `json:"removed"`
	NotSignedIn int       `json:"notSignedIn"`
	Kept        []string  `json:"kept,omitempty"`
	Err         string    `json:"error,omitempty"`
	Warn        string    `json:"warn,omitempty"`
}

// PutGroupSync stores the team's result, replacing the one before.
func (d *DB) PutGroupSync(ctx context.Context, team string, r GroupSync) error {
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	at := r.At.UTC().UnixMicro()
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, d.engine.bind(`UPDATE hm_group_sync SET synced_at = ?, body = ? WHERE team_id = ?`), at, string(body), team)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.ExecContext(ctx, d.engine.insertIgnore("hm_group_sync", "team_id", "synced_at", "body"), team, at, string(body)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GroupSyncOf is the team's stored result; ok is false when there is none.
func (d *DB) GroupSyncOf(ctx context.Context, team string) (GroupSync, bool, error) {
	var at int64
	var body string
	err := d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT synced_at, body FROM hm_group_sync WHERE team_id = ?`), team).Scan(&at, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return GroupSync{}, false, nil
	}
	if err != nil {
		return GroupSync{}, false, err
	}
	var r GroupSync
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		return GroupSync{}, false, err
	}
	r.At = time.UnixMicro(at).UTC()
	return r, true, nil
}

// KeepGroupSyncs deletes the results of the teams that are not in keep (a team that no longer names a group).
func (d *DB) KeepGroupSyncs(ctx context.Context, keep []string) error {
	rows, err := d.sql.QueryContext(ctx, `SELECT team_id FROM hm_group_sync`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		if !slices.Contains(keep, id) {
			gone = append(gone, id)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(gone) == 0 {
		return nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(gone)), ", ")
	args := make([]any, len(gone))
	for i, id := range gone {
		args[i] = id
	}
	_, err = d.sql.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_group_sync WHERE team_id IN (`+marks+`)`), args...)
	return err
}
