package connector

import (
	"context"
	"fmt"

	"github.com/conductorone/baton-incident-io/pkg/client"
	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/connectorbuilder"
	"github.com/conductorone/baton-sdk/pkg/types/entitlement"
	"github.com/conductorone/baton-sdk/pkg/types/grant"
	"github.com/conductorone/baton-sdk/pkg/types/resource"
	"google.golang.org/protobuf/proto"
)

const teamMember = "member"

type teamClient interface {
	ListTeams(context.Context, client.PageOptions) ([]client.Team, string, annotations.Annotations, error)
	GetTeam(context.Context, string) (*client.Team, error)
	SetTeamMember(context.Context, string, string, string, bool) (bool, error)
}

type teamBuilder struct {
	client      teamClient
	attributeID string
	skipGrants  bool
}

var _ connectorbuilder.ResourceProvisionerV2 = (*teamBuilder)(nil)

// NewTeamBuilder uses the configured Catalog attribute to provision direct team membership.
func NewTeamBuilder(c *client.APIClient, attributeID string) *teamBuilder {
	return &teamBuilder{client: c, attributeID: attributeID}
}

func (b *teamBuilder) ResourceType(_ context.Context) *v2.ResourceType {
	if b.skipGrants {
		rt := proto.Clone(teamResourceType).(*v2.ResourceType)
		rt.Annotations = annotations.New(&v2.SkipGrants{})
		return rt
	}
	return teamResourceType
}

func (b *teamBuilder) List(ctx context.Context, parentID *v2.ResourceId, opts resource.SyncOpAttrs) ([]*v2.Resource, *resource.SyncOpResults, error) {
	bag, token, err := getToken(&opts.PageToken, teamResourceType)
	if err != nil {
		return nil, nil, err
	}
	teams, next, annos, err := b.client.ListTeams(ctx, client.PageOptions{After: token, PageSize: opts.PageToken.Size})
	if err != nil {
		return nil, nil, fmt.Errorf("baton-incident-io: list teams: %w", err)
	}
	resources := make([]*v2.Resource, 0, len(teams))
	for _, team := range teams {
		res, err := resource.NewGroupResource(team.Name, teamResourceType, team.ID, nil, resource.WithParentResourceID(parentID))
		if err != nil {
			return nil, nil, err
		}
		resources = append(resources, res)
	}
	if err := bag.Next(next); err != nil {
		return nil, nil, err
	}
	nextToken, err := bag.Marshal()
	if err != nil {
		return nil, nil, err
	}
	return resources, &resource.SyncOpResults{NextPageToken: nextToken, Annotations: annos}, nil
}

func (b *teamBuilder) Entitlements(_ context.Context, team *v2.Resource, _ resource.SyncOpAttrs) ([]*v2.Entitlement, *resource.SyncOpResults, error) {
	member := entitlement.NewAssignmentEntitlement(team, teamMember,
		entitlement.WithGrantableTo(userResourceType),
		entitlement.WithDisplayName(team.GetDisplayName()+" member"),
	)
	return []*v2.Entitlement{member}, nil, nil
}

func (b *teamBuilder) Grants(ctx context.Context, res *v2.Resource, _ resource.SyncOpAttrs) ([]*v2.Grant, *resource.SyncOpResults, error) {
	team, err := b.client.GetTeam(ctx, res.GetId().GetResource())
	if err != nil {
		return nil, nil, fmt.Errorf("baton-incident-io: get team members: %w", err)
	}
	grants := make([]*v2.Grant, 0, len(team.Members))
	for _, member := range team.Members {
		userID, err := resource.NewResourceID(userResourceType, member.ID)
		if err != nil {
			return nil, nil, err
		}
		grants = append(grants, grant.NewGrant(res, teamMember, userID))
	}
	return grants, nil, nil
}

func (b *teamBuilder) Grant(ctx context.Context, principal *v2.Resource, ent *v2.Entitlement) ([]*v2.Grant, annotations.Annotations, error) {
	changed, err := b.setMember(ctx, principal, ent, true)
	if err != nil {
		return nil, nil, err
	}
	grants := []*v2.Grant{grant.NewGrant(ent.GetResource(), teamMember, principal)}
	if !changed {
		return grants, annotations.New(&v2.GrantAlreadyExists{}), nil
	}
	return grants, nil, nil
}

func (b *teamBuilder) Revoke(ctx context.Context, g *v2.Grant) (annotations.Annotations, error) {
	changed, err := b.setMember(ctx, g.GetPrincipal(), g.GetEntitlement(), false)
	if err != nil {
		return nil, err
	}
	if !changed {
		return annotations.New(&v2.GrantAlreadyRevoked{}), nil
	}
	return nil, nil
}

func (b *teamBuilder) setMember(ctx context.Context, principal *v2.Resource, ent *v2.Entitlement, present bool) (bool, error) {
	userID := principal.GetId()
	if userID.GetResourceType() != userResourceType.Id || userID.GetResource() == "" {
		return false, fmt.Errorf("baton-incident-io: team membership requires a user principal")
	}
	team := ent.GetResource()
	teamID := team.GetId()
	if teamID.GetResourceType() != teamResourceType.Id || teamID.GetResource() == "" || ent.GetId() != entitlement.NewEntitlementID(team, teamMember) {
		return false, fmt.Errorf("baton-incident-io: expected a team member entitlement")
	}
	changed, err := b.client.SetTeamMember(ctx, teamID.GetResource(), userID.GetResource(), b.attributeID, present)
	if err != nil {
		return false, fmt.Errorf("baton-incident-io: update membership of team %s: %w", teamID.GetResource(), err)
	}
	return changed, nil
}
