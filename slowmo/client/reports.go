package client

import (
	"context"
	"fmt"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// ReportClient is the interface to the reports API.
type ReportClient interface {
	CreateReport(ctx context.Context, name string, entries []*api.ReportEntry) (*api.Report, error)
	ListReports(ctx context.Context) ([]*api.Report, error)
	DeleteReport(ctx context.Context, name string) error
	RunReports(ctx context.Context) ([]*api.ExecutedReport, error)
}

// CreateReport creates a new report definition.
func (s *Session) CreateReport(ctx context.Context, name string, entries []*api.ReportEntry) (*api.Report, error) {
	r, err := s.reports.CreateReport(ctx, &api.CreateReportRequest{
		Name:    name,
		Entries: entries,
	})
	if err != nil {
		return nil, fmt.Errorf("calling CreateReport: %w", err)
	}

	return r, nil
}

// CreateReportCtx is a deprecated alias for CreateReport.
//
// Deprecated: use CreateReport.
func (s *Session) CreateReportCtx(ctx context.Context, name string, entries []*api.ReportEntry) (*api.Report, error) {
	return s.CreateReport(ctx, name, entries)
}

// ListReports returns all of the caller's reports.
func (s *Session) ListReports(ctx context.Context) ([]*api.Report, error) {
	resp, err := s.reports.ListReports(ctx, &api.ListReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling ListReports: %w", err)
	}

	return resp.GetReports(), nil
}

// ListReportsCtx is a deprecated alias for ListReports.
//
// Deprecated: use ListReports.
func (s *Session) ListReportsCtx(ctx context.Context) ([]*api.Report, error) {
	return s.ListReports(ctx)
}

// DeleteReport deletes a report definition by name.
func (s *Session) DeleteReport(ctx context.Context, name string) error {
	if _, err := s.reports.DeleteReport(ctx, &api.DeleteReportRequest{Name: name}); err != nil {
		return fmt.Errorf("calling DeleteReport: %w", err)
	}

	return nil
}

// DeleteReportCtx is a deprecated alias for DeleteReport.
//
// Deprecated: use DeleteReport.
func (s *Session) DeleteReportCtx(ctx context.Context, name string) error {
	return s.DeleteReport(ctx, name)
}

// RunReports executes all of the caller's reports and returns the results.
func (s *Session) RunReports(ctx context.Context) ([]*api.ExecutedReport, error) {
	resp, err := s.reports.RunReports(ctx, &api.RunReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling RunReports: %w", err)
	}

	return resp.GetReports(), nil
}

// RunReportsCtx is a deprecated alias for RunReports.
//
// Deprecated: use RunReports.
func (s *Session) RunReportsCtx(ctx context.Context) ([]*api.ExecutedReport, error) {
	return s.RunReports(ctx)
}

// GetReport fetches a single report by name.
func (s *Session) GetReport(ctx context.Context, name string) (*api.Report, error) {
	r, err := s.reports.GetReport(ctx, &api.GetReportRequest{Name: name})
	if err != nil {
		return nil, fmt.Errorf("calling GetReport: %w", err)
	}

	return r, nil
}

// GetReportCtx is a deprecated alias for GetReport.
//
// Deprecated: use GetReport.
func (s *Session) GetReportCtx(ctx context.Context, name string) (*api.Report, error) {
	return s.GetReport(ctx, name)
}

// UpdateReport renames a report.
func (s *Session) UpdateReport(ctx context.Context, name, newName string) (*api.Report, error) {
	r, err := s.reports.UpdateReport(ctx, &api.UpdateReportRequest{Name: name, NewName: newName})
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReport: %w", err)
	}

	return r, nil
}

// UpdateReportCtx is a deprecated alias for UpdateReport.
//
// Deprecated: use UpdateReport.
func (s *Session) UpdateReportCtx(ctx context.Context, name, newName string) (*api.Report, error) {
	return s.UpdateReport(ctx, name, newName)
}

// AddReportEntry appends an entry to a report.
func (s *Session) AddReportEntry(ctx context.Context, reportName string, e *api.ReportEntry) (*api.ReportEntry, error) {
	out, err := s.reports.AddReportEntry(ctx, &api.AddReportEntryRequest{ReportName: reportName, Entry: e})
	if err != nil {
		return nil, fmt.Errorf("calling AddReportEntry: %w", err)
	}

	return out, nil
}

// AddReportEntryCtx is a deprecated alias for AddReportEntry.
//
// Deprecated: use AddReportEntry.
func (s *Session) AddReportEntryCtx(ctx context.Context, reportName string, e *api.ReportEntry) (*api.ReportEntry, error) {
	return s.AddReportEntry(ctx, reportName, e)
}

// UpdateReportEntry applies a partial update to a report entry.
func (s *Session) UpdateReportEntry(ctx context.Context, req *api.UpdateReportEntryRequest) (*api.ReportEntry, error) {
	out, err := s.reports.UpdateReportEntry(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReportEntry: %w", err)
	}

	return out, nil
}

// UpdateReportEntryCtx is a deprecated alias for UpdateReportEntry.
//
// Deprecated: use UpdateReportEntry.
func (s *Session) UpdateReportEntryCtx(ctx context.Context, req *api.UpdateReportEntryRequest) (*api.ReportEntry, error) {
	return s.UpdateReportEntry(ctx, req)
}

// DeleteReportEntry removes a report entry by id.
func (s *Session) DeleteReportEntry(ctx context.Context, id string) error {
	if _, err := s.reports.DeleteReportEntry(ctx, &api.DeleteReportEntryRequest{Id: id}); err != nil {
		return fmt.Errorf("calling DeleteReportEntry: %w", err)
	}

	return nil
}

// DeleteReportEntryCtx is a deprecated alias for DeleteReportEntry.
//
// Deprecated: use DeleteReportEntry.
func (s *Session) DeleteReportEntryCtx(ctx context.Context, id string) error {
	return s.DeleteReportEntry(ctx, id)
}
