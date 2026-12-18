package connector

import (
	"context"
	"io"

	"github.com/conductorone/baton-incident-io/pkg/client"
	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/cli"
	"github.com/conductorone/baton-sdk/pkg/connectorbuilder"
)

type IncidentIo struct {
	TeamMembersAttributeID     string
	apiClient                  *client.APIClient
	skipTeamGrants             bool
	skipBaseRoleResourceType   bool
	skipCustomRoleResourceType bool
}

// ResourceSyncers returns a ResourceSyncerV2 for each resource type that should be synced from the upstream service.
func (d *IncidentIo) ResourceSyncers(ctx context.Context) []connectorbuilder.ResourceSyncerV2 {
	syncers := []connectorbuilder.ResourceSyncerV2{
		NewUserBuilder(d.apiClient, d.skipBaseRoleResourceType, d.skipCustomRoleResourceType),
		NewScheduleBuilder(d.apiClient),
		NewBaseRoleBuilder(d.apiClient),
		NewCustomRoleBuilder(d.apiClient),
	}
	if d.TeamMembersAttributeID != "" {
		teams := NewTeamBuilder(d.apiClient, d.TeamMembersAttributeID)
		teams.skipGrants = d.skipTeamGrants
		syncers = append(syncers, teams)
	}
	return syncers
}

// Asset takes an input AssetRef and attempts to fetch it using the connector's authenticated http client
// It streams a response, always starting with a metadata object, following by chunked payloads for the asset.
func (d *IncidentIo) Asset(ctx context.Context, asset *v2.AssetRef) (string, io.ReadCloser, error) {
	return "", nil, nil
}

// Metadata returns metadata about the connector.
func (d *IncidentIo) Metadata(ctx context.Context) (*v2.ConnectorMetadata, error) {
	return &v2.ConnectorMetadata{
		DisplayName: "Incidents.io connector",
		Description: "sync users and schedules from incidents.io",
	}, nil
}

// Validate is called to ensure that the connector is properly configured. It should exercise any API credentials
// to be sure that they are valid.
func (d *IncidentIo) Validate(ctx context.Context) (annotations.Annotations, error) {
	return nil, nil
}

// New returns a new instance of the connector.
func New(ctx context.Context, accessToken string, opts *cli.ConnectorOpts) (*IncidentIo, error) {
	apiClient := client.NewClient(accessToken, nil)

	// nil opts means no filter, so nothing is skipped.
	skipBaseRoleResourceType := opts != nil && !opts.WillSyncResourceType(BaseRoleResourceTypeID)
	skipCustomRoleResourceType := opts != nil && !opts.WillSyncResourceType(CustomRoleResourceTypeID)

	return &IncidentIo{
		apiClient:                  apiClient,
		skipTeamGrants:             opts != nil && !opts.WillSyncResourceType(userResourceType.Id),
		skipBaseRoleResourceType:   skipBaseRoleResourceType,
		skipCustomRoleResourceType: skipCustomRoleResourceType,
	}, nil
}
