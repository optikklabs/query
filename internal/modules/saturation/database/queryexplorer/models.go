package queryexplorer

import "github.com/optikklabs/query/internal/shared/contracts"

type SlowQueryPattern struct {
	QueryHash      string   `json:"queryHash"`
	QueryText      string   `json:"queryText"`
	DBSystem       string   `json:"dbSystem"`
	CollectionName string   `json:"collectionName"`
	P50Ms          *float64 `json:"p50Ms"`
	P95Ms          *float64 `json:"p95Ms"`
	P99Ms          *float64 `json:"p99Ms"`
	CallCount      int64    `json:"callCount"`
	ErrorCount     int64    `json:"errorCount"`
}

type QueryPatternsPage struct {
	Results  []SlowQueryPattern `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}
