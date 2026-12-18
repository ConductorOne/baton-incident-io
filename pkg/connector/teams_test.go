package connector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/conductorone/baton-incident-io/pkg/client"
	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/stretchr/testify/assert"
)

const membersAttr = "ATTR_MEMBERS"

// fakeCatalog serves one team entry and records the last PUT body.
func fakeCatalog(t *testing.T, members []string) (*teamBuilder, *map[string]any) {
	t.Helper()
	var lastPut map[string]any

	arr := func() []map[string]string {
		out := []map[string]string{}
		for _, m := range members {
			out = append(out, map[string]string{"literal": m})
		}
		return out
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v3/catalog_entries/E1", r.URL.Path)
		switch r.Method {
		case http.MethodPut:
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&lastPut))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"catalog_entry": map[string]any{
				"id": "E1", "name": "Platform",
				"attribute_values": map[string]any{membersAttr: map[string]any{"array_value": arr()}},
			},
			"catalog_type": map[string]any{"name": "Team", "schema": map[string]any{"attributes": []map[string]any{
				{"id": "ATTR_NAME", "name": "name", "type": "Text"},
				{"id": "ATTR_BACKLINK", "name": "owned", "type": "User", "array": true, "mode": "backlink"},
				{"id": membersAttr, "name": "members", "type": "User", "array": true, "mode": ""},
			}}},
		})
	}))
	t.Cleanup(srv.Close)

	t.Setenv("INCIDENT_IO_API_BASE_URL", srv.URL)
	return NewTeamBuilder(clientForEnv(t)), &lastPut
}

func clientForEnv(t *testing.T) *client.APIClient {
	t.Helper()
	return client.NewClient("tok", nil)
}

func teamEnt() *v2.Entitlement {
	return &v2.Entitlement{Resource: &v2.Resource{Id: &v2.ResourceId{ResourceType: "team", Resource: "E1"}}}
}

func userRes(id string) *v2.Resource {
	return &v2.Resource{Id: &v2.ResourceId{ResourceType: "user", Resource: id}}
}

func TestTeamGrantAddsMember(t *testing.T) {
	tb, put := fakeCatalog(t, []string{"U1"})
	grants, annos, err := tb.Grant(context.Background(), userRes("U2"), teamEnt())
	assert.NoError(t, err)
	assert.Len(t, grants, 1)
	assert.Empty(t, annos)

	assert.Equal(t, []any{membersAttr}, (*put)["update_attributes"])
	vals := (*put)["attribute_values"].(map[string]any)[membersAttr].(map[string]any)["array_value"].([]any)
	assert.Equal(t, []any{map[string]any{"literal": "U1"}, map[string]any{"literal": "U2"}}, vals)
}

func TestTeamGrantAlreadyMemberIsNoop(t *testing.T) {
	tb, put := fakeCatalog(t, []string{"U1"})
	grants, annos, err := tb.Grant(context.Background(), userRes("U1"), teamEnt())
	assert.NoError(t, err)
	assert.Empty(t, grants)
	assert.NotEmpty(t, annos)
	assert.Nil(t, *put)
}

func TestTeamRevokeRemovesMember(t *testing.T) {
	tb, put := fakeCatalog(t, []string{"U1", "U2"})
	_, err := tb.Revoke(context.Background(), &v2.Grant{Entitlement: teamEnt(), Principal: userRes("U1")})
	assert.NoError(t, err)
	vals := (*put)["attribute_values"].(map[string]any)[membersAttr].(map[string]any)["array_value"].([]any)
	assert.Equal(t, []any{map[string]any{"literal": "U2"}}, vals)
}

func TestTeamRevokeNotMemberIsNoop(t *testing.T) {
	tb, put := fakeCatalog(t, []string{"U2"})
	annos, err := tb.Revoke(context.Background(), &v2.Grant{Entitlement: teamEnt(), Principal: userRes("U1")})
	assert.NoError(t, err)
	assert.NotEmpty(t, annos)
	assert.Nil(t, *put)
}

func TestTeamGrantRejectsNonUser(t *testing.T) {
	tb, _ := fakeCatalog(t, nil)
	_, _, err := tb.Grant(context.Background(), &v2.Resource{Id: &v2.ResourceId{ResourceType: "schedule", Resource: "S"}}, teamEnt())
	assert.Error(t, err)
}
