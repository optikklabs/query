package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/optikklabs/query/internal/modules/infrastructure/hosts"
	"github.com/optikklabs/query/internal/modules/llm/scores"
	logsshared "github.com/optikklabs/query/internal/modules/logs/shared"
	issues "github.com/optikklabs/query/internal/modules/services/errors/groups"
	red "github.com/optikklabs/query/internal/modules/services/redfleet/fleet"
)

// Shared with web decoder tests; regenerate from real response types.
func TestWireSnapshot(t *testing.T) {
	raw, err := json.MarshalIndent(map[string]any{
		"scores":  []scores.ScoreSummary{{Name: "quality", DataType: "numeric", Count: 2, Mean: new(3.0)}, {Name: "quality", DataType: "boolean", Count: 2, TrueRate: new(0.5)}, {Name: "quality", DataType: "categorical", Count: 2, Categories: map[string]uint64{"good": 1, "bad": 1}}},
		"error":   issues.ErrorLatestOccurrence{HTTPStatus: new(uint16(503)), TimestampMs: 1700000000123},
		"service": red.ServiceREDMetric{ServiceName: "api", P95Ms: new(12.5)},
		"host":    hosts.Host{Host: "node", Mem: new(0.0), LastSeenMs: new(int64(1700000000123)), Status: "healthy"},
		"log":     logsshared.Log{TimestampMs: 1700000000123, SeverityText: "ERROR", SeverityBucket: 4, AttributesString: map[string]string{"key": "value"}, AttributesNumber: map[string]float64{"n": 1.5}, AttributesBool: map[string]bool{"ok": true}},
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "wire.json")
	if os.Getenv("UPDATE_CONTRACT") == "1" {
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(bytes.TrimSpace(want), raw) {
		t.Fatal("wire contract changed, regenerate with UPDATE_CONTRACT=1 and sync web", err)
	}
}
