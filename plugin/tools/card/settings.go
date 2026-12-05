package main

// Where card posts: the local (or worktree) Grafana, or with -azure the Grafana in Azure, and which model it names.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// localModel is the custom demo model (stack/models/custom/online-shop.yaml): the test model's shape, no Azure
	localModel = "custom/online-shop"
	// azureModel is the test model in Azure (stack/models/azure/), looked up by name in the Grafana's model list
	azureModel = "example-shop"
	// azureExample is the Terraform root of the Grafana in Azure (AZURE_TF_DIR overrides it)
	azureExample = "examples/azure-container-apps"
)

// repoRoot is the nearest directory above the working directory with a plugin/ and a stack/models/custom/.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isDir(filepath.Join(dir, "plugin")) && isDir(filepath.Join(dir, "stack")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run this inside the repository (no plugin/ and stack/models/custom/ above the working directory)")
		}
		dir = parent
	}
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// envFile parses KEY=value lines of a .env file: comments and blank lines skipped, quotes around values removed.
// A missing file is no values.
func envFile(path string) map[string]string {
	vals := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return vals
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(strings.TrimSpace(k), "#") {
			continue
		}
		vals[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
	}
	return vals
}

// value is the environment variable key, else the repository's .env, else "".
func value(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	root, err := repoRoot()
	if err != nil {
		return ""
	}
	return envFile(filepath.Join(root, ".env"))[key]
}

func basicAuth(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// localGrafana is the local (or worktree) Grafana and its admin/admin header: GRAFANA_URL, else localhost on
// GRAFANA_PORT (a worktree's .env), else :3000.
func localGrafana() (url, auth string) {
	url = value("GRAFANA_URL")
	if url == "" {
		port := value("GRAFANA_PORT")
		if port == "" {
			port = "3000"
		}
		url = "http://localhost:" + port
	}
	return strings.TrimRight(url, "/"), basicAuth("admin", "admin")
}

// azureGrafana is the Grafana in Azure and its admin header: AZURE_GRAFANA_URL and AZURE_GRAFANA_PASSWORD, else
// `terraform output` of the example (AZURE_TF_DIR, else azureExample).
func azureGrafana() (url, auth string, err error) {
	url, password := os.Getenv("AZURE_GRAFANA_URL"), os.Getenv("AZURE_GRAFANA_PASSWORD")
	if url == "" {
		if url, err = terraformOutput("url"); err != nil {
			return "", "", err
		}
	}
	if password == "" {
		if password, err = terraformOutput("admin_password"); err != nil {
			return "", "", err
		}
	}
	return strings.TrimRight(url, "/"), basicAuth("admin", password), nil
}

// terraformOutput is `terraform output -raw name` in the Azure example.
func terraformOutput(name string) (string, error) {
	dir := os.Getenv("AZURE_TF_DIR")
	if dir == "" {
		root, err := repoRoot()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(root, azureExample)
	}
	out, err := exec.Command("terraform", "-chdir="+dir, "output", "-raw", name).Output()
	v := strings.TrimSpace(string(out))
	if err != nil || v == "" {
		return "", fmt.Errorf("terraform output %s in %s gave nothing (initialize and apply it first, or set AZURE_GRAFANA_URL and AZURE_GRAFANA_PASSWORD): %v", name, dir, err)
	}
	return v, nil
}

// modelID is the ID of the model called name in the Grafana's model list (the datasource's modelList query).
func modelID(client *http.Client, url, auth, name string) (string, error) {
	body := `{"queries":[{"refId":"A","datasource":{"uid":"azxmod-healthmodels-datasource"},"queryType":"modelList"}],"from":"now-1h","to":"now"}`
	req, _ := http.NewRequest(http.MethodPost, url+"/api/ds/query", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", auth)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("the model list: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var r struct {
		Results map[string]struct {
			Frames []struct {
				Schema struct {
					Fields []struct {
						Name string `json:"name"`
					} `json:"fields"`
				} `json:"schema"`
				Data struct {
					Values [][]json.RawMessage `json:"values"`
				} `json:"data"`
			} `json:"frames"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &r); err != nil || resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the model list: HTTP %d: %.200s", resp.StatusCode, b)
	}
	for _, f := range r.Results["A"].Frames {
		// The model's own name is the name column; text is the picker's label ("<name> · in <model>" when nested)
		col := map[string]int{}
		for i, fl := range f.Schema.Fields {
			col[fl.Name] = i
		}
		n, okN := col["name"]
		v, okV := col["value"]
		if !okN || !okV || n >= len(f.Data.Values) || v >= len(f.Data.Values) {
			continue
		}
		for i, raw := range f.Data.Values[n] {
			var text, id string
			// Only the name and the value are strings: usedBy and main are numbers and booleans
			if json.Unmarshal(raw, &text) == nil && strings.EqualFold(text, name) && i < len(f.Data.Values[v]) &&
				json.Unmarshal(f.Data.Values[v][i], &id) == nil {
				return id, nil
			}
		}
	}
	return "", fmt.Errorf("no model %q in that Grafana's model list", name)
}
