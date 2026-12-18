package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/uhttp"
)

const teamsEndpoint = apiRoot + "/v3/teams"
const catalogEntriesEndpoint = apiRoot + "/v3/catalog_entries"

// Team includes the Catalog entry which supplies the team's membership.
type Team struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Members      []User `json:"members"`
	CatalogEntry struct {
		ID string `json:"id"`
	} `json:"catalog_entry"`
}

// ListTeams returns one page from Teams v3.
func (c *APIClient) ListTeams(ctx context.Context, options PageOptions) ([]Team, string, annotations.Annotations, error) {
	var res struct {
		Teams []Team `json:"teams"`
		Meta  *Meta  `json:"pagination_meta"`
	}
	annotation, err := c.getResourcesFromAPI(ctx, teamsEndpoint, &res, WithPageAfter(options.After), WithPageLimit(min(options.PageSize, 250)))
	if err != nil {
		return nil, "", nil, err
	}
	if res.Teams == nil || res.Meta == nil || res.Meta.PageSize < 1 {
		return nil, "", nil, fmt.Errorf("baton-incident-io: incomplete teams page")
	}
	for _, team := range res.Teams {
		if team.ID == "" || team.Name == "" {
			return nil, "", nil, fmt.Errorf("baton-incident-io: team missing ID or name")
		}
	}
	return res.Teams, res.Meta.After, annotation, nil
}

// GetTeam reads the current roster, including changes since the last sync.
func (c *APIClient) GetTeam(ctx context.Context, id string) (*Team, error) {
	var res struct {
		Team Team `json:"team"`
	}
	if err := c.getCurrent(ctx, teamsEndpoint+"/"+url.PathEscape(id), &res); err != nil {
		return nil, err
	}
	if res.Team.ID != id || id == "" || res.Team.Members == nil {
		return nil, fmt.Errorf("baton-incident-io: invalid team response for %q", id)
	}
	for _, member := range res.Team.Members {
		if member.ID == "" {
			return nil, fmt.Errorf("baton-incident-io: missing member ID on team %q", id)
		}
	}
	return &res.Team, nil
}

func (c *APIClient) getCurrent(ctx context.Context, endpoint string, res any) error {
	_, _, err := c.doRequest(ctx, http.MethodGet, endpoint, res, []uhttp.RequestOption{uhttp.WithNoCache()})
	return err
}

type memberReference struct {
	Literal string `json:"literal"`
}

type membersBinding struct {
	Values []memberReference `json:"array_value"`
}

type catalogEntry struct {
	ID         string                    `json:"id"`
	TypeID     string                    `json:"catalog_type_id"`
	ExternalID string                    `json:"external_id"`
	Aliases    []string                  `json:"aliases"`
	Name       string                    `json:"name"`
	ArchivedAt *time.Time                `json:"archived_at"`
	Rank       *int                      `json:"rank"`
	Values     map[string]membersBinding `json:"attribute_values"`
}

type catalogAttribute struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Array    bool   `json:"array"`
	Mode     string `json:"mode"`
	Backlink string `json:"backlink_attribute"`
}

type catalogResult struct {
	Entry catalogEntry `json:"catalog_entry"`
	Type  struct {
		ID       string `json:"id"`
		Name     string `json:"type_name"`
		IsTeam   bool   `json:"is_team_type"`
		Editable bool   `json:"is_editable"`
		UseName  bool   `json:"use_name_as_identifier"`
		Schema   struct {
			Attributes []catalogAttribute `json:"attributes"`
		} `json:"schema"`
	} `json:"catalog_type"`
}

type catalogEntryUpdate struct {
	EntryID string                    `json:"entry_id"`
	Rank    int                       `json:"rank"`
	Values  map[string]membersBinding `json:"attribute_values"`
}

type bulkUpdate struct {
	TypeID     string               `json:"catalog_type_id"`
	Attributes []string             `json:"update_attributes"`
	Entries    []catalogEntryUpdate `json:"entries"`
}

func (c *APIClient) getCatalogEntry(ctx context.Context, id string) (*catalogResult, error) {
	if id == "" {
		return nil, fmt.Errorf("baton-incident-io: missing Catalog entry ID")
	}
	var res catalogResult
	if err := c.getCurrent(ctx, catalogEntriesEndpoint+"/"+url.PathEscape(id), &res); err != nil {
		return nil, fmt.Errorf("baton-incident-io: read Catalog entry %q: %w", id, err)
	}
	if res.Entry.ID != id || res.Entry.TypeID == "" || res.Entry.TypeID != res.Type.ID || res.Entry.ArchivedAt != nil {
		return nil, fmt.Errorf("baton-incident-io: invalid or archived Catalog entry %q", id)
	}
	return &res, nil
}

func validateMembershipAttribute(team, user *catalogResult, attributeID string) error {
	if !team.Type.IsTeam || !team.Type.Editable || team.Type.Name == "" || team.Entry.Rank == nil || team.Entry.Values == nil {
		return fmt.Errorf("baton-incident-io: expected an editable team Catalog entry with rank and attributes")
	}
	if user.Type.Name != "User" || (user.Entry.ExternalID != "" && user.Entry.ExternalID != user.Entry.ID) {
		return fmt.Errorf("baton-incident-io: user Catalog entry does not match the requested user")
	}

	// A team can have several User arrays, including empty ones. The internal backlink identifies the roster.
	backlink := slices.ContainsFunc(user.Type.Schema.Attributes, func(attr catalogAttribute) bool {
		return attr.Mode == "internal" && attr.Type == team.Type.Name && attr.Backlink == attributeID
	})
	writable := slices.ContainsFunc(team.Type.Schema.Attributes, func(attr catalogAttribute) bool {
		return attr.ID == attributeID && attr.Type == "User" && attr.Array && (attr.Mode == "dashboard" || attr.Mode == "api")
	})
	if attributeID == "" || !backlink || !writable {
		return fmt.Errorf("baton-incident-io: Catalog attribute %q must be the directly writable team members array", attributeID)
	}
	return nil
}

func updatedMembers(current []memberReference, user *catalogResult, present bool) ([]memberReference, error) {
	members := make([]memberReference, 0, len(current)+1)
	for _, member := range current {
		if member.Literal == "" {
			return nil, fmt.Errorf("baton-incident-io: team member has no Catalog reference")
		}
		if member.Literal == user.Entry.ID || slices.Contains(user.Entry.Aliases, member.Literal) || (user.Type.UseName && member.Literal == user.Entry.Name) {
			continue
		}
		members = append(members, member)
	}
	if present {
		members = append(members, memberReference{Literal: user.Entry.ID})
	}
	return members, nil
}

// SetTeamMember grants or revokes a user's direct membership on an existing team.
func (c *APIClient) SetTeamMember(ctx context.Context, teamID, userID, attributeID string, present bool) (bool, error) {
	// Catalog replaces the entire attribute array and has no conditional-write operation.
	c.membershipMu.Lock()
	defer c.membershipMu.Unlock()

	team, err := c.GetTeam(ctx, teamID)
	if err != nil {
		return false, err
	}
	expected := make(map[string]bool, len(team.Members)+1)
	for _, member := range team.Members {
		expected[member.ID] = true
	}
	if expected[userID] == present {
		return false, nil
	}
	if present {
		expected[userID] = true
	} else {
		delete(expected, userID)
	}

	user, err := c.getCatalogEntry(ctx, userID)
	if err != nil {
		return false, err
	}
	roster, err := c.getCatalogEntry(ctx, team.CatalogEntry.ID)
	if err != nil {
		return false, err
	}
	if err := validateMembershipAttribute(roster, user, attributeID); err != nil {
		return false, err
	}
	entry := roster.Entry
	current := entry.Values[attributeID].Values
	members, err := updatedMembers(current, user, present)
	if err != nil {
		return false, err
	}
	if len(current) != len(team.Members) || len(members) != len(expected) {
		return false, fmt.Errorf("baton-incident-io: Catalog membership disagrees with the team roster")
	}
	update := bulkUpdate{
		TypeID:     entry.TypeID,
		Attributes: []string{attributeID},
		// The bulk endpoint preserves omitted entry metadata except rank.
		Entries: []catalogEntryUpdate{{
			EntryID: entry.ID,
			Rank:    *entry.Rank,
			Values:  map[string]membersBinding{attributeID: {Values: members}},
		}},
	}
	_, _, err = c.doRequest(ctx, http.MethodPost, catalogEntriesEndpoint+"/actions/bulk_update", nil, []uhttp.RequestOption{uhttp.WithJSONBody(update)})
	if err != nil {
		return false, fmt.Errorf("baton-incident-io: updating team membership: %w", err)
	}
	verified, err := c.GetTeam(ctx, teamID)
	if err != nil {
		return false, fmt.Errorf("baton-incident-io: verifying team membership: %w", err)
	}
	for _, member := range verified.Members {
		delete(expected, member.ID)
	}
	if len(expected) != 0 || len(verified.Members) != len(members) {
		return false, fmt.Errorf("baton-incident-io: Teams v3 did not return the expected roster after the update")
	}
	return true, nil
}
