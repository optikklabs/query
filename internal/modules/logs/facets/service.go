package facets

import (
	"context"

	"github.com/optikklabs/query/internal/modules/logs/shared"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Facets(ctx context.Context, f shared.Filters) (Facets, error) {
	rows, err := s.repo.Facets(ctx, f)
	if err != nil {
		return Facets{}, err
	}
	fc := Facets{
		Severity:    []string{},
		Service:     []FacetValue{},
		Host:        []FacetValue{},
		Pod:         []FacetValue{},
		Environment: []FacetValue{},
	}
	for _, r := range rows {
		fv := FacetValue{Value: r.Value, Count: r.Count}
		switch r.Dim {
		case "severity":
			fc.Severity = append(fc.Severity, r.Value)
		case "service":
			fc.Service = append(fc.Service, fv)
		case "host":
			fc.Host = append(fc.Host, fv)
		case "pod":
			fc.Pod = append(fc.Pod, fv)
		case "environment":
			fc.Environment = append(fc.Environment, fv)
		}
	}
	return fc, nil
}
