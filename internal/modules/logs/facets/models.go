package facets

import "github.com/optikklabs/query/internal/modules/logs/shared"

type FacetsRequest struct {
	shared.RangeRequest
}

type FacetValue struct {
	Value string `json:"value"`
	Count uint64 `json:"count"`
}

type Facets struct {
	Severity    []string     `json:"severity"`
	Service     []FacetValue `json:"service"`
	Host        []FacetValue `json:"host"`
	Pod         []FacetValue `json:"pod"`
	Environment []FacetValue `json:"environment"`
}
