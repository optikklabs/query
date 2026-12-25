package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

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
		if err := os.WriteFile(snapshotPath, append(data, '\n'), 0o600); err != nil {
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
