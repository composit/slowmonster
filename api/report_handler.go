package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// CreateReport stores a new report definition for the calling user.
func (s *Server) CreateReport(ctx context.Context, req *CreateReportRequest) (*Report, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	if err = reports.ValidateName(req.GetName()); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}

	if len(req.GetEntries()) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "report must have at least one entry")
	}

	entries := make([]reports.Entry, 0, len(req.GetEntries()))
	for _, pe := range req.GetEntries() {
		ie, errConv := protoEntryToInternal(pe)
		if errConv != nil {
			return nil, status.Errorf(codes.InvalidArgument, "%v", errConv)
		}

		entries = append(entries, ie)
	}

	rep, err := reports.Create(ctx, userID, req.GetName(), entries)
	if err != nil {
		switch {
		case errors.Is(err, reports.ErrTicketNotOwned):
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		case errors.Is(err, reports.ErrDuplicateName):
			return nil, status.Errorf(codes.AlreadyExists, "%v", err)
		}

		return nil, fmt.Errorf("creating report: %w", err)
	}

	return reportToProto(rep), nil
}

// ListReports returns all of the calling user's reports.
func (s *Server) ListReports(ctx context.Context, _ *ListReportsRequest) (*Reports, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	reps, err := reports.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("listing reports: %w", err)
	}

	out := make([]*Report, 0, len(reps))
	for i := range reps {
		out = append(out, reportToProto(&reps[i]))
	}

	return &Reports{Reports: out}, nil
}

// DeleteReport removes a report by name for the calling user.
func (s *Server) DeleteReport(ctx context.Context, req *DeleteReportRequest) (*DeleteReportResponse, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	if err := reports.Delete(ctx, userID, req.GetName()); err != nil {
		if errors.Is(err, reports.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "%v", err)
		}

		return nil, fmt.Errorf("deleting report: %w", err)
	}

	return &DeleteReportResponse{}, nil
}

// RunReports executes all of the calling user's reports and returns the results.
func (s *Server) RunReports(ctx context.Context, _ *RunReportsRequest) (*ExecutedReports, error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting user ID: %w", err)
	}

	executed, err := reports.RunAll(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("running reports: %w", err)
	}

	out := make([]*ExecutedReport, 0, len(executed))
	for i := range executed {
		out = append(out, executedToProto(&executed[i]))
	}

	return &ExecutedReports{Reports: out}, nil
}

func protoEntryToInternal(p *ReportEntry) (reports.Entry, error) {
	ticketID, err := uuid.Parse(p.GetTicketId())
	if err != nil {
		return reports.Entry{}, fmt.Errorf("parsing ticket id: %w", err)
	}

	if err := reports.ValidateMetric(p.GetMetric()); err != nil {
		return reports.Entry{}, fmt.Errorf("validating metric: %w", err)
	}

	if err := reports.ValidateStyle(p.GetStyle()); err != nil {
		return reports.Entry{}, fmt.Errorf("validating style: %w", err)
	}

	if err := reports.ValidatePeriodWeeks(p.GetPeriodWeeks()); err != nil {
		return reports.Entry{}, fmt.Errorf("validating period weeks: %w", err)
	}

	return reports.Entry{
		TicketID:    ticketID,
		Metric:      p.GetMetric(),
		Style:       p.GetStyle(),
		PeriodWeeks: p.GetPeriodWeeks(),
		Goal:        p.GetGoal(),
	}, nil
}

func reportToProto(r *reports.Report) *Report {
	out := &Report{
		Id:      r.ID.String(),
		Name:    r.Name,
		Entries: make([]*ReportEntry, 0, len(r.Entries)),
	}

	for i := range r.Entries {
		e := &r.Entries[i]
		out.Entries = append(out.Entries, &ReportEntry{
			Id:          e.ID.String(),
			TicketId:    e.TicketID.String(),
			Metric:      e.Metric,
			Style:       e.Style,
			PeriodWeeks: e.PeriodWeeks,
			Goal:        e.Goal,
		})
	}

	return out
}

func executedToProto(e *reports.Executed) *ExecutedReport {
	out := &ExecutedReport{
		Name:        e.Name,
		GeneratedAt: e.GeneratedAt.UnixNano(),
		Entries:     make([]*ExecutedEntry, 0, len(e.Entries)),
	}

	for _, en := range e.Entries {
		out.Entries = append(out.Entries, &ExecutedEntry{
			TicketId:          en.TicketID.String(),
			TicketDescription: en.TicketDescription,
			Metric:            en.Metric,
			Style:             en.Style,
			PeriodWeeks:       en.PeriodWeeks,
			Goal:              en.Goal,
			Value:             en.Value,
		})
	}

	return out
}
