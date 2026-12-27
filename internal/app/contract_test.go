package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	infra "github.com/optikklabs/query/internal/modules/infrastructure/models"
	"github.com/optikklabs/query/internal/modules/llm/scores"
	logs "github.com/optikklabs/query/internal/modules/logs/models"
	issues "github.com/optikklabs/query/internal/modules/services/errors/models"
	red "github.com/optikklabs/query/internal/modules/services/redfleet/models"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type apiContract struct {
	Routes      []string `json:"routes"`
	ValidAttrOp []string `json:"validAttrOps"`
}

func buildContract() (apiContract, error) {
	r := chi.NewRouter()
	r.Route(httputil.APIV1Base, func(r chi.Router) {
		for _, mod := range configuredModules(&Infra{}) {
			mod.RegisterRoutes(r)
		}
	})

	routeSet := map[string]struct{}{}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routeSet[method+" "+route] = struct{}{}
		return nil
	})
	if err != nil {
		return apiContract{}, err
	}

	routes := make([]string, 0, len(routeSet))
	for rt := range routeSet {
		routes = append(routes, rt)
	}
	sort.Strings(routes)

	ops := make([]string, 0, len(filterutil.ValidAttrOps))
	for op := range filterutil.ValidAttrOps {
		ops = append(ops, op)
	}
	sort.Strings(ops)

	return apiContract{Routes: routes, ValidAttrOp: ops}, nil
}

func TestContractSnapshot(t *testing.T) {
	got, err := buildContract()
	if err != nil {
		t.Fatalf("buildContract: %v", err)
	}

	snapshotPath := filepath.Join("..", "..", "contract.json")
	if os.Getenv("UPDATE_CONTRACT") == "1" {
		data, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatalf("marshal contract: %v", err)
		}
		if err := os.WriteFile(snapshotPath, append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write contract.json: %v", err)
		}
		return
	}

	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("read contract.json (run UPDATE_CONTRACT=1 go test ./internal/app): %v", err)
	}
	var want apiContract
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("unmarshal contract.json: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("contract.json drifted from live routes/ValidAttrOps; re-run with UPDATE_CONTRACT=1 and sync to optikk\ngot %d routes / %d ops, want %d routes / %d ops",
			len(got.Routes), len(got.ValidAttrOp), len(want.Routes), len(want.ValidAttrOp))
	}
}

// Shared with the web and CLI decoder tests. Generate from real response types.
func TestWireSnapshot(t *testing.T) {
	raw, err := json.MarshalIndent(map[string]any{
		"scores":  []scores.ScoreSummary{{Name: "quality", DataType: "numeric", Count: 2, Mean: new(3.0)}, {Name: "quality", DataType: "boolean", Count: 2, TrueRate: new(0.5)}, {Name: "quality", DataType: "categorical", Count: 2, Categories: map[string]uint64{"good": 1, "bad": 1}}},
		"error":   issues.ErrorLatestOccurrence{HTTPStatus: new(uint16(503)), TimestampMs: 1700000000123},
		"service": red.ServiceREDMetric{ServiceName: "api", P95Ms: new(12.5)},
		"host":    infra.Host{Host: "node", Mem: new(0.0), LastSeenMs: new(int64(1700000000123)), Status: "healthy"},
		"log":     logs.Log{TimestampMs: 1700000000123, SeverityText: "ERROR", SeverityBucket: 4, AttributesString: map[string]string{"key": "value"}, AttributesNumber: map[string]float64{"n": 1.5}, AttributesBool: map[string]bool{"ok": true}},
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
		t.Fatal("wire contract changed, regenerate with UPDATE_CONTRACT=1 and sync web and CLI", err)
	}
}
