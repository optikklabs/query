package core

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/nullable"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

// ---------------------------------------------------------------------------
// Repository contract
// ---------------------------------------------------------------------------

type deploymentStore interface {
	ListRows(context.Context, ListRequest) ([]RawDeploymentRow, error)
	ComparisonRow(context.Context, DetailRequest, Context) (RawComparisonRow, error)
	TrafficRows(context.Context, DetailRequest, Context) ([]RawTrafficRow, error)
	ErrorChangeRows(context.Context, DetailRequest, Context) ([]RawErrorChangeRow, error)
	DimensionDiffRows(context.Context, DetailRequest, Context, string) ([]RawDimensionDiffRow, error)
}

// ---------------------------------------------------------------------------
// Service — public API
// ---------------------------------------------------------------------------

type Service struct {
	repo deploymentStore
}

func NewService(repo deploymentStore) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, req ListRequest) (ListResponse, error) {
	rows, err := s.repo.ListRows(ctx, req)
	if err != nil {
		return ListResponse{}, err
	}
	return buildListResponse(rows, req.EndMs)
}

func (s *Service) Compare(ctx context.Context, req DetailRequest) (CompareResponse, error) {
	comparison, err := s.resolveContext(ctx, req)
	if err != nil {
		return CompareResponse{}, err
	}
	row, err := s.repo.ComparisonRow(ctx, req, comparison)
	if err != nil {
		return CompareResponse{}, err
	}
	if comparison.BaselineVersion != nil && row.BaselineRequests == 0 {
		return CompareResponse{}, errorcode.ValidationError{Msg: "baseline version has no traffic in the comparison window"}
	}
	cmpMetrics, err := buildComparisonMetrics(row, comparison.BaselineVersion != nil)
	if err != nil {
		return CompareResponse{}, err
	}
	return CompareResponse{
		Context: comparison,
		Metrics: cmpMetrics,
	}, nil
}

func (s *Service) Traffic(ctx context.Context, req DetailRequest) (TrafficResponse, error) {
	comparison, err := s.resolveContext(ctx, req)
	if err != nil {
		return TrafficResponse{}, err
	}
	rows, err := s.repo.TrafficRows(ctx, req, comparison)
	if err != nil {
		return TrafficResponse{}, err
	}
	return buildTrafficResponse(comparison, rows, req.Version), nil
}

func (s *Service) Errors(ctx context.Context, req DetailRequest) (ErrorChangesResponse, error) {
	comparison, err := s.resolveContext(ctx, req)
	if err != nil {
		return ErrorChangesResponse{}, err
	}
	if comparison.BaselineVersion == nil {
		return ErrorChangesResponse{
			Context:  comparison,
			New:      []ErrorChange{},
			Resolved: []ErrorChange{},
		}, nil
	}
	rows, err := s.repo.ErrorChangeRows(ctx, req, comparison)
	if err != nil {
		return ErrorChangesResponse{}, err
	}
	return buildErrorChangesResponse(comparison, rows), nil
}

func (s *Service) Endpoints(ctx context.Context, req DetailRequest) (DimensionDiffResponse, error) {
	return s.dimensionDiff(ctx, req, "endpoints")
}

func (s *Service) Dependencies(ctx context.Context, req DetailRequest) (DimensionDiffResponse, error) {
	return s.dimensionDiff(ctx, req, "dependencies")
}

func (s *Service) dimensionDiff(
	ctx context.Context,
	req DetailRequest,
	dimension string,
) (DimensionDiffResponse, error) {
	comparison, err := s.resolveContext(ctx, req)
	if err != nil {
		return DimensionDiffResponse{}, err
	}
	rows, err := s.repo.DimensionDiffRows(ctx, req, comparison, dimension)
	if err != nil {
		return DimensionDiffResponse{}, err
	}
	return buildDimensionDiffResponse(comparison, rows)
}

// ---------------------------------------------------------------------------
// Context resolution — determines the comparison window for a deployment
// ---------------------------------------------------------------------------

func (s *Service) resolveContext(ctx context.Context, req DetailRequest) (Context, error) {
	if strings.TrimSpace(req.Service) == "" || strings.TrimSpace(req.Version) == "" {
		return Context{}, errorcode.ValidationError{Msg: "service and version are required"}
	}
	rows, err := s.repo.ListRows(ctx, req.ListRequest)
	if err != nil {
		return Context{}, err
	}
	return findContext(rows, req)
}

func findContext(rows []RawDeploymentRow, req DetailRequest) (Context, error) {
	env := req.Environment
	if !req.EnvironmentSet {
		var matched []string
		for _, row := range rows {
			if row.Service == req.Service && row.Version == req.Version && !slices.Contains(matched, row.Environment) {
				matched = append(matched, row.Environment)
			}
		}
		if len(matched) == 0 {
			return Context{}, errorcode.NotFoundError{Msg: "deployment not found in the selected range"}
		}
		if len(matched) > 1 {
			return Context{}, errorcode.ValidationError{Msg: "multiple environments match; specify --environment"}
		}
		env = matched[0]
	}
	candidates := filterAndSortCandidates(rows, req.Service, env)

	target := slices.IndexFunc(candidates, func(r RawDeploymentRow) bool { return r.Version == req.Version })
	if target < 0 {
		return Context{}, errorcode.NotFoundError{Msg: "deployment not found in the selected range"}
	}

	var prevFirstSeen, nextFirstSeen *time.Time
	if target > 0 {
		prevFirstSeen = &candidates[target-1].FirstSeen
	}
	if target+1 < len(candidates) {
		nextFirstSeen = &candidates[target+1].FirstSeen
	}
	window, err := computeWindow(
		candidates[target].FirstSeen,
		prevFirstSeen,
		nextFirstSeen,
		time.UnixMilli(req.StartMs).UTC(),
		time.UnixMilli(req.EndMs).UTC(),
	)
	if err != nil {
		return Context{}, err
	}

	out := Context{
		Service:     req.Service,
		Environment: env,
		Version:     req.Version,
		FirstSeenMs: candidates[target].FirstSeen.UTC().UnixMilli(),
		Window:      window,
	}
	if target > 0 {
		out.BaselineVersion = new(candidates[target-1].Version)
	}
	return out, nil
}

// filterAndSortCandidates returns rows matching the given service and
// environment, sorted by FirstSeen (ties broken by Version).
func filterAndSortCandidates(rows []RawDeploymentRow, service, environment string) []RawDeploymentRow {
	candidates := make([]RawDeploymentRow, 0, len(rows))
	for _, row := range rows {
		if row.Service == service && row.Environment == environment {
			candidates = append(candidates, row)
		}
	}
	sortByFirstSeen(candidates)
	return candidates
}

// computeWindow builds the comparison window clamped to [pickerStart, pickerEnd].
//
// Current window:  [max(firstSeen, pickerStart), min(nextFirstSeen, pickerEnd)]
// Baseline window: when a previous version exists, uses [max(prevFirstSeen, pickerStart), firstSeen)
//
//	so baseline metrics match the declared baselineVersion. Otherwise mirrors
//	an equal duration immediately before current start.
func computeWindow(firstSeen time.Time, prevFirstSeen, nextFirstSeen *time.Time, pickerStart, pickerEnd time.Time) (Window, error) {
	firstSeen, pickerStart, pickerEnd = firstSeen.UTC(), pickerStart.UTC(), pickerEnd.UTC()
	windowStart := firstSeen
	if pickerStart.After(windowStart) {
		windowStart = pickerStart
	}

	windowEnd := pickerEnd
	if nextFirstSeen != nil && nextFirstSeen.UTC().Before(windowEnd) {
		windowEnd = nextFirstSeen.UTC()
	}

	duration := windowEnd.Sub(windowStart)
	if duration <= 0 {
		return Window{}, errorcode.ValidationError{Msg: "deployment has no comparable traffic window"}
	}

	baselineStart, baselineEnd := windowStart.Add(-duration), windowStart
	if prevFirstSeen != nil {
		prev := prevFirstSeen.UTC()
		if !prev.Before(firstSeen) {
			return Window{}, errorcode.ValidationError{Msg: "baseline deployment has no preceding traffic window"}
		}
		baselineStart, baselineEnd = prev, firstSeen
		if pickerStart.After(baselineStart) {
			baselineStart = pickerStart
		}
	}

	return Window{
		CurrentStartMs:  windowStart.UnixMilli(),
		CurrentEndMs:    windowEnd.UnixMilli(),
		BaselineStartMs: baselineStart.UnixMilli(),
		BaselineEndMs:   baselineEnd.UnixMilli(),
	}, nil
}

// ---------------------------------------------------------------------------
// List response builder
// ---------------------------------------------------------------------------

func buildListResponse(rows []RawDeploymentRow, endMs int64) (ListResponse, error) {
	grouped, environmentSet, serviceSet := groupRowsByKey(rows)

	results := make([]Deployment, 0, len(rows))
	var latest *time.Time
	for _, group := range grouped {
		sortByFirstSeen(group)
		items, groupLatest, err := buildDeploymentGroup(group, endMs)
		if err != nil {
			return ListResponse{}, err
		}
		results = append(results, items...)
		if groupLatest != nil && (latest == nil || groupLatest.After(*latest)) {
			latest = groupLatest
		}
	}
	sortDeploymentResults(results)

	environments := nullable.OrEmpty(slices.Sorted(maps.Keys(environmentSet)))
	return ListResponse{
		Items:        results,
		Environments: environments,
		Summary: ListSummary{
			DeploymentCount:   len(results),
			ServiceCount:      len(serviceSet),
			EnvironmentCount:  len(environments),
			LatestFirstSeenMs: nullable.TimePtrMs(latest),
		},
	}, nil
}

type deploymentKey struct{ service, environment string }

// groupRowsByKey buckets rows by (service, environment) and collects the
// distinct environment and service sets.
func groupRowsByKey(rows []RawDeploymentRow) (
	grouped map[deploymentKey][]RawDeploymentRow,
	environmentSet map[string]struct{},
	serviceSet map[string]struct{},
) {
	grouped = make(map[deploymentKey][]RawDeploymentRow)
	environmentSet = make(map[string]struct{})
	serviceSet = make(map[string]struct{})
	for _, row := range rows {
		key := deploymentKey{row.Service, row.Environment}
		grouped[key] = append(grouped[key], row)
		environmentSet[row.Environment] = struct{}{}
		serviceSet[row.Service] = struct{}{}
	}
	return grouped, environmentSet, serviceSet
}

// buildDeploymentGroup converts a pre-sorted group of raw rows (same service +
// environment) into Deployment response items with delta annotations. Returns
// the latest FirstSeen within the group.
func buildDeploymentGroup(group []RawDeploymentRow, endMs int64) ([]Deployment, *time.Time, error) {
	totalRequests := sumRequests(group)
	items := make([]Deployment, len(group))
	var latest *time.Time

	for i, row := range group {
		p95, err := spanstats.FiniteQuantile(row.QS, 0, row.Requests > 0, "deployments.list.p95Ms")
		if err != nil {
			return nil, nil, err
		}
		items[i] = Deployment{
			Service:       row.Service,
			Environment:   row.Environment,
			Version:       row.Version,
			FirstSeenMs:   row.FirstSeen.UTC().UnixMilli(),
			TimelineEndMs: endMs,
			TrafficShare:  metrics.Percentage(row.Requests, totalRequests),
			RequestCount:  row.Requests,
			ErrorRate:     metrics.Percentage(row.Errors, row.Requests),
			P95Ms:         p95,
		}
		if i+1 < len(group) {
			items[i].TimelineEndMs = group[i+1].FirstSeen.UTC().UnixMilli()
		}
		if i > 0 {
			if err := attachDeltas(&items[i], group[i-1]); err != nil {
				return nil, nil, err
			}
		}
		if latest == nil || row.FirstSeen.After(*latest) {
			value := row.FirstSeen
			latest = &value
		}
	}
	return items, latest, nil
}

// attachDeltas sets PreviousVersion and metric deltas on item relative to
// the previous deployment row in the same group.
func attachDeltas(item *Deployment, previous RawDeploymentRow) error {
	previousVersion := previous.Version
	item.PreviousVersion = &previousVersion
	item.ErrorRateDelta = diffPtr(item.ErrorRate, metrics.Percentage(previous.Errors, previous.Requests))
	previousP95, err := spanstats.FiniteQuantile(previous.QS, 0, previous.Requests > 0, "deployments.previous.p95Ms")
	if err != nil {
		return err
	}
	item.P95DeltaMs = diffPtr(item.P95Ms, previousP95)
	return nil
}

func diffPtr(curr, prev *float64) *float64 {
	if curr == nil || prev == nil {
		return nil
	}
	return new(*curr - *prev)
}

func sumRequests(group []RawDeploymentRow) uint64 {
	var total uint64
	for _, row := range group {
		total += row.Requests
	}
	return total
}

// sortDeploymentResults orders the final result set: newest first, then
// alphabetically by service, environment, and version.
func sortDeploymentResults(results []Deployment) {
	slices.SortStableFunc(results, func(a, b Deployment) int {
		return cmp.Or(
			cmp.Compare(b.FirstSeenMs, a.FirstSeenMs),
			strings.Compare(a.Service, b.Service),
			strings.Compare(a.Environment, b.Environment),
			strings.Compare(a.Version, b.Version),
		)
	})
}

// ---------------------------------------------------------------------------
// Traffic response builder
// ---------------------------------------------------------------------------

func buildTrafficResponse(
	comparison Context,
	rows []RawTrafficRow,
	requestedVersion string,
) TrafficResponse {
	startMs := comparison.Window.BaselineStartMs
	endMs := comparison.Window.CurrentEndMs
	grain := timebucket.DisplayGrain(endMs - startMs)

	versions, buckets, series := timebucket.FillGapsKeyed(
		startMs, endMs, grain, rows,
		func(row RawTrafficRow) string { return row.Version },
		func(row RawTrafficRow) time.Time { return row.BucketAt },
		func(_ time.Time, row RawTrafficRow, ok bool) uint64 {
			if !ok {
				return 0
			}
			return row.Requests
		},
	)

	out := TrafficResponse{
		Context:      comparison,
		TimestampsMs: make([]int64, len(buckets)),
		Series:       make([]TrafficSeries, len(versions)),
	}
	for i, bucket := range buckets {
		out.TimestampsMs[i] = bucket.UnixMilli()
	}
	for i, version := range versions {
		out.Series[i] = TrafficSeries{Version: version, Requests: series[i]}
	}
	sortTrafficSeries(out.Series, requestedVersion)
	return out
}

// sortTrafficSeries places the requested version first, then sorts the rest
// alphabetically.
func sortTrafficSeries(series []TrafficSeries, requestedVersion string) {
	slices.SortStableFunc(series, func(a, b TrafficSeries) int {
		aRequested, bRequested := a.Version == requestedVersion, b.Version == requestedVersion
		switch {
		case aRequested && !bRequested:
			return -1
		case bRequested && !aRequested:
			return 1
		default:
			return strings.Compare(a.Version, b.Version)
		}
	})
}

// ---------------------------------------------------------------------------
// Error changes response builder
// ---------------------------------------------------------------------------

func buildErrorChangesResponse(
	comparison Context,
	rows []RawErrorChangeRow,
) ErrorChangesResponse {
	out := ErrorChangesResponse{
		Context:  comparison,
		New:      make([]ErrorChange, 0, len(rows)),
		Resolved: make([]ErrorChange, 0, len(rows)),
	}
	for _, row := range rows {
		change := ErrorChange(row)
		switch {
		case row.CurrentCount > 0 && row.BaselineCount == 0:
			out.New = append(out.New, change)
		case row.CurrentCount == 0 && row.BaselineCount > 0:
			out.Resolved = append(out.Resolved, change)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Dimension diff response builder
// ---------------------------------------------------------------------------

func buildDimensionDiffResponse(
	comparison Context,
	rows []RawDimensionDiffRow,
) (DimensionDiffResponse, error) {
	hasBaseline := comparison.BaselineVersion != nil
	results := make([]DimensionDiff, len(rows))
	for i, row := range rows {
		current, err := redValues(row.CurrentRequests, row.CurrentErrors, row.CurrentQS, "deployments.diff.current")
		if err != nil {
			return DimensionDiffResponse{}, err
		}
		results[i] = DimensionDiff{Name: row.Name, Current: current}
		if hasBaseline {
			baseline, err := redValues(row.BaselineRequests, row.BaselineErrors, row.BaselineQS, "deployments.diff.baseline")
			if err != nil {
				return DimensionDiffResponse{}, err
			}
			results[i].Baseline = &baseline
			results[i].RequestDelta = new(float64(current.Requests) - float64(baseline.Requests))
			results[i].ErrorRateDelta = diffPtr(current.ErrorRate, baseline.ErrorRate)
			results[i].P95DeltaMs = diffPtr(current.P95Ms, baseline.P95Ms)
		}
	}
	return DimensionDiffResponse{Context: comparison, Items: results}, nil
}

// ---------------------------------------------------------------------------
// Comparison metrics builder
// ---------------------------------------------------------------------------

func buildComparisonMetrics(row RawComparisonRow, hasBaseline bool) (ComparisonMetrics, error) {
	labels := [5]string{"p50Ms", "p75Ms", "p90Ms", "p95Ms", "p99Ms"}
	var curLat, baseLat [5]*float64
	for i, label := range labels {
		var err error
		if curLat[i], err = spanstats.FiniteQuantile(row.CurrentQS, i, row.CurrentRequests > 0, "deployments.compare.current."+label); err != nil {
			return ComparisonMetrics{}, err
		}
		if hasBaseline {
			if baseLat[i], err = spanstats.FiniteQuantile(row.BaselineQS, i, row.BaselineRequests > 0, "deployments.compare.baseline."+label); err != nil {
				return ComparisonMetrics{}, err
			}
		}
	}
	curReqs, baseReqs := new(float64(row.CurrentRequests)), new(float64(row.BaselineRequests))
	curErrs, baseErrs := new(float64(row.CurrentErrors)), new(float64(row.BaselineErrors))
	return ComparisonMetrics{
		Requests:  compareMetric(curReqs, baseReqs, hasBaseline),
		Errors:    compareMetric(curErrs, baseErrs, hasBaseline),
		ErrorRate: compareMetric(metrics.Percentage(row.CurrentErrors, row.CurrentRequests), metrics.Percentage(row.BaselineErrors, row.BaselineRequests), hasBaseline),
		P50Ms:     compareMetric(curLat[0], baseLat[0], hasBaseline),
		P75Ms:     compareMetric(curLat[1], baseLat[1], hasBaseline),
		P90Ms:     compareMetric(curLat[2], baseLat[2], hasBaseline),
		P95Ms:     compareMetric(curLat[3], baseLat[3], hasBaseline),
		P99Ms:     compareMetric(curLat[4], baseLat[4], hasBaseline),
	}, nil
}

func compareMetric(current, baseline *float64, hasBaseline bool) MetricComparison {
	out := MetricComparison{Current: current}
	if !hasBaseline || baseline == nil {
		return out
	}
	out.Baseline = baseline
	out.Delta = diffPtr(current, baseline)
	if out.Delta != nil && *baseline != 0 {
		out.DeltaPercent = new(*out.Delta / *baseline * 100)
	}
	return out
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

func redValues(requests, errors uint64, qs []float64, label string) (REDValues, error) {
	p95, err := spanstats.FiniteQuantile(qs, 0, requests > 0, label+".p95Ms")
	if err != nil {
		return REDValues{}, err
	}
	return REDValues{
		Requests:  requests,
		Errors:    errors,
		ErrorRate: metrics.Percentage(errors, requests),
		P95Ms:     p95,
	}, nil
}

// sortByFirstSeen sorts deployment rows by FirstSeen ascending, breaking ties
// by Version. Used consistently across list and detail flows.
func sortByFirstSeen(rows []RawDeploymentRow) {
	slices.SortStableFunc(rows, func(a, b RawDeploymentRow) int {
		return cmp.Or(a.FirstSeen.Compare(b.FirstSeen), strings.Compare(a.Version, b.Version))
	})
}
