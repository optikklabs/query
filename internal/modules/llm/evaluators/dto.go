package evaluators

import (
	"database/sql"
	"time"

	"github.com/optikklabs/query/internal/shared/sqljson"
)

type Evaluator struct {
	ID             int64            `json:"id"`
	Name           string           `json:"name"`
	ScoreName      string           `json:"scoreName"`
	JudgeModel     string           `json:"judgeModel,omitempty"`
	Target         string           `json:"target"`
	SamplingPct    int              `json:"samplingPct"`
	DataType       string           `json:"dataType"`
	Categories     []string         `json:"categories"`
	PromptTemplate string           `json:"promptTemplate,omitempty"`
	Enabled        bool             `json:"enabled"`
	Analytics      EvaluatorMetrics `json:"analytics"`
	CreatedAtMs    int64            `json:"createdAtMs"`
	UpdatedAtMs    int64            `json:"updatedAtMs"`
}

type EvaluatorMetrics struct {
	Count     int64   `json:"count"`
	MeanValue float64 `json:"meanValue"`
}

type UpsertRequest struct {
	Name           string   `json:"name"`
	ScoreName      string   `json:"scoreName"`
	JudgeModel     string   `json:"judgeModel,omitempty"`
	Target         string   `json:"target,omitempty"`
	SamplingPct    *int     `json:"samplingPct,omitempty"`
	DataType       string   `json:"dataType,omitempty"`
	Categories     []string `json:"categories,omitempty"`
	PromptTemplate string   `json:"promptTemplate,omitempty"`
	Enabled        *bool    `json:"enabled,omitempty"`
}

type evaluatorRow struct {
	ID             int64              `db:"id"`
	Name           string             `db:"name"`
	ScoreName      string             `db:"score_name"`
	JudgeModel     sql.NullString     `db:"judge_model"`
	Target         string             `db:"target"`
	SamplingPct    int                `db:"sampling_pct"`
	DataType       string             `db:"data_type"`
	Categories     sqljson.StringList `db:"categories_json"`
	PromptTemplate sql.NullString     `db:"prompt_template"`
	Enabled        bool               `db:"enabled"`
	CreatedAt      time.Time          `db:"created_at"`
	UpdatedAt      sql.NullTime       `db:"updated_at"`
}
