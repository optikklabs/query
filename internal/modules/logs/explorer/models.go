package explorer

import (
	"time"

	"github.com/optikklabs/query/internal/modules/logs/shared"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type QueryRequest struct {
	shared.RangeRequest

	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

type QueryResponse struct {
	Results  []shared.Log       `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type SuggestRequest = filterutil.SuggestRequest

type Suggestion = filterutil.Suggestion

type Cursor struct {
	Timestamp time.Time `json:"ts"`
	LogID     string    `json:"lid"`
}
