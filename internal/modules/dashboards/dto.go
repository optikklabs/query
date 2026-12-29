package dashboards

import "encoding/json"

type CreatePageRequest struct {
	Widgets     []CreateWidgetRequest `json:"widgets,omitempty"`
	Name        string                `json:"name"`
	Description string                `json:"description,omitempty"`
	Icon        string                `json:"icon,omitempty"`
	IconColor   string                `json:"iconColor,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	IsFavorite  bool                  `json:"isFavorite"`
}

// Missing and null fields are unchanged. Empty strings and lists explicitly clear values.
type UpdatePageRequest struct {
	Name        *string   `json:"name,omitempty"`
	Description *string   `json:"description,omitempty"`
	Icon        *string   `json:"icon,omitempty"`
	IconColor   *string   `json:"iconColor,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
	IsFavorite  *bool     `json:"isFavorite,omitempty"`
}

type CreateWidgetRequest struct {
	Spec     json.RawMessage `json:"spec"`
	Position int             `json:"position"`
}

type UpdateWidgetRequest = CreateWidgetRequest

type ListPagesQuery struct {
	ByName      bool
	OwnerID     *int64
	IncludeTags bool
	Search      string
	Favorite    bool
	Tag         string
	Limit       int
	Cursor      string
}
