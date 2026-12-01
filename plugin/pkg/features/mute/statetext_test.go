package mute

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// stateTextOf is every file of the state folder, one after the other.
func stateTextOf(t *testing.T, dir string) string {
	t.Helper()
	var out []byte
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		out = append(out, b...)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
