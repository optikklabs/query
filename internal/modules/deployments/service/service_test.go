package service

import (
	"testing"
	"time"

	"github.com/optikklabs/query/internal/modules/deployments/models"
)

var (
	t0 = time.Date(2026, 7, 30, 22, 0, 0, 0, time.UTC)
	t1 = t0.Add(1 * time.Hour) // next deployment at T0+1h
	t2 = t0.Add(2 * time.Hour) // picker end or third deploy
)

func ms(t time.Time) int64 { return t.UnixMilli() }

func makeRows(versions ...struct {
	version   string
	firstSeen time.Time
}) []models.RawDeploymentRow {
	rows := make([]models.RawDeploymentRow, len(versions))
	for i, v := range versions {
		rows[i] = models.RawDeploymentRow{
			Service:     "svc",
			Environment: "prod",
			Version:     v.version,
			FirstSeen:   v.firstSeen,
		}
	}
	return rows
}

func ver(version string, firstSeen time.Time) struct {
	version   string
	firstSeen time.Time
} {
	return struct {
		version   string
		firstSeen time.Time
	}{version, firstSeen}
}

func TestFindContext_PickerClampsWindowStart(t *testing.T) {
	// Deployment v1.0 at T0, v1.1 at T1. Picker range starts at T0+30m.
	// The current window should be [T0+30m, T1], not [T0, T1].
	rows := makeRows(ver("1.0.0", t0), ver("1.1.0", t1))
	pickerStart := t0.Add(30 * time.Minute)

	req := models.DetailRequest{
		ListRequest: models.ListRequest{
			TenantID: 1,
			StartMs:  ms(pickerStart),
			EndMs:    ms(t2),
		},
		Service:        "svc",
		Version:        "1.0.0",
		Environment:    "prod",
		EnvironmentSet: true,
	}

	ctx, err := findContext(rows, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.Window.CurrentStartMs != ms(pickerStart) {
		t.Errorf("CurrentStartMs = %d, want %d", ctx.Window.CurrentStartMs, ms(pickerStart))
	}
	if ctx.Window.CurrentEndMs != ms(t1) {
		t.Errorf("CurrentEndMs = %d, want %d", ctx.Window.CurrentEndMs, ms(t1))
	}

	// Baseline should mirror: 30 min before pickerStart
	expectedDuration := t1.Sub(pickerStart) // 30 min
	expectedBaselineStart := pickerStart.Add(-expectedDuration)
	if ctx.Window.BaselineStartMs != ms(expectedBaselineStart) {
		t.Errorf("BaselineStartMs = %d, want %d", ctx.Window.BaselineStartMs, ms(expectedBaselineStart))
	}
	if ctx.Window.BaselineEndMs != ms(pickerStart) {
		t.Errorf("BaselineEndMs = %d, want %d", ctx.Window.BaselineEndMs, ms(pickerStart))
	}
}

func TestFindContext_PickerBeforeFirstSeen(t *testing.T) {
	// Picker starts before the deployment — window should start at FirstSeen.
	rows := makeRows(ver("1.0.0", t0), ver("1.1.0", t1))
	pickerStart := t0.Add(-1 * time.Hour) // 1h before first seen

	req := models.DetailRequest{
		ListRequest: models.ListRequest{
			TenantID: 1,
			StartMs:  ms(pickerStart),
			EndMs:    ms(t2),
		},
		Service:        "svc",
		Version:        "1.0.0",
		Environment:    "prod",
		EnvironmentSet: true,
	}

	ctx, err := findContext(rows, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Window start should be FirstSeen (not picker start which is earlier)
	if ctx.Window.CurrentStartMs != ms(t0) {
		t.Errorf("CurrentStartMs = %d, want %d", ctx.Window.CurrentStartMs, ms(t0))
	}
	if ctx.Window.CurrentEndMs != ms(t1) {
		t.Errorf("CurrentEndMs = %d, want %d", ctx.Window.CurrentEndMs, ms(t1))
	}
}

func TestFindContext_LastDeploymentUsesPickerEnd(t *testing.T) {
	// Only one deployment, no next deployment — window end should be pickerEnd.
	rows := makeRows(ver("1.0.0", t0))
	pickerEnd := t0.Add(15 * time.Minute)

	req := models.DetailRequest{
		ListRequest: models.ListRequest{
			TenantID: 1,
			StartMs:  ms(t0),
			EndMs:    ms(pickerEnd),
		},
		Service:        "svc",
		Version:        "1.0.0",
		Environment:    "prod",
		EnvironmentSet: true,
	}

	ctx, err := findContext(rows, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.Window.CurrentStartMs != ms(t0) {
		t.Errorf("CurrentStartMs = %d, want %d", ctx.Window.CurrentStartMs, ms(t0))
	}
	if ctx.Window.CurrentEndMs != ms(pickerEnd) {
		t.Errorf("CurrentEndMs = %d, want %d", ctx.Window.CurrentEndMs, ms(pickerEnd))
	}

	// Baseline: 15 min before T0
	expectedBaselineStart := t0.Add(-15 * time.Minute)
	if ctx.Window.BaselineStartMs != ms(expectedBaselineStart) {
		t.Errorf("BaselineStartMs = %d, want %d", ctx.Window.BaselineStartMs, ms(expectedBaselineStart))
	}
}

func TestFindContext_NotFound(t *testing.T) {
	rows := makeRows(ver("1.0.0", t0))

	req := models.DetailRequest{
		ListRequest:    models.ListRequest{TenantID: 1, StartMs: ms(t0), EndMs: ms(t2)},
		Service:        "svc",
		Version:        "2.0.0", // doesn't exist
		Environment:    "prod",
		EnvironmentSet: true,
	}

	_, err := findContext(rows, req)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestFindContext_NoTrafficWindow(t *testing.T) {
	// Picker range ends at or before FirstSeen — no valid window.
	rows := makeRows(ver("1.0.0", t0))

	req := models.DetailRequest{
		ListRequest: models.ListRequest{
			TenantID: 1,
			StartMs:  ms(t0.Add(-1 * time.Hour)),
			EndMs:    ms(t0), // ends exactly at FirstSeen
		},
		Service:        "svc",
		Version:        "1.0.0",
		Environment:    "prod",
		EnvironmentSet: true,
	}

	_, err := findContext(rows, req)
	if err == nil {
		t.Fatal("expected validation error for zero-duration window, got nil")
	}
}

func TestFindContext_BaselineVersion(t *testing.T) {
	rows := makeRows(
		ver("1.0.0", t0),
		ver("1.1.0", t1),
	)

	req := models.DetailRequest{
		ListRequest:    models.ListRequest{TenantID: 1, StartMs: ms(t0), EndMs: ms(t2)},
		Service:        "svc",
		Version:        "1.1.0",
		Environment:    "prod",
		EnvironmentSet: true,
	}

	ctx, err := findContext(rows, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.BaselineVersion == nil {
		t.Fatal("expected BaselineVersion to be set")
	}
	if *ctx.BaselineVersion != "1.0.0" {
		t.Errorf("BaselineVersion = %q, want %q", *ctx.BaselineVersion, "1.0.0")
	}
	if ctx.Window.BaselineStartMs != ms(t0) || ctx.Window.BaselineEndMs != ms(t1) {
		t.Errorf("baseline window = [%d, %d), want [%d, %d)", ctx.Window.BaselineStartMs, ctx.Window.BaselineEndMs, ms(t0), ms(t1))
	}
}

func TestFindContext_NoBaseline(t *testing.T) {
	// First deployment has no baseline.
	rows := makeRows(ver("1.0.0", t0))

	req := models.DetailRequest{
		ListRequest:    models.ListRequest{TenantID: 1, StartMs: ms(t0), EndMs: ms(t2)},
		Service:        "svc",
		Version:        "1.0.0",
		Environment:    "prod",
		EnvironmentSet: true,
	}

	ctx, err := findContext(rows, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.BaselineVersion != nil {
		t.Errorf("expected nil BaselineVersion, got %q", *ctx.BaselineVersion)
	}
}

func TestComputeWindow_ClampsBothEnds(t *testing.T) {
	firstSeen := t0
	next := t0.Add(2 * time.Hour)

	// Picker is [T0+30m, T0+90m] — narrower than [firstSeen, next]
	pickerStart := t0.Add(30 * time.Minute)
	pickerEnd := t0.Add(90 * time.Minute)

	w, err := computeWindow(firstSeen, nil, &next, pickerStart, pickerEnd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if w.CurrentStartMs != ms(pickerStart) {
		t.Errorf("CurrentStartMs = %d, want %d", w.CurrentStartMs, ms(pickerStart))
	}
	if w.CurrentEndMs != ms(pickerEnd) {
		t.Errorf("CurrentEndMs = %d, want %d", w.CurrentEndMs, ms(pickerEnd))
	}

	duration := pickerEnd.Sub(pickerStart) // 60 min
	if w.BaselineStartMs != ms(pickerStart.Add(-duration)) {
		t.Errorf("BaselineStartMs = %d, want %d", w.BaselineStartMs, ms(pickerStart.Add(-duration)))
	}
	if w.BaselineEndMs != ms(pickerStart) {
		t.Errorf("BaselineEndMs = %d, want %d", w.BaselineEndMs, ms(pickerStart))
	}
}

func TestComputeWindow_NilNextFirstSeen(t *testing.T) {
	w, err := computeWindow(t0, nil, nil, t0, t0.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.CurrentEndMs != ms(t0.Add(30*time.Minute)) {
		t.Errorf("CurrentEndMs = %d, want %d", w.CurrentEndMs, ms(t0.Add(30*time.Minute)))
	}
}

func TestComputeWindow_ZeroDuration(t *testing.T) {
	// pickerEnd == firstSeen → zero duration → error
	_, err := computeWindow(t0, nil, nil, t0, t0)
	if err == nil {
		t.Fatal("expected error for zero-duration window")
	}
}
