// Package graphfake is a fake Microsoft Graph for local testing and the tests: it answers the group members read of
// pkg/engine/directory with the groups a test set, pages included, and can throttle or refuse. fakechat serves it
// under /graph/ (the plugin reads it as http://fakechat:9199/graph/v1.0 while the fake chat channel is on).
//
// Control (any path prefix): PUT /_fake/graph/groups with {"<group id>": [{"id","mail","userPrincipalName"}]} sets the
// groups (GET reads them); POST /_fake/graph/mode with {"pageSize": n, "throttle": n, "status": 403} pages the members n
// at a time, answers the next n requests with 429 and Retry-After: 0, or answers every request with that status.
package graphfake

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Member is a user as Graph answers it.
type Member struct {
	ID    string `json:"id"`
	Mail  string `json:"mail"`
	Login string `json:"userPrincipalName"`
}

// Fake is the fake Graph.
type Fake struct {
	mu       sync.Mutex
	groups   map[string][]Member
	pageSize int
	throttle int
	status   int
	// users are the tenant's users, read through /users?$filter=… ; usersStatus refuses that read with a status
	users       []Member
	usersStatus int
	// laterStatus refuses the pages after the first of a group's members with a status
	laterStatus int
	// Requests counts the reads answered (any status), for the tests
	Requests int
}

// New is an empty fake.
func New() *Fake { return &Fake{groups: map[string][]Member{}} }

// Set replaces the groups (by group ID), for the tests; the control call does the same over HTTP.
func (f *Fake) Set(groups map[string][]Member) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.groups = groups
	return nil
}

// SetMode is the control call's mode: members paged pageSize at a time (0: one page), the next throttle requests
// answered 429, every request answered status (0: normally).
func (f *Fake) SetMode(pageSize, throttle, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pageSize, f.throttle, f.status = pageSize, throttle, status
}

// SetLaterPagesStatus answers the members' pages after the first with status (0: normally).
func (f *Fake) SetLaterPagesStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.laterStatus = status
}

// SetUsers replaces the tenant's users (what /users answers), for the tests; usersStatus (0: normally) refuses that read,
// as a missing User.Read.All does.
func (f *Fake) SetUsers(users []Member, usersStatus int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.users, f.usersStatus = users, usersStatus
}

// ServeHTTP answers Graph's reads and the control calls.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/_fake/graph/groups"):
		f.control(w, r)
	case strings.HasSuffix(p, "/_fake/graph/mode"):
		var m struct {
			PageSize, Throttle, Status, UsersStatus int
		}
		_ = json.NewDecoder(r.Body).Decode(&m)
		f.pageSize, f.throttle, f.status, f.usersStatus = m.PageSize, m.Throttle, m.Status, m.UsersStatus
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(p, "/_fake/graph/users"):
		var u []Member
		if err := json.NewDecoder(r.Body).Decode(&u); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.users = u
		w.WriteHeader(http.StatusNoContent)
	default:
		f.read(w, r)
	}
}

func (f *Fake) control(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(f.groups)
		return
	}
	var g map[string][]Member
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.groups = g
	w.WriteHeader(http.StatusNoContent)
}

func (f *Fake) read(w http.ResponseWriter, r *http.Request) {
	f.Requests++
	if f.throttle > 0 {
		f.throttle--
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "Authorization_RequestDenied", "message": "Insufficient privileges to complete the operation."}})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if strings.HasSuffix(strings.TrimRight(r.URL.Path, "/"), "/users") {
		f.readUsers(w, r)
		return
	}
	if strings.HasSuffix(strings.TrimRight(r.URL.Path, "/"), "/groups") {
		_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]string{}})
		return
	}
	// …/groups/{id}/transitiveMembers/microsoft.graph.user
	parts := strings.Split(r.URL.Path, "/")
	id := ""
	for i, s := range parts {
		if s == "groups" && i+1 < len(parts) {
			id = parts[i+1]
		}
	}
	members, ok := f.groups[id]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "Request_ResourceNotFound", "message": "Resource '" + id + "' does not exist."}})
		return
	}
	skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
	if skip > 0 && f.laterStatus != 0 {
		w.WriteHeader(f.laterStatus)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "InternalServerError", "message": "boom"}})
		return
	}
	end := len(members)
	if f.pageSize > 0 && skip+f.pageSize < end {
		end = skip + f.pageSize
	}
	out := map[string]any{"value": members[min(skip, len(members)):end]}
	if end < len(members) {
		out["@odata.nextLink"] = fmt.Sprintf("http://%s%s?skip=%d", r.Host, r.URL.Path, end)
	}
	_ = json.NewEncoder(w).Encode(out)
}

// quoted is an OData string: a value in single quotes, a quote inside doubled.
var quoted = regexp.MustCompile(`'((?:[^']|'')*)'`)

// readUsers answers GET /users?$filter=mail eq '…' or userPrincipalName eq '…': the users whose mail or sign-in name is
// one of the quoted values, case ignored.
func (f *Fake) readUsers(w http.ResponseWriter, r *http.Request) {
	if f.usersStatus != 0 {
		w.WriteHeader(f.usersStatus)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "Authorization_RequestDenied", "message": "Insufficient privileges to complete the operation."}})
		return
	}
	var want []string
	for _, m := range quoted.FindAllStringSubmatch(r.URL.Query().Get("$filter"), -1) {
		want = append(want, strings.ReplaceAll(m[1], "''", "'"))
	}
	out := []Member{}
	for _, u := range f.users {
		if slices.ContainsFunc(want, func(v string) bool { return strings.EqualFold(v, u.Mail) || strings.EqualFold(v, u.Login) }) {
			out = append(out, u)
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"value": out})
}
