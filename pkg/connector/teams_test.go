package connector

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/conductorone/baton-incident-io/pkg/client"
	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/pagination"
	"github.com/conductorone/baton-sdk/pkg/types/resource"
)

type fakeTeamClient struct {
	member   bool
	writeErr error
}

func (f *fakeTeamClient) ListTeams(_ context.Context, page client.PageOptions) ([]client.Team, string, annotations.Annotations, error) {
	switch page.After {
	case "":
		return []client.Team{{ID: "team-1", Name: "Support"}}, "team-1", nil, nil
	case "team-1":
		return []client.Team{{ID: "team-2", Name: "Product"}}, "", nil, nil
	default:
		return nil, "", nil, fmt.Errorf("unexpected cursor %q", page.After)
	}
}

func (f *fakeTeamClient) GetTeam(_ context.Context, id string) (*client.Team, error) {
	if id != "team-1" {
		return nil, fmt.Errorf("unexpected team ID %q", id)
	}
	return &client.Team{ID: id, Members: []client.User{{ID: "user-1"}}}, nil
}

func (f *fakeTeamClient) SetTeamMember(_ context.Context, teamID, userID, attributeID string, present bool) (bool, error) {
	if teamID != "team-1" || userID != "user-1" || attributeID != "org-members" {
		return false, fmt.Errorf("unexpected team %q, user %q or attribute %q", teamID, userID, attributeID)
	}
	if f.writeErr != nil {
		return false, f.writeErr
	}
	changed := f.member != present
	f.member = present
	return changed, nil
}

func TestTeamSync(t *testing.T) {
	ctx := context.Background()
	builder := &teamBuilder{client: &fakeTeamClient{}, attributeID: "org-members"}
	teams, page, err := builder.List(ctx, nil, resource.SyncOpAttrs{})
	if err != nil || len(teams) != 1 || page.NextPageToken == "" || teams[0].GetId().GetResource() != "team-1" {
		t.Fatalf("unexpected first page: %v %v %v", teams, page, err)
	}
	second, end, err := builder.List(ctx, nil, resource.SyncOpAttrs{PageToken: pagination.Token{Token: page.NextPageToken}})
	if err != nil || len(second) != 1 || end.NextPageToken != "" || second[0].GetId().GetResource() != "team-2" {
		t.Fatalf("unexpected second page: %v %v %v", second, end, err)
	}
	ents, _, err := builder.Entitlements(ctx, teams[0], resource.SyncOpAttrs{})
	if err != nil || len(ents) != 1 || ents[0].GetId() != "team:team-1:member" || ents[0].GetPurpose() != v2.Entitlement_PURPOSE_VALUE_ASSIGNMENT {
		t.Fatalf("unexpected entitlements: %v %v", ents, err)
	}
	grants, _, err := builder.Grants(ctx, teams[0], resource.SyncOpAttrs{})
	if err != nil || len(grants) != 1 || grants[0].GetId() != "team:team-1:member:user:user-1" {
		t.Fatalf("unexpected grants: %v %v", grants, err)
	}
}

func TestTeamProvisioning(t *testing.T) {
	ctx := context.Background()
	api := &fakeTeamClient{}
	builder := &teamBuilder{client: api, attributeID: "org-members"}
	principal := &v2.Resource{Id: &v2.ResourceId{ResourceType: "user", Resource: "user-1"}}
	team := &v2.Resource{Id: &v2.ResourceId{ResourceType: "team", Resource: "team-1"}}
	ents, _, err := builder.Entitlements(ctx, team, resource.SyncOpAttrs{})
	if err != nil {
		t.Fatal(err)
	}

	grants, annos, err := builder.Grant(ctx, principal, ents[0])
	if err != nil || len(annos) != 0 || !api.member || len(grants) != 1 || grants[0].GetId() != "team:team-1:member:user:user-1" {
		t.Fatalf("grant: %v %v %v", grants, annos, err)
	}
	_, annos, err = builder.Grant(ctx, principal, ents[0])
	if err != nil || !annos.Contains(&v2.GrantAlreadyExists{}) {
		t.Fatalf("repeated grant: %v %v", annos, err)
	}
	annos, err = builder.Revoke(ctx, grants[0])
	if err != nil || len(annos) != 0 || api.member {
		t.Fatalf("revoke: %v %v", annos, err)
	}
	annos, err = builder.Revoke(ctx, grants[0])
	if err != nil || !annos.Contains(&v2.GrantAlreadyRevoked{}) {
		t.Fatalf("repeated revoke: %v %v", annos, err)
	}
	api.writeErr = errors.New("write failed")
	if _, _, err := builder.Grant(ctx, principal, ents[0]); !errors.Is(err, api.writeErr) {
		t.Fatalf("grant should propagate write error: %v", err)
	}
	if _, err := builder.Revoke(ctx, grants[0]); !errors.Is(err, api.writeErr) {
		t.Fatalf("revoke should propagate write error: %v", err)
	}
}

func TestTeamProvisioningRejectsOtherEntitlementsAndPrincipals(t *testing.T) {
	ctx := context.Background()
	builder := &teamBuilder{}
	principal := &v2.Resource{Id: &v2.ResourceId{ResourceType: "user", Resource: "user-1"}}
	team := &v2.Resource{Id: &v2.ResourceId{ResourceType: "team", Resource: "team-1"}}
	ent := &v2.Entitlement{Id: "team:team-1:admin", Resource: team}
	if _, _, err := builder.Grant(ctx, principal, ent); err == nil {
		t.Fatal("expected unsupported entitlement error")
	}
	ent.Id = "team:team-1:member"
	if _, err := builder.Revoke(ctx, &v2.Grant{Entitlement: ent, Principal: team}); err == nil {
		t.Fatal("expected unsupported principal error")
	}
}
