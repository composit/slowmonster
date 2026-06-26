package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ReportClient is the interface to the reports API.
type ReportClient interface {
	CreateReport(name string, entries []*api.ReportEntry) (*api.Report, error)
	ListReports() ([]*api.Report, error)
	DeleteReport(name string) error
	RunReports() ([]*api.ExecutedReport, error)
}

// CreateReport creates a new report definition.
func (s *Session) CreateReport(name string, entries []*api.ReportEntry) (*api.Report, error) {
	r, err := s.reports.CreateReport(context.Background(), &api.CreateReportRequest{
		Name:    name,
		Entries: entries,
	})
	if err != nil {
		return nil, fmt.Errorf("calling CreateReport: %w", err)
	}

	return r, nil
}

// ListReports returns all of the caller's reports.
func (s *Session) ListReports() ([]*api.Report, error) {
	resp, err := s.reports.ListReports(context.Background(), &api.ListReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling ListReports: %w", err)
	}

	return resp.GetReports(), nil
}

// DeleteReport deletes a report definition by name.
func (s *Session) DeleteReport(name string) error {
	if _, err := s.reports.DeleteReport(context.Background(), &api.DeleteReportRequest{Name: name}); err != nil {
		return fmt.Errorf("calling DeleteReport: %w", err)
	}

	return nil
}

// RunReports executes all of the caller's reports and returns the results.
func (s *Session) RunReports() ([]*api.ExecutedReport, error) {
	resp, err := s.reports.RunReports(context.Background(), &api.RunReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling RunReports: %w", err)
	}

	return resp.GetReports(), nil
}

// GetReportCtx fetches a single report by name, honoring ctx.
func (s *Session) GetReportCtx(ctx context.Context, name string) (*api.Report, error) {
	r, err := s.reports.GetReport(ctx, &api.GetReportRequest{Name: name})
	if err != nil {
		return nil, fmt.Errorf("calling GetReport: %w", err)
	}

	return r, nil
}

// ListReportsCtx returns all of the caller's reports, honoring ctx.
func (s *Session) ListReportsCtx(ctx context.Context) ([]*api.Report, error) {
	resp, err := s.reports.ListReports(ctx, &api.ListReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling ListReports: %w", err)
	}

	return resp.GetReports(), nil
}

// CreateReportCtx creates a new report definition, honoring ctx.
func (s *Session) CreateReportCtx(ctx context.Context, name string, entries []*api.ReportEntry) (*api.Report, error) {
	r, err := s.reports.CreateReport(ctx, &api.CreateReportRequest{Name: name, Entries: entries})
	if err != nil {
		return nil, fmt.Errorf("calling CreateReport: %w", err)
	}

	return r, nil
}

// UpdateReportCtx renames a report, honoring ctx.
func (s *Session) UpdateReportCtx(ctx context.Context, name, newName string) (*api.Report, error) {
	r, err := s.reports.UpdateReport(ctx, &api.UpdateReportRequest{Name: name, NewName: newName})
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReport: %w", err)
	}

	return r, nil
}

// DeleteReportCtx deletes a report by name, honoring ctx.
func (s *Session) DeleteReportCtx(ctx context.Context, name string) error {
	if _, err := s.reports.DeleteReport(ctx, &api.DeleteReportRequest{Name: name}); err != nil {
		return fmt.Errorf("calling DeleteReport: %w", err)
	}

	return nil
}

// RunReportsCtx executes all of the caller's reports, honoring ctx.
func (s *Session) RunReportsCtx(ctx context.Context) ([]*api.ExecutedReport, error) {
	resp, err := s.reports.RunReports(ctx, &api.RunReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling RunReports: %w", err)
	}

	return resp.GetReports(), nil
}

// AddReportEntryCtx appends an entry to a report, honoring ctx.
func (s *Session) AddReportEntryCtx(ctx context.Context, reportName string, e *api.ReportEntry) (*api.ReportEntry, error) {
	out, err := s.reports.AddReportEntry(ctx, &api.AddReportEntryRequest{ReportName: reportName, Entry: e})
	if err != nil {
		return nil, fmt.Errorf("calling AddReportEntry: %w", err)
	}

	return out, nil
}

// UpdateReportEntryCtx applies a partial update to a report entry, honoring ctx.
func (s *Session) UpdateReportEntryCtx(ctx context.Context, req *api.UpdateReportEntryRequest) (*api.ReportEntry, error) {
	out, err := s.reports.UpdateReportEntry(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReportEntry: %w", err)
	}

	return out, nil
}

// DeleteReportEntryCtx removes a report entry by id, honoring ctx.
func (s *Session) DeleteReportEntryCtx(ctx context.Context, id string) error {
	if _, err := s.reports.DeleteReportEntry(ctx, &api.DeleteReportEntryRequest{Id: id}); err != nil {
		return fmt.Errorf("calling DeleteReportEntry: %w", err)
	}

	return nil
}
