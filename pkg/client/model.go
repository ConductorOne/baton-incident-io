package client

type UserResponse struct {
	Users []User `json:"users"`
	Meta  Meta   `json:"pagination_meta"`
}

type ScheduleResponse struct {
	Schedule []Schedule `json:"schedules"`
	Meta     Meta       `json:"pagination_meta"`
}

type SingleUserResponse struct {
	User User `json:"user"`
}

type User struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	BaseRole    Role   `json:"base_role"`
	CustomRoles []Role `json:"custom_roles,omitempty"`
}

type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Slug        string `json:"slug"`
}

type Meta struct {
	PageSize int    `json:"page_size"`
	After    string `json:"after"`
}

type Schedule struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	CurrentShifts []CurrentShift `json:"current_shifts"`
	Config        ScheduleConfig `json:"config"`
}

type ScheduleConfig struct {
	Rotation []Rotation `json:"rotations"`
}

type Rotation struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Users []ShiftUser `json:"users"`
}

type ListScheduleResponse struct {
	Schedule []Schedule `json:"schedules"`
}

type CurrentShift struct {
	RotationID string    `json:"rotation_id"`
	User       ShiftUser `json:"user"`
	StartAt    string    `json:"start_at"`
	EndAt      string    `json:"end_at"`
}

type ShiftUser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type TeamsResponse struct {
	Teams []Team `json:"teams"`
	Meta  Meta   `json:"pagination_meta"`
}

type Team struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	CatalogEntry TeamCatalogEntry `json:"catalog_entry"`
	Members      []TeamMember     `json:"members"`
}

type TeamCatalogEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ExternalID string `json:"external_id"`
}

type TeamMember struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type CatalogEntryResponse struct {
	CatalogEntry CatalogEntry `json:"catalog_entry"`
	CatalogType  CatalogType  `json:"catalog_type"`
}

type CatalogEntry struct {
	ID              string                           `json:"id"`
	Name            string                           `json:"name"`
	ExternalID      string                           `json:"external_id,omitempty"`
	Aliases         []string                         `json:"aliases,omitempty"`
	Rank            int                              `json:"rank,omitempty"`
	AttributeValues map[string]CatalogAttributeValue `json:"attribute_values"`
}

type CatalogType struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Schema CatalogSchema `json:"schema"`
}

type CatalogSchema struct {
	Attributes []CatalogAttribute `json:"attributes"`
}

type CatalogAttribute struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Array bool   `json:"array"`
	Mode  string `json:"mode"`
}

type CatalogLiteral struct {
	Literal string `json:"literal"`
}

type CatalogAttributeValue struct {
	ArrayValue []CatalogLiteral `json:"array_value,omitempty"`
}

type UpdateCatalogEntryPayload struct {
	Name             string                           `json:"name"`
	ExternalID       string                           `json:"external_id,omitempty"`
	Aliases          []string                         `json:"aliases,omitempty"`
	Rank             int                              `json:"rank,omitempty"`
	AttributeValues  map[string]CatalogAttributeValue `json:"attribute_values"`
	UpdateAttributes []string                         `json:"update_attributes"`
}
