// Command mockserver is a small in-memory stand-in for the incident.io API, used to exercise
// team membership grant/revoke end-to-end without a real tenant. Dev use only.
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
)

const (
	membersAttrID = "01MEMBERSATTR"
	token         = "mock-token"
)

type user struct{ ID, Name, Email string }

var (
	mu    sync.Mutex
	users = []user{
		{"U1", "Ada Lovelace", "ada@example.com"},
		{"U2", "Grace Hopper", "grace@example.com"},
		{"U3", "Alan Turing", "alan@example.com"},
	}
	teams = map[string]*team{
		"T-platform": {Name: "Platform", Members: []string{"U1"}},
		"T-sre":      {Name: "SRE", Members: []string{"U2"}},
	}
	log_ []string
)

type team struct {
	Name    string
	Members []string
}

func userByID(id string) user {
	for _, u := range users {
		if u.ID == id {
			return u
		}
	}
	return user{ID: id}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, `{"type":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func sortedIDs() []string {
	ids := make([]string, 0, len(teams))
	for id := range teams {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func entryJSON(id string) map[string]any {
	t := teams[id]
	arr := []map[string]string{}
	for _, m := range t.Members {
		arr = append(arr, map[string]string{"literal": m})
	}
	return map[string]any{
		"catalog_entry": map[string]any{
			"id": id, "name": t.Name, "catalog_type_id": "TYPE-team", "external_id": id,
			"attribute_values": map[string]any{membersAttrID: map[string]any{"array_value": arr}},
		},
		"catalog_type": map[string]any{
			"id": "TYPE-team", "name": "Team", "is_team_type": true,
			"schema": map[string]any{"attributes": []map[string]any{
				{"id": "01NAMEATTR", "name": "name", "type": "Text", "array": false, "mode": ""},
				{"id": membersAttrID, "name": "members", "type": "User", "array": true, "mode": ""},
			}},
		},
	}
}

func main() {
	mux := http.NewServeMux()
	meta := map[string]any{"page_size": 25, "after": ""}

	mux.HandleFunc("GET /v2/users", authed(func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		for _, u := range users {
			out = append(out, map[string]any{"id": u.ID, "name": u.Name, "email": u.Email,
				"base_role": map[string]any{"id": "R1", "name": "Standard", "slug": "user"}})
		}
		writeJSON(w, map[string]any{"users": out, "pagination_meta": meta})
	}))
	mux.HandleFunc("GET /v2/users/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		u := userByID(r.PathValue("id"))
		writeJSON(w, map[string]any{"user": map[string]any{"id": u.ID, "name": u.Name, "email": u.Email,
			"base_role": map[string]any{"id": "R1", "name": "Standard", "slug": "user"}}})
	}))
	mux.HandleFunc("GET /v2/schedules", authed(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"schedules": []any{}, "pagination_meta": meta})
	}))
	mux.HandleFunc("GET /v3/teams", authed(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		out := []map[string]any{}
		for _, id := range sortedIDs() {
			ms := []map[string]string{}
			for _, m := range teams[id].Members {
				u := userByID(m)
				ms = append(ms, map[string]string{"id": u.ID, "name": u.Name, "email": u.Email})
			}
			out = append(out, map[string]any{"id": "TEAM-" + id, "name": teams[id].Name, "members": ms,
				"catalog_entry": map[string]any{"id": id, "name": teams[id].Name, "external_id": id}})
		}
		writeJSON(w, map[string]any{"teams": out, "pagination_meta": meta})
	}))
	mux.HandleFunc("GET /v3/catalog_entries/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if _, ok := teams[r.PathValue("id")]; !ok {
			http.Error(w, `{"type":"not_found"}`, http.StatusNotFound)
			return
		}
		writeJSON(w, entryJSON(r.PathValue("id")))
	}))
	mux.HandleFunc("PUT /v3/catalog_entries/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		id := r.PathValue("id")
		t, ok := teams[id]
		if !ok {
			http.Error(w, `{"type":"not_found"}`, http.StatusNotFound)
			return
		}
		var body struct {
			AttributeValues map[string]struct {
				ArrayValue []struct{ Literal string } `json:"array_value"`
			} `json:"attribute_values"`
			UpdateAttributes []string `json:"update_attributes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, a := range body.UpdateAttributes {
			if a != membersAttrID {
				continue
			}
			t.Members = nil
			for _, v := range body.AttributeValues[a].ArrayValue {
				t.Members = append(t.Members, v.Literal)
			}
			log_ = append(log_, fmt.Sprintf("PUT %s members=%v", id, t.Members))
		}
		writeJSON(w, entryJSON(id))
	}))

	// Human-readable state page for screenshots.
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var b strings.Builder
		b.WriteString(`<!doctype html><meta charset=utf-8><title>Mock incident.io</title><style>body{font:15px system-ui;margin:2rem;max-width:760px}table{border-collapse:collapse;width:100%}td,th{border:1px solid #ddd;padding:6px 10px;text-align:left}code{background:#f4f4f4;padding:1px 4px}</style><h1>Mock incident.io: team membership</h1><p>Token: <code>` + token + `</code></p><table><tr><th>Team (catalog entry)</th><th>Members</th></tr>`)
		for _, id := range sortedIDs() {
			var names []string
			for _, m := range teams[id].Members {
				names = append(names, html.EscapeString(userByID(m).Name))
			}
			if len(names) == 0 {
				names = []string{"<em>none</em>"}
			}
			fmt.Fprintf(&b, "<tr><td>%s <code>%s</code></td><td>%s</td></tr>", html.EscapeString(teams[id].Name), id, strings.Join(names, ", "))
		}
		b.WriteString("</table><h3>PUT /v3/catalog_entries log</h3><pre>")
		for _, l := range log_ {
			b.WriteString(html.EscapeString(l) + "\n")
		}
		b.WriteString("</pre>")
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(b.String()))
	})

	addr := ":" + envOr("PORT", "8089")
	log.Printf("mock incident.io listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
