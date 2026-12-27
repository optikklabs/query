package models

import (
	"github.com/optikklabs/query/internal/modules/logs/filter"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type QueryRequest struct {
	filter.RangeRequest

	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

type QueryResponse struct {
	Results  []Log              `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type FacetsRequest struct {
	filter.RangeRequest
}

type TrendsRequest struct {
	filter.RangeRequest
}

type SuggestRequest = filterutil.SuggestRequest

type Suggestion = filterutil.Suggestion
