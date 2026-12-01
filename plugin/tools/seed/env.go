package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The addresses come from the flags, else the environment, else the checkout's .env (a worktree's own ports).

func basicAuth(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

func writeJSON(w io.Writer, v any) {
	b, _ := json.Marshal(v)
	fmt.Fprintln(w, string(b))
}

// value is the environment variable key, else the .env of the nearest directory above the working directory that has a
// plugin/ and a stack/, else "".
func value(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	dir, err := os.Getwd()
	for err == nil {
		if isDir(filepath.Join(dir, "plugin")) && isDir(filepath.Join(dir, "stack")) {
			b, _ := os.ReadFile(filepath.Join(dir, ".env"))
			for _, line := range strings.Split(string(b), "\n") {
				if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == key {
					return strings.Trim(strings.TrimSpace(v), `"`)
				}
			}
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func grafanaURL(flagValue string) string {
	if flagValue != "" {
		return strings.TrimRight(flagValue, "/")
	}
	if u := value("GRAFANA_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	if p := value("GRAFANA_PORT"); p != "" {
		return "http://localhost:" + p
	}
	return "http://localhost:3000"
}

func demoURL(flagValue string) string {
	if flagValue != "" {
		return strings.TrimRight(flagValue, "/")
	}
	if p := value("CUSTOM_DEMO_PORT"); p != "" {
		return "http://localhost:" + p
	}
	return "http://localhost:9188"
}
