package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

// Image is one row of hm_images: a tree image as drawn (a PNG), found by the hash of its bytes. A card's record
// and the timeline's events refer to it by that id, so an image drawn once is kept once.
type Image struct {
	ID            string
	Theme         string
	PNG           []byte
	Width, Height int
	Created       time.Time
}

// ImageID is the id of a PNG: the hex of its SHA-256.
func ImageID(png []byte) string {
	h := sha256.Sum256(png)
	return hex.EncodeToString(h[:])
}

// PutImage stores the image under the id of its bytes; one already stored stays (its time is renewed), and its id is
// returned either way.
func (d *DB) PutImage(ctx context.Context, p Image) (string, error) {
	if len(p.PNG) == 0 {
		return "", errors.New("db: an image needs its bytes")
	}
	id := ImageID(p.PNG)
	if p.Created.IsZero() {
		p.Created = time.Now()
	}
	// An image stored again keeps its row and gets a new `created_at`: it is about to be referred to again, and the prune
	// (which keeps what is newer than its grace) must not take it
	q := "INSERT INTO hm_images (id, theme, width, height, size, created_at, png) VALUES (?, ?, ?, ?, ?, ?, ?)"
	if d.engine == MySQL {
		q += " ON DUPLICATE KEY UPDATE created_at = VALUES(created_at)"
	} else {
		q += " ON CONFLICT (id) DO UPDATE SET created_at = EXCLUDED.created_at"
	}
	_, err := d.sql.ExecContext(ctx, d.engine.bind(q), id, p.Theme, p.Width, p.Height, len(p.PNG), p.Created.UTC().UnixMicro(), p.PNG)
	return id, err
}

// Image is the stored image; ok is false when there is none.
func (d *DB) Image(ctx context.Context, id string) (Image, bool, error) {
	p := Image{ID: id}
	var at int64
	err := d.sql.QueryRowContext(ctx, d.engine.bind(`SELECT theme, png, width, height, created_at FROM hm_images WHERE id = ?`), id).
		Scan(&p.Theme, &p.PNG, &p.Width, &p.Height, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, false, nil
	}
	if err != nil {
		return Image{}, false, err
	}
	p.Created = time.UnixMicro(at).UTC()
	return p, true, nil
}

// PruneImages deletes the images made before the time that no event shows and that keep (the ids the cards'
// records refer to) doesn't name; it returns how many. An image newer than the time stays: it may be on its way into
// a record.
func (d *DB) PruneImages(ctx context.Context, before time.Time, keep map[string]bool) (deleted int64, err error) {
	rows, err := d.sql.QueryContext(ctx, d.engine.bind(`SELECT id FROM hm_images p WHERE created_at < ?
		AND NOT EXISTS (SELECT 1 FROM hm_alert_events e WHERE e.image_id = p.id)`), before.UTC().UnixMicro())
	if err != nil {
		return 0, err
	}
	var gone []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		if !keep[id] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	for len(gone) > 0 {
		n := min(len(gone), pruneChunk)
		if _, err := d.sql.ExecContext(ctx, d.engine.bind("DELETE FROM hm_images WHERE id IN ("+marks(n)+")"), anys(gone[:n])...); err != nil {
			return 0, err
		}
		gone = gone[n:]
		deleted += int64(n)
	}
	if deleted > 0 {
		d.reclaim(ctx)
	}
	return deleted, nil
}
