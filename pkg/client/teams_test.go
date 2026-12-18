package client

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/conductorone/baton-sdk/pkg/uhttp"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func testClient(t *testing.T, handler func(*http.Request) (int, string)) *APIClient {
	t.Helper()
	return NewClient("test", uhttp.NewBaseHttpClient(&http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		assertEqual(t, "Bearer test", req.Header.Get("Authorization"))
		code, body := handler(req)
		return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}))
}

func TestListTeams(t *testing.T) {
	c := testClient(t, func(req *http.Request) (int, string) {
		assertEqual(t, "/v3/teams", req.URL.Path)
		assertEqual(t, "previous", req.URL.Query().Get("after"))
		assertEqual(t, "250", req.URL.Query().Get("page_size"))
		return http.StatusOK, `{"teams":[{"id":"t1","name":"Platform","members":[]}],"pagination_meta":{"page_size":250,"after":"next"}}`
	})
	teams, after, _, err := c.ListTeams(t.Context(), PageOptions{After: "previous", PageSize: 1000})
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, 1, len(teams))
	assertEqual(t, "t1", teams[0].ID)
	assertEqual(t, "next", after)
}

func TestIncompleteTeamResponses(t *testing.T) {
	for _, body := range []string{
		`{"teams":[]}`,
		`{"pagination_meta":{"page_size":10}}`,
		`{"teams":[{"name":"Platform"}],"pagination_meta":{"page_size":10}}`,
	} {
		c := testClient(t, func(*http.Request) (int, string) { return http.StatusOK, body })
		if _, _, _, err := c.ListTeams(t.Context(), PageOptions{}); err == nil {
			t.Errorf("accepted incomplete page %s", body)
		}
	}
	for _, body := range []string{`{"team":{"id":"t1"}}`, `{"team":{"id":"t1","members":[{}]}}`} {
		c := testClient(t, func(*http.Request) (int, string) { return http.StatusOK, body })
		if _, err := c.GetTeam(t.Context(), "t1"); err == nil {
			t.Errorf("accepted incomplete roster %s", body)
		}
	}
}

func TestTeamMembership(t *testing.T) {
	const (
		userEntry = `{
			"catalog_entry":{"id":"user","external_id":"user","catalog_type_id":"people","aliases":["legacy-alias"]},
			"catalog_type":{"id":"people","type_name":"User","schema":{"attributes":[
				{"id":"team","type":"Team","mode":"internal","array":true,"backlink_attribute":"roster"}
			]}}
		}`
		teamEntry = `{
			"catalog_entry":{"id":"entry","catalog_type_id":"type","rank":0,"attribute_values":{
				"roster":{"array_value":ROSTER},"unrelated":{"value":{"literal":"untouched"}}
			}},
			"catalog_type":{"id":"type","type_name":"Team","is_team_type":true,"is_editable":true,"schema":{
				"attributes":[{"id":"roster","array":true,"type":"User","mode":"dashboard"}]
			}}
		}`
		empty    = `[]`
		other    = `[{"id":"another-user"}]`
		both     = `[{"id":"another-user"},{"id":"user"}]`
		otherRef = `[{"literal":"someone-else"}]`
		bothRefs = `[{"literal":"someone-else"},{"literal":"user"}]`
	)
	for _, tc := range []struct {
		name            string
		grant           bool
		before, after   string
		refs, wantRefs  string
		user, team      string
		denied, wantErr bool
	}{
		{name: "grant", grant: true, before: other, after: both, refs: otherRef, wantRefs: bothRefs},
		{name: "revoke alias", before: both, after: other, refs: `[{"literal":"someone-else","label":"Other"},{"literal":"legacy-alias"}]`, wantRefs: otherRef},
		{name: "revoke last", before: `[{"id":"user"}]`, after: empty, refs: `[{"literal":"user"}]`, wantRefs: empty},
		{name: "already granted", grant: true, before: both},
		{name: "already revoked", before: other},
		{name: "wrong user", grant: true, before: other, user: strings.ReplaceAll(userEntry, `"user"`, `"wrong"`), wantErr: true},
		{name: "wrong backlink", grant: true, before: empty, refs: empty, user: strings.ReplaceAll(userEntry, "roster", "leads"), wantErr: true},
		{name: "derived members", grant: true, before: empty, refs: empty, team: strings.ReplaceAll(teamEntry, "dashboard", "path"), wantErr: true},
		{name: "missing rank", grant: true, before: empty, refs: empty, team: strings.ReplaceAll(teamEntry, `"rank":0,`, ""), wantErr: true},
		{name: "missing user reference", before: both, refs: `[{"literal":"x"},{"literal":"y"}]`, wantErr: true},
		{name: "incomplete roster", grant: true, before: other, refs: empty, wantErr: true},
		{name: "missing permission", grant: true, before: other, refs: otherRef, wantRefs: bothRefs, denied: true, wantErr: true},
		{name: "write ignored", grant: true, before: other, after: other, refs: otherRef, wantRefs: bothRefs, wantErr: true},
		{name: "unexpected member", grant: true, before: other, after: `[{"id":"wrong"},{"id":"user"}]`, refs: otherRef, wantRefs: bothRefs, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			client := testClient(t, func(req *http.Request) (int, string) {
				if req.Method == http.MethodGet {
					assertEqual(t, "no-cache", req.Header.Get("Cache-Control"))
				}
				switch req.URL.Path {
				case "/v3/teams/team":
					members := tc.before
					if writes > 0 {
						members = tc.after
					}
					return http.StatusOK, `{"team":{"id":"team","members":` + members + `,"catalog_entry":{"id":"entry"}}}`
				case "/v3/catalog_entries/user":
					if tc.user != "" {
						return http.StatusOK, tc.user
					}
					return http.StatusOK, userEntry
				case "/v3/catalog_entries/entry":
					body := teamEntry
					if tc.team != "" {
						body = tc.team
					}
					return http.StatusOK, strings.ReplaceAll(body, "ROSTER", tc.refs)
				case "/v3/catalog_entries/actions/bulk_update":
					writes++
					assertEqual(t, http.MethodPost, req.Method)
					var body json.RawMessage
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					assertJSONEqual(t, `{
						"catalog_type_id":"type",
						"update_attributes":["roster"],
						"entries":[{"entry_id":"entry","rank":0,"attribute_values":{"roster":{"array_value":`+tc.wantRefs+`}}}]
					}`, string(body))
					if tc.denied {
						return http.StatusForbidden, `{"message":"denied"}`
					}
					return http.StatusNoContent, ""
				default:
					t.Fatalf("unexpected request %s", req.URL)
					return http.StatusInternalServerError, ""
				}
			})
			changed, err := client.SetTeamMember(t.Context(), "team", "user", "roster", tc.grant)
			if (err != nil) != tc.wantErr {
				t.Fatalf("expected error=%t, got %v", tc.wantErr, err)
			}
			wantWrites := 0
			if tc.wantRefs != "" {
				wantWrites = 1
			}
			assertEqual(t, wantWrites, writes)
			assertEqual(t, wantWrites == 1 && !tc.wantErr, changed)
		})
	}
}

func assertEqual[T comparable](t *testing.T, want, got T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func assertJSONEqual(t *testing.T, want, got string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal([]byte(want), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(got), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("body %s, want %s", got, want)
	}
}
