package topology

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetClients(ctx context.Context, tenantID, startMs, endMs int64) ([]string, error) {
	clients, err := s.repo.QueryClients(ctx, tenantID, startMs, endMs)
	if err != nil {
		return nil, err
	}
	if clients == nil {
		clients = []string{}
	}
	return clients, nil
}

func (s *Service) GetTopology(ctx context.Context, tenantID, startMs, endMs int64, services []string) (TopologyResponse, error) {
	if len(services) == 0 {
		return TopologyResponse{}, errorcode.ValidationError{Msg: "services is required"}
	}
	rows, err := s.repo.QueryEdges(ctx, tenantID, startMs, endMs, services)
	if err != nil {
		return TopologyResponse{}, err
	}

	if endMs <= startMs {
		return TopologyResponse{}, errorcode.ValidationError{Msg: "endTime must be after startTime"}
	}
	return buildGraph(rows, float64(endMs-startMs)/1000)
}

const (
	kindProducer = "PRODUCER"
	kindConsumer = "CONSUMER"
)

type percentileValues struct {
	p50 *float64
	p95 *float64
	p99 *float64
}

func percentiles(qs []float64, calls uint64) (percentileValues, error) {
	hasData := calls > 0
	p50, err := spanstats.FiniteQuantile(qs, 0, hasData, "kafka.topology.p50Ms")
	if err != nil {
		return percentileValues{}, err
	}
	p95, err := spanstats.FiniteQuantile(qs, 1, hasData, "kafka.topology.p95Ms")
	if err != nil {
		return percentileValues{}, err
	}
	p99, err := spanstats.FiniteQuantile(qs, 2, hasData, "kafka.topology.p99Ms")
	if err != nil {
		return percentileValues{}, err
	}
	return percentileValues{p50: p50, p95: p95, p99: p99}, nil
}

type nodeAgg struct {
	calls   uint64
	errors  uint64
	latency percentileValues
}

type topicLeader struct {
	service string
	calls   uint64
}

type graphData struct {
	producers      map[string]*nodeAgg
	consumers      map[string]*nodeAgg
	consumerMeta   map[string][2]string
	topicProduce   map[string]uint64
	topicProducers map[string]map[string]struct{}
	topicGroups    map[string]map[string]struct{}
	topicLeaders   map[string]topicLeader
	consumeEdges   map[[2]string]uint64
	edges          []StreamEdge
	pathways       []Pathway
}

func newGraphData(size int) *graphData {
	return &graphData{
		producers: map[string]*nodeAgg{}, consumers: map[string]*nodeAgg{},
		consumerMeta: map[string][2]string{}, topicProduce: map[string]uint64{},
		topicProducers: map[string]map[string]struct{}{}, topicGroups: map[string]map[string]struct{}{},
		topicLeaders: map[string]topicLeader{}, consumeEdges: map[[2]string]uint64{},
		edges: make([]StreamEdge, 0, size), pathways: make([]Pathway, 0, size),
	}
}

func (g *graphData) addProducer(row EdgeRow, winSecs float64) {
	g.producers[row.Service] = &nodeAgg{}
	g.topicProduce[row.Topic] += row.CallCount
	addSet(g.topicProducers, row.Topic, row.Service)
	leader, exists := g.topicLeaders[row.Topic]
	if !exists || row.CallCount > leader.calls || (row.CallCount == leader.calls && row.Service < leader.service) {
		g.topicLeaders[row.Topic] = topicLeader{service: row.Service, calls: row.CallCount}
	}
	g.edges = append(g.edges, StreamEdge{
		Source: row.Service, Target: row.Topic, Kind: "produce",
		RatePerSec: float64(row.CallCount) / winSecs,
	})
}

func (g *graphData) addConsumer(row EdgeRow, winSecs float64) {
	key := consumerKey(row)
	g.consumers[key] = &nodeAgg{}
	g.consumerMeta[key] = [2]string{row.Service, row.ConsumerGroup}
	if row.ConsumerGroup != "" {
		addSet(g.topicGroups, row.Topic, row.ConsumerGroup)
	}
	g.consumeEdges[[2]string{row.Topic, row.Service}] += row.CallCount
	g.pathways = append(g.pathways, Pathway{
		Producer: g.topicLeaders[row.Topic].service, Topic: row.Topic,
		Group: row.ConsumerGroup, Consumer: row.Service,
		ProduceRatePerSec: float64(g.topicProduce[row.Topic]) / winSecs,
		ConsumeRatePerSec: float64(row.CallCount) / winSecs,
		ErrorRate:         metrics.Percentage(row.ErrorCount, row.CallCount),
	})
}

// setNode fills a node the edges registered with its stats, which SQL merged
// over all of the node's topics.
func (g *graphData) setNode(row EdgeRow) error {
	nodes, key := g.producers, row.Service
	if row.Kind == kindConsumer {
		nodes, key = g.consumers, consumerKey(row)
	}
	if a, ok := nodes[key]; ok {
		lat, err := percentiles(row.QS, row.CallCount)
		if err != nil {
			return err
		}
		*a = nodeAgg{calls: row.CallCount, errors: row.ErrorCount, latency: lat}
	}
	return nil
}

func consumerKey(row EdgeRow) string {
	return row.Service + "|" + row.ConsumerGroup
}

func buildGraph(rows []EdgeRow, winSecs float64) (TopologyResponse, error) {
	// Producers go first so each pathway can name its topic's leading producer.
	// Classify by span kind: consumer spans may lack a group (e.g. a client's
	// receive span), which must not make them producers.
	graph := newGraphData(len(rows))
	for _, row := range rows {
		if !row.IsNode && row.Kind == kindProducer {
			graph.addProducer(row, winSecs)
		}
	}
	for _, row := range rows {
		if !row.IsNode && row.Kind == kindConsumer {
			graph.addConsumer(row, winSecs)
		}
	}
	for _, row := range rows {
		if row.IsNode {
			if err := graph.setNode(row); err != nil {
				return TopologyResponse{}, err
			}
		}
	}
	for key, calls := range graph.consumeEdges {
		graph.edges = append(graph.edges, StreamEdge{
			Source: key[0], Target: key[1], Kind: "consume",
			RatePerSec: float64(calls) / winSecs,
		})
	}
	return TopologyResponse{
		Producers: producerNodes(graph.producers, winSecs),
		Topics:    topicNodes(graph.topicProduce, graph.topicProducers, graph.topicGroups, winSecs),
		Consumers: consumerNodes(graph.consumers, graph.consumerMeta, winSecs),
		Edges:     graph.edges, Pathways: graph.pathways,
	}, nil
}

func addSet(m map[string]map[string]struct{}, key, val string) {
	if m[key] == nil {
		m[key] = map[string]struct{}{}
	}
	m[key][val] = struct{}{}
}

func producerNodes(m map[string]*nodeAgg, winSecs float64) []ProducerNode {
	out := make([]ProducerNode, 0, len(m))
	for svc, a := range m {
		out = append(out, ProducerNode{
			Service: svc, RatePerSec: float64(a.calls) / winSecs,
			ErrorRate: metrics.Percentage(a.errors, a.calls),
			P50Ms:     a.latency.p50, P95Ms: a.latency.p95, P99Ms: a.latency.p99,
		})
	}
	slices.SortFunc(out, func(a, b ProducerNode) int {
		return cmp.Or(cmp.Compare(b.RatePerSec, a.RatePerSec), strings.Compare(a.Service, b.Service))
	})
	return out
}

func topicNodes(produce map[string]uint64, producers, groups map[string]map[string]struct{}, winSecs float64) []TopicNode {
	seen := map[string]struct{}{}
	for t := range produce {
		seen[t] = struct{}{}
	}
	for t := range groups {
		seen[t] = struct{}{}
	}
	out := make([]TopicNode, 0, len(seen))
	for t := range seen {
		out = append(out, TopicNode{
			Topic: t, RatePerSec: float64(produce[t]) / winSecs,
			ProducerCount: len(producers[t]), ConsumerGroupCount: len(groups[t]),
		})
	}
	slices.SortFunc(out, func(a, b TopicNode) int {
		return cmp.Or(cmp.Compare(b.RatePerSec, a.RatePerSec), strings.Compare(a.Topic, b.Topic))
	})
	return out
}

func consumerNodes(m map[string]*nodeAgg, meta map[string][2]string, winSecs float64) []ConsumerNode {
	out := make([]ConsumerNode, 0, len(m))
	for key, a := range m {
		out = append(out, ConsumerNode{
			Service: meta[key][0], Group: meta[key][1],
			RatePerSec: float64(a.calls) / winSecs,
			ErrorRate:  metrics.Percentage(a.errors, a.calls),
			P50Ms:      a.latency.p50, P95Ms: a.latency.p95, P99Ms: a.latency.p99,
		})
	}
	slices.SortFunc(out, func(a, b ConsumerNode) int {
		return cmp.Or(cmp.Compare(b.RatePerSec, a.RatePerSec), strings.Compare(a.Service, b.Service), strings.Compare(a.Group, b.Group))
	})
	return out
}
