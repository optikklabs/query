package core

import (
	"errors"
	"testing"
	"time"

	"github.com/optikklabs/query/internal/shared/errorcode"
)

func TestFindContextEnvironmentResolution(t *testing.T) {
	base := time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC)
	req := DetailRequest{
		ListRequest: ListRequest{
			StartMs: base.Add(-time.Hour).UnixMilli(),
			EndMs:   base.Add(time.Hour).UnixMilli(),
		},
		Service: "api",
		Version: "1.0.0",
	}

	rows := []RawDeploymentRow{
		{Service: "api", Environment: "", Version: "1.0.0", FirstSeen: base},
	}
	got, err := findContext(rows, req)
	if err != nil {
		t.Fatalf("unambiguous omitted env failed: %v", err)
	}
	if got.Environment != "" {
		t.Fatalf("got env %q, want empty", got.Environment)
	}

	ambig := []RawDeploymentRow{
		{Service: "api", Environment: "staging", Version: "1.0.0", FirstSeen: base},
		{Service: "api", Environment: "prod", Version: "1.0.0", FirstSeen: base},
	}
	if _, err := findContext(ambig, req); err == nil || !errors.As(err, new(errorcode.ValidationError)) {
		t.Fatalf("expected ValidationError for ambiguous env, got %v", err)
	}

	req.Environment = "prod"
	req.EnvironmentSet = true
	got, err = findContext(ambig, req)
	if err != nil || got.Environment != "prod" {
		t.Fatalf("explicit env got (%+v, %v), want prod", got, err)
	}
}
