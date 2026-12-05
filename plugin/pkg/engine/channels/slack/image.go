package slack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// The card's image: uploaded once per picture and shared by the messages that show it; a file no message shows any more
// (a card redrawn with another image) is deleted. The memory is the channel's only: after a restart a replaced file of an
// earlier run stays in Slack.

// maxTracked bounds the memory of messages and files; past it the memory starts again (a file may stay in Slack).
const (
	maxFiles   = 256
	maxTracked = 4096
)

// imageFile uploads the notice's embedded image unless it is already in Slack: the PNG of the light theme, else the dark
// one. key is the picture's hash and file its Slack file; both "" without an image to embed.
func (c *Channel) imageFile(ctx context.Context, n card.Notice) (key, file string, err error) {
	png := n.Image.LightPNG
	if png == "" {
		png = n.Image.DarkPNG
	}
	if !n.EmbedImages || png == "" {
		return "", "", nil
	}
	sum := sha256.Sum256([]byte(png))
	key = hex.EncodeToString(sum[:8])
	c.mu.Lock()
	id, ok := c.files[key]
	c.mu.Unlock()
	if ok {
		return key, id, nil
	}
	if id, err = c.Client.upload(ctx, "health-graph-"+key+".png", []byte(png)); err != nil {
		return "", "", err
	}
	c.mu.Lock()
	if c.files == nil || len(c.files) >= maxFiles {
		c.files = map[string]string{}
	}
	c.files[key] = id
	c.mu.Unlock()
	return key, id, nil
}

// messageOf is the notice's message with its uploaded image; when the upload failed the card goes without the image and
// says why. file is "" without one, key the picture's hash.
func (c *Channel) messageOf(ctx context.Context, n card.Notice) (msg card.SlackMessage, key, file string) {
	key, file, err := c.imageFile(ctx, n)
	if err != nil {
		return card.SlackMessageOf(withoutImage(n, "Slack didn't take the image ("+short(err)+")"), ""), "", ""
	}
	return card.SlackMessageOf(n, file), key, file
}

// withoutImage is the notice with no image and the reason on the card.
func withoutImage(n card.Notice, why string) card.Notice {
	n.Image.Dark, n.Image.Light = "", ""
	n.Image.Problem = why
	return n
}

// refusedImage is whether Slack refused a message because of the file its image block names.
func refusedImage(err error) bool {
	var ae *apiError
	if !errors.As(err, &ae) {
		return false
	}
	switch ae.code {
	case "invalid_blocks", "invalid_blocks_format", "file_not_found", "file_deleted":
		return true
	}
	return false
}

// forget drops an uploaded file from the memory (Slack refused it), so the next card uploads it again.
func (c *Channel) forget(key string) {
	c.mu.Lock()
	delete(c.files, key)
	c.mu.Unlock()
}

// show records which picture a message shows now (key "": none) and deletes the file it showed before when no other
// message shows it.
func (c *Channel) show(ctx context.Context, message, key string) {
	c.mu.Lock()
	if c.byMessage == nil || len(c.byMessage) >= maxTracked {
		c.byMessage, c.shown = map[string]string{}, map[string]int{}
	}
	old := c.byMessage[message]
	if old == key {
		c.mu.Unlock()
		return
	}
	if key == "" {
		delete(c.byMessage, message)
	} else {
		c.byMessage[message] = key
		c.shown[key]++
	}
	gone := ""
	if old != "" {
		if c.shown[old]--; c.shown[old] <= 0 {
			delete(c.shown, old)
			gone = c.files[old]
			delete(c.files, old)
		}
	}
	c.mu.Unlock()
	if gone != "" {
		if err := c.Client.deleteFile(ctx, gone); err != nil {
			slog.Warn("Deleting the replaced Slack image failed", "error", err)
		}
	}
}
