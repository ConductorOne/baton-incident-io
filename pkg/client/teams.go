package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/grpc-ecosystem/go-grpc-middleware/logging/zap/ctxzap"
	"go.uber.org/zap"
)

const (
	teamsEndpoint          = "/teams"
	catalogEntriesEndpoint = "/catalog_entries"
	userAttributeType      = "User"
)

// ListTeams retrieves teams (and their members) from the Teams v3 API.
// https://docs.incident.io/api-reference/teams-v3.
func (c *APIClient) ListTeams(ctx context.Context, options PageOptions) ([]Team, string, annotations.Annotations, error) {
	l := ctxzap.Extract(ctx)
	var res TeamsResponse

	queryURL, err := url.JoinPath(baseDomainV3(), teamsEndpoint)
	if err != nil {
		return nil, "", nil, fmt.Errorf("failed to build teams URL: %w", err)
	}

	annotation, err := c.getResourcesFromAPI(ctx, queryURL, &res, WithPageAfter(options.After), WithPageLimit(options.PageSize))
	if err != nil {
		l.Error("failed to list teams", zap.Error(err))
		return nil, "", nil, err
	}

	return res.Teams, res.Meta.After, annotation, nil
}

// GetCatalogEntry retrieves a catalog entry together with its catalog type (which carries the attribute schema).
func (c *APIClient) GetCatalogEntry(ctx context.Context, entryID string) (*CatalogEntryResponse, error) {
	var res CatalogEntryResponse

	endpointURL, err := url.JoinPath(baseDomainV3(), catalogEntriesEndpoint, entryID)
	if err != nil {
		return nil, fmt.Errorf("failed to build catalog entry URL: %w", err)
	}

	if _, _, err = c.doRequest(ctx, http.MethodGet, endpointURL, nil, &res); err != nil {
		return nil, fmt.Errorf("failed to get catalog entry %s: %w", entryID, err)
	}

	return &res, nil
}

// MembersAttribute returns the attribute of the entry's catalog type that holds team members: an array
// attribute of type User that is writable through the API. An attribute named "members" is preferred.
func (r *CatalogEntryResponse) MembersAttribute() (*CatalogAttribute, error) {
	var found *CatalogAttribute
	for i := range r.CatalogType.Schema.Attributes {
		a := &r.CatalogType.Schema.Attributes[i]
		if !a.Array || a.Type != userAttributeType || !slices.Contains([]string{"", "api"}, a.Mode) {
			continue
		}
		if a.Name == "members" {
			return a, nil
		}
		if found == nil {
			found = a
		}
	}
	if found == nil {
		return nil, fmt.Errorf("catalog type %q has no writable user-array attribute for team members", r.CatalogType.Name)
	}
	return found, nil
}

// MemberIDs returns the user IDs currently stored in the given attribute of the entry.
func (r *CatalogEntryResponse) MemberIDs(attributeID string) []string {
	var ids []string
	for _, v := range r.CatalogEntry.AttributeValues[attributeID].ArrayValue {
		if v.Literal != "" {
			ids = append(ids, v.Literal)
		}
	}
	return ids
}

// UpdateCatalogEntryMembers replaces the members attribute of a catalog entry with userIDs. Only that attribute is
// touched (update_attributes), so other attributes on the entry are left alone.
// https://docs.incident.io/api-reference (Catalog V3 - Update entry).
func (c *APIClient) UpdateCatalogEntryMembers(ctx context.Context, entry *CatalogEntryResponse, attributeID string, userIDs []string) error {
	values := make([]CatalogLiteral, 0, len(userIDs))
	for _, id := range userIDs {
		values = append(values, CatalogLiteral{Literal: id})
	}

	payload := UpdateCatalogEntryPayload{
		Name:       entry.CatalogEntry.Name,
		ExternalID: entry.CatalogEntry.ExternalID,
		Aliases:    entry.CatalogEntry.Aliases,
		Rank:       entry.CatalogEntry.Rank,
		AttributeValues: map[string]CatalogAttributeValue{
			attributeID: {ArrayValue: values},
		},
		UpdateAttributes: []string{attributeID},
	}

	endpointURL, err := url.JoinPath(baseDomainV3(), catalogEntriesEndpoint, entry.CatalogEntry.ID)
	if err != nil {
		return fmt.Errorf("failed to build catalog entry URL: %w", err)
	}

	if _, _, err = c.doRequest(ctx, http.MethodPut, endpointURL, payload, nil); err != nil {
		return fmt.Errorf("failed to update catalog entry %s: %w", entry.CatalogEntry.ID, err)
	}

	return nil
}
