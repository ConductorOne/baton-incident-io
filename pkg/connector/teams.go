package connector

import (
	"context"
	"fmt"
	"slices"

	"github.com/conductorone/baton-incident-io/pkg/client"
	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/connectorbuilder"
	"github.com/conductorone/baton-sdk/pkg/types/entitlement"
	"github.com/conductorone/baton-sdk/pkg/types/grant"
	"github.com/conductorone/baton-sdk/pkg/types/resource"
	"github.com/grpc-ecosystem/go-grpc-middleware/logging/zap/ctxzap"
	"go.uber.org/zap"
)

const teamMemberEntitlement = "member"

type teamBuilder struct {
	client *client.APIClient
}

var _ connectorbuilder.ResourceProvisionerV2 = (*teamBuilder)(nil)

func NewTeamBuilder(c *client.APIClient) *teamBuilder {
	return &teamBuilder{client: c}
}

func (t *teamBuilder) ResourceType(ctx context.Context) *v2.ResourceType {
	return teamResourceType
}

// List returns incident.io teams. The resource ID is the team's catalog entry ID, which is what the Catalog API
// needs to change membership.
func (t *teamBuilder) List(ctx context.Context, parentResourceID *v2.ResourceId, opts resource.SyncOpAttrs) ([]*v2.Resource, *resource.SyncOpResults, error) {
	bag, pageToken, err := getToken(&opts.PageToken, teamResourceType)
	if err != nil {
		return nil, nil, err
	}

	teams, next, _, err := t.client.ListTeams(ctx, client.PageOptions{After: pageToken, PageSize: opts.PageToken.Size})
	if err != nil {
		return nil, nil, fmt.Errorf("error fetching teams: %w", err)
	}

	var resources []*v2.Resource
	for _, team := range teams {
		if team.CatalogEntry.ID == "" {
			continue
		}
		r, err := resource.NewGroupResource(team.Name, teamResourceType, team.CatalogEntry.ID, nil,
			resource.WithParentResourceID(parentResourceID))
		if err != nil {
			return nil, nil, fmt.Errorf("error creating team resource: %w", err)
		}
		resources = append(resources, r)
	}

	if err := bag.Next(next); err != nil {
		return nil, nil, err
	}
	token, err := bag.Marshal()
	if err != nil {
		return nil, nil, err
	}

	return resources, &resource.SyncOpResults{NextPageToken: token}, nil
}

func (t *teamBuilder) Entitlements(ctx context.Context, r *v2.Resource, opts resource.SyncOpAttrs) ([]*v2.Entitlement, *resource.SyncOpResults, error) {
	return []*v2.Entitlement{
		entitlement.NewAssignmentEntitlement(r, teamMemberEntitlement,
			entitlement.WithGrantableTo(userResourceType),
			entitlement.WithDisplayName(fmt.Sprintf("%s Team Member", r.DisplayName)),
			entitlement.WithDescription(fmt.Sprintf("Member of the %s incident.io team", r.DisplayName)),
		),
	}, nil, nil
}

// Grants lists the members of every team on the current page.
func (t *teamBuilder) Grants(ctx context.Context, r *v2.Resource, opts resource.SyncOpAttrs) ([]*v2.Grant, *resource.SyncOpResults, error) {
	bag, pageToken, err := getToken(&opts.PageToken, teamResourceType)
	if err != nil {
		return nil, nil, err
	}

	teams, next, _, err := t.client.ListTeams(ctx, client.PageOptions{After: pageToken, PageSize: opts.PageToken.Size})
	if err != nil {
		return nil, nil, fmt.Errorf("error fetching teams: %w", err)
	}

	var grants []*v2.Grant
	for _, team := range teams {
		if team.CatalogEntry.ID == "" {
			continue
		}
		teamRes := &v2.Resource{Id: &v2.ResourceId{ResourceType: teamResourceType.Id, Resource: team.CatalogEntry.ID}}
		for _, m := range team.Members {
			if m.ID == "" {
				continue
			}
			principal, err := resource.NewResourceID(userResourceType, m.ID)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to create resource ID for user %s: %w", m.ID, err)
			}
			grants = append(grants, grant.NewGrant(teamRes, teamMemberEntitlement, principal))
		}
	}

	if err := bag.Next(next); err != nil {
		return nil, nil, err
	}
	token, err := bag.Marshal()
	if err != nil {
		return nil, nil, err
	}

	return grants, &resource.SyncOpResults{NextPageToken: token}, nil
}

// Grant adds a user to a team by updating the members attribute of the team's catalog entry.
func (t *teamBuilder) Grant(ctx context.Context, principal *v2.Resource, ent *v2.Entitlement) ([]*v2.Grant, annotations.Annotations, error) {
	l := ctxzap.Extract(ctx)

	if principal.Id.ResourceType != userResourceType.Id {
		return nil, nil, fmt.Errorf("baton-incident-io: only users can be granted team membership, got %s", principal.Id.ResourceType)
	}
	teamRes := ent.Resource
	userID := principal.Id.Resource

	entry, attr, members, err := t.loadMembers(ctx, teamRes.Id.Resource)
	if err != nil {
		return nil, nil, err
	}

	if slices.Contains(members, userID) {
		l.Debug("user already a team member", zap.String("team", teamRes.Id.Resource), zap.String("user", userID))
		return nil, annotations.New(&v2.GrantAlreadyExists{}), nil
	}

	if err := t.client.UpdateCatalogEntryMembers(ctx, entry, attr.ID, append(members, userID)); err != nil {
		return nil, nil, err
	}

	return []*v2.Grant{grant.NewGrant(teamRes, teamMemberEntitlement, principal.Id)}, nil, nil
}

// Revoke removes a user from a team by updating the members attribute of the team's catalog entry.
func (t *teamBuilder) Revoke(ctx context.Context, g *v2.Grant) (annotations.Annotations, error) {
	l := ctxzap.Extract(ctx)

	principal := g.Principal
	if principal.Id.ResourceType != userResourceType.Id {
		return nil, fmt.Errorf("baton-incident-io: only users can be revoked from teams, got %s", principal.Id.ResourceType)
	}
	teamID := g.Entitlement.Resource.Id.Resource
	userID := principal.Id.Resource

	entry, attr, members, err := t.loadMembers(ctx, teamID)
	if err != nil {
		return nil, err
	}

	if !slices.Contains(members, userID) {
		l.Debug("user already not a team member", zap.String("team", teamID), zap.String("user", userID))
		return annotations.New(&v2.GrantAlreadyRevoked{}), nil
	}

	remaining := slices.DeleteFunc(slices.Clone(members), func(id string) bool { return id == userID })
	if err := t.client.UpdateCatalogEntryMembers(ctx, entry, attr.ID, remaining); err != nil {
		return nil, err
	}

	return nil, nil
}

func (t *teamBuilder) loadMembers(ctx context.Context, entryID string) (*client.CatalogEntryResponse, *client.CatalogAttribute, []string, error) {
	entry, err := t.client.GetCatalogEntry(ctx, entryID)
	if err != nil {
		return nil, nil, nil, err
	}
	attr, err := entry.MembersAttribute()
	if err != nil {
		return nil, nil, nil, err
	}
	return entry, attr, entry.MemberIDs(attr.ID), nil
}
