package db

import (
	"context"
	"time"
)

// InboxRow is one row of hm_notify_inbox: an alert notification a replica without the plugin's state received, as it
// came (the body is Grafana's webhook JSON), with the address the cards link to.
type InboxRow struct {
	ID          int64
	ReceivedAt  time.Time
	ExternalURL string
	Body        string
}

// AddInbox stores the notification.
func (d *DB) AddInbox(ctx context.Context, r InboxRow) error {
	_, err := d.sql.ExecContext(ctx, d.engine.bind(`INSERT INTO hm_notify_inbox (received_at, external_url, body) VALUES (?, ?, ?)`),
		r.ReceivedAt.UTC().UnixMicro(), r.ExternalURL, r.Body)
	return err
}

// Inbox is up to limit rows, oldest first.
func (d *DB) Inbox(ctx context.Context, limit int) ([]InboxRow, error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT id, received_at, external_url, body FROM hm_notify_inbox ORDER BY id LIMIT ?`), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InboxRow
	for rows.Next() {
		var r InboxRow
		var at int64
		if err := rows.Scan(&r.ID, &at, &r.ExternalURL, &r.Body); err != nil {
			return nil, err
		}
		r.ReceivedAt = time.UnixMicro(at).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteInbox removes the row once its notification is handled.
func (d *DB) DeleteInbox(ctx context.Context, id int64) error {
	_, err := d.sql.ExecContext(ctx, d.engine.bind(`DELETE FROM hm_notify_inbox WHERE id = ?`), id)
	return err
}
