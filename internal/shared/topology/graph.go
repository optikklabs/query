package topology

import "github.com/optikklabs/query/internal/shared/metrics"

const (
	unhealthyErrorRate = 5.0
	degradedErrorRate  = 1.0
)

type NodeAgg struct {
	Service      string
	RequestCount int64
	ErrorCount   int64
	P50Ms        float64
	P95Ms        float64
	P99Ms        float64
}

type EdgeAgg struct {
	Source     string
	Target     string
	CallCount  int64
	ErrorCount int64
	P50Ms      float64
	P95Ms      float64
}

func BuildGraph(nodeAggs []NodeAgg, edgeAggs []EdgeAgg) TopologyResponse {
	nodes := buildNodes(nodeAggs)
	edges := buildEdges(edgeAggs)
	nodes = addMissingEdgeNodes(nodes, edges)
	return TopologyResponse{Nodes: nodes, Edges: edges}
}

func buildNodes(rows []NodeAgg) []ServiceNode {
	out := make([]ServiceNode, 0, len(rows))
	for _, r := range rows {
		errRate := metrics.Percentage(r.ErrorCount, r.RequestCount)
		out = append(out, ServiceNode{
			Name:         r.Service,
			RequestCount: r.RequestCount,
			ErrorCount:   r.ErrorCount,
			ErrorRate:    errRate,
			P50LatencyMs: r.P50Ms,
			P95LatencyMs: r.P95Ms,
			P99LatencyMs: new(r.P99Ms),
			Health:       classifyHealth(errRate),
		})
	}
	return out
}

func buildEdges(rows []EdgeAgg) []ServiceEdge {
	out := make([]ServiceEdge, 0, len(rows))
	for _, r := range rows {
		errRate := metrics.Percentage(r.ErrorCount, r.CallCount)
		out = append(out, ServiceEdge{
			Source:       r.Source,
			Target:       r.Target,
			CallCount:    r.CallCount,
			ErrorCount:   r.ErrorCount,
			ErrorRate:    errRate,
			P50LatencyMs: r.P50Ms,
			P95LatencyMs: r.P95Ms,
		})
	}
	return out
}

func classifyHealth(errRate *float64) string {
	if errRate == nil {
		return HealthHealthy
	}
	switch {
	case *errRate > unhealthyErrorRate:
		return HealthUnhealthy
	case *errRate > degradedErrorRate:
		return HealthDegraded
	default:
		return HealthHealthy
	}
}

func addMissingEdgeNodes(nodes []ServiceNode, edges []ServiceEdge) []ServiceNode {
	index := make(map[string]int, len(nodes))
	for i, n := range nodes {
		index[n.Name] = i
	}
	synthesized := map[string]int{}
	ensure := func(name string) {
		if _, ok := index[name]; !ok {
			index[name], synthesized[name] = len(nodes), len(nodes)
			nodes = append(nodes, ServiceNode{Name: name, Health: HealthHealthy})
		}
	}
	for _, e := range edges {
		ensure(e.Source)
		ensure(e.Target)
		if idx, ok := synthesized[e.Target]; ok {
			n, prev := &nodes[idx], nodes[idx].RequestCount
			n.RequestCount, n.ErrorCount = prev+e.CallCount, n.ErrorCount+e.ErrorCount
			if n.RequestCount > 0 {
				n.P50LatencyMs = (n.P50LatencyMs*float64(prev) + e.P50LatencyMs*float64(e.CallCount)) / float64(n.RequestCount)
			}
			n.P95LatencyMs = max(n.P95LatencyMs, e.P95LatencyMs)
			n.ErrorRate = metrics.Percentage(n.ErrorCount, n.RequestCount)
			n.Health = classifyHealth(n.ErrorRate)
		}
	}
	return nodes
}
