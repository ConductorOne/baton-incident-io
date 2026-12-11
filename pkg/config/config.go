package config

import (
	"github.com/conductorone/baton-sdk/pkg/field"
)

var (
	tokenField = field.StringField(
		"token",
		field.WithDescription("token"),
		field.WithRequired(true),
		field.WithIsSecret(true),
		field.WithDisplayName("Personal access token"),
	)
	teamMembersAttributeField = field.StringField(
		"team-members-attribute-id",
		field.WithDisplayName("Team members attribute ID"),
		field.WithDescription("Enable team membership sync and provisioning using the ID of the writable User array configured as the team's members attribute in incident.io."),
	)
)

var configFields = []field.SchemaField{tokenField, teamMembersAttributeField}

//go:generate go run ./gen

// Config represents the configuration for the baton-incident-io connector.
var Config = field.NewConfiguration(
	configFields,
	field.WithConnectorDisplayName("Incident.io"),
	field.WithHelpUrl("/docs/baton/incident-io"),
	field.WithIconUrl("/static/app-icons/incident-io.svg"),
)
