package main

import (
	"testing"

	"github.com/conductorone/baton-incident-io/pkg/config"
	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/cli"
)

func TestTeamSyncConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name        string
		attributeID string
		types       []string
		skipGrants  bool
	}{
		{name: "disabled by default"},
		{name: "enabled", attributeID: "members"},
		{name: "users excluded", attributeID: "members", types: []string{"team"}, skipGrants: true},
		{name: "users included", attributeID: "members", types: []string{"team", "user"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.IncidentIo{Token: "test", TeamMembersAttributeId: tc.attributeID}
			cb, _, err := getConnector(t.Context(), cfg, &cli.ConnectorOpts{SyncResourceTypeIDs: tc.types})
			if err != nil {
				t.Fatal(err)
			}
			var found bool
			for _, syncer := range cb.ResourceSyncers(t.Context()) {
				rt := syncer.ResourceType(t.Context())
				if rt.GetId() != "team" {
					continue
				}
				found = true
				annos := annotations.Annotations(rt.GetAnnotations())
				if annos.Contains(&v2.SkipGrants{}) != tc.skipGrants {
					t.Errorf("unexpected team annotations %v", annos)
				}
			}
			if found != (tc.attributeID != "") {
				t.Errorf("team sync enabled = %t for attribute ID %q", found, tc.attributeID)
			}
		})
	}
}
