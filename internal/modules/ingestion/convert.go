package ingestion

import (
	ingestionv1 "github.com/optikklabs/proto/gen/go/optikk/query/ingestion/v1"
	"github.com/optikklabs/query/internal/modules/ingestion/core"
)

func toProtoOverview(o core.OverviewResponse) *ingestionv1.OverviewResponse {
	byType := make([]*ingestionv1.TypeShare, len(o.Summary.ByType))
	for i, t := range o.Summary.ByType {
		byType[i] = &ingestionv1.TypeShare{
			Type:     t.Type,
			Label:    t.Label,
			Records:  t.Records,
			Pct:      t.Pct,
			Bytes:    t.Bytes,
			BytesPct: t.BytesPct,
		}
	}
	lines := make([]*ingestionv1.CostLine, len(o.Cost.Lines))
	for i, l := range o.Cost.Lines {
		lines[i] = &ingestionv1.CostLine{
			Category: l.Category,
			Unit:     l.Unit,
			Quantity: l.Quantity,
			Rate:     l.Rate,
			Cost:     l.Cost,
		}
	}
	services := make([]*ingestionv1.ServiceRow, len(o.Services.Services))
	for i, s := range o.Services.Services {
		services[i] = &ingestionv1.ServiceRow{
			Name:       s.Name,
			Env:        s.Env,
			Logs:       s.Logs,
			Spans:      s.Spans,
			Timeseries: s.Timeseries,
			Total:      s.Total,
			Bytes:      s.Bytes,
			Pct:        s.Pct,
			BytesPct:   s.BytesPct,
			DeltaPct:   s.DeltaPct,
			Spark:      s.Spark,
			ByteSpark:  s.ByteSpark,
		}
	}
	return &ingestionv1.OverviewResponse{
		ReceiptStartMs:      o.ReceiptStartMs,
		ReceiptEndMs:        o.ReceiptEndMs,
		PriorReceiptStartMs: o.PriorReceiptStartMs,
		Summary: &ingestionv1.SummaryResponse{
			Totals: &ingestionv1.SignalTotals{
				Logs:             o.Summary.Totals.Logs,
				Spans:            o.Summary.Totals.Spans,
				MetricDatapoints: o.Summary.Totals.MetricDatapoints,
				Records:          o.Summary.Totals.Records,
				LogsBytes:        o.Summary.Totals.LogsBytes,
				SpansBytes:       o.Summary.Totals.SpansBytes,
				MetricBytes:      o.Summary.Totals.MetricBytes,
				Bytes:            o.Summary.Totals.Bytes,
			},
			ActiveTimeseries:       o.Summary.ActiveTimeseries,
			TopCardinalityMetric:   &ingestionv1.TopMetric{Name: o.Summary.TopCardinalityMetric.Name, Timeseries: o.Summary.TopCardinalityMetric.Timeseries},
			DailyAverage:           o.Summary.DailyAverage,
			DailyAverageBytes:      o.Summary.DailyAverageBytes,
			Peak:                   &ingestionv1.PeakDay{Date: o.Summary.Peak.Date, Records: o.Summary.Peak.Records, Bytes: o.Summary.Peak.Bytes},
			DaysElapsed:            int32(o.Summary.DaysElapsed),
			DaysInMonth:            int32(o.Summary.DaysInMonth),
			CommitmentRecords:      o.Summary.CommitmentRecords,
			CommitmentBytes:        o.Summary.CommitmentBytes,
			CommitmentUsedPct:      o.Summary.CommitmentUsedPct,
			CommitmentUsedBytesPct: o.Summary.CommitmentUsedBytesPct,
			ByType:                 byType,
		},
		Cost: &ingestionv1.CostResponse{
			Currency:    o.Cost.Currency,
			Lines:       lines,
			CurrentCost: o.Cost.CurrentCost,
			DaysElapsed: int32(o.Cost.DaysElapsed),
			DaysInMonth: int32(o.Cost.DaysInMonth),
		},
		TimeseriesByType:    toProtoSeries(o.TimeseriesByType),
		TimeseriesByService: toProtoSeries(o.TimeseriesByService),
		Services: &ingestionv1.ServicesResponse{
			Services:         services,
			TotalServices:    int32(o.Services.TotalServices),
			TopSharePct:      o.Services.TopSharePct,
			TopShareBytesPct: o.Services.TopShareBytesPct,
		},
	}
}

func toProtoSeries(t core.TimeseriesResponse) *ingestionv1.TimeseriesResponse {
	series := make([]*ingestionv1.TimeseriesSeries, len(t.Series))
	for i, s := range t.Series {
		series[i] = &ingestionv1.TimeseriesSeries{
			Id:       s.ID,
			Label:    s.Label,
			Data:     s.Data,
			ByteData: s.ByteData,
		}
	}
	return &ingestionv1.TimeseriesResponse{
		GroupBy: t.GroupBy,
		Dates:   t.Dates,
		Series:  series,
	}
}
