package topology

import (
	"context"

	"golang.org/x/sync/errgroup"

	topo "github.com/optikklabs/query/internal/shared/topology"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetTopology(ctx context.Context, tenantID, startMs, endMs int64, focusService string) (topo.TopologyResponse, error) {
	var (
		nodeRows []nodeAggRow
		edgeRows []edgeAggRow
	)

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		rows, err := s.repo.GetNodes(gctx, tenantID, startMs, endMs)
		if err != nil {
			return err
		}
		nodeRows = rows
		return nil
	})
	g.Go(func() error {
		rows, err := s.repo.GetEdges(gctx, tenantID, startMs, endMs, focusService)
		if err != nil {
			return err
		}
		edgeRows = rows
		return nil
	})
	if err := g.Wait(); err != nil {
		return topo.TopologyResponse{}, err
	}

	graph := topo.BuildGraph(nodeAggsFromRows(nodeRows), edgeAggsFromRows(edgeRows))
	nodes, edges := graph.Nodes, graph.Edges

	if focusService != "" {
		nodes, edges = filterNeighborhood(nodes, edges, focusService)
	}

	return topo.TopologyResponse{Nodes: nodes, Edges: edges}, nil
}

func nodeAggsFromRows(rows []nodeAggRow) []topo.NodeAgg {
	out := make([]topo.NodeAgg, len(rows))
	for i, r := range rows {
		out[i] = topo.NodeAgg{
			Service:      r.ServiceName,
			RequestCount: int64(r.RequestCount),
			ErrorCount:   int64(r.ErrorCount),
			P50Ms:        r.P50Ms,
			P95Ms:        r.P95Ms,
			P99Ms:        r.P99Ms,
		}
	}
	return out
}

func edgeAggsFromRows(rows []edgeAggRow) []topo.EdgeAgg {
	out := make([]topo.EdgeAgg, len(rows))
	for i, r := range rows {
		out[i] = topo.EdgeAgg{
			Source:     r.Source,
			Target:     r.Target,
			CallCount:  int64(r.CallCount),
			ErrorCount: int64(r.ErrorCount),
			P50Ms:      r.P50Ms,
			P95Ms:      r.P95Ms,
		}
	}
	return out
}

func filterNeighborhood(nodes []topo.ServiceNode, edges []topo.ServiceEdge, focus string) ([]topo.ServiceNode, []topo.ServiceEdge) {
	keep := map[string]struct{}{focus: {}}
	keepEdges := make([]topo.ServiceEdge, 0, len(edges))
	for _, e := range edges {
		if e.Source == focus || e.Target == focus {
			keepEdges = append(keepEdges, e)
			keep[e.Source] = struct{}{}
			keep[e.Target] = struct{}{}
		}
	}
	keepNodes := make([]topo.ServiceNode, 0, len(keep))
	for _, n := range nodes {
		if _, ok := keep[n.Name]; ok {
			keepNodes = append(keepNodes, n)
		}
	}
	return keepNodes, keepEdges
}
