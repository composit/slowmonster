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

// ListReports returns all of the caller's reports.
func (s *Session) ListReports(ctx context.Context) ([]*api.Report, error) {
	resp, err := s.reports.ListReports(ctx, &api.ListReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling ListReports: %w", err)
	}

	return resp.GetReports(), nil
}

// DeleteReport deletes a report definition by name.
func (s *Session) DeleteReport(ctx context.Context, name string) error {
	if _, err := s.reports.DeleteReport(ctx, &api.DeleteReportRequest{Name: name}); err != nil {
		return fmt.Errorf("calling DeleteReport: %w", err)
	}

	return nil
}

// RunReports executes all of the caller's reports and returns the results.
func (s *Session) RunReports(ctx context.Context) ([]*api.ExecutedReport, error) {
	resp, err := s.reports.RunReports(ctx, &api.RunReportsRequest{})
	if err != nil {
		return nil, fmt.Errorf("calling RunReports: %w", err)
	}

	return resp.GetReports(), nil
}

// GetReport fetches a single report by name.
func (s *Session) GetReport(ctx context.Context, name string) (*api.Report, error) {
	r, err := s.reports.GetReport(ctx, &api.GetReportRequest{Name: name})
	if err != nil {
		return nil, fmt.Errorf("calling GetReport: %w", err)
	}

	return r, nil
}

// UpdateReport renames a report.
func (s *Session) UpdateReport(ctx context.Context, name, newName string) (*api.Report, error) {
	r, err := s.reports.UpdateReport(ctx, &api.UpdateReportRequest{Name: name, NewName: newName})
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReport: %w", err)
	}

	return r, nil
}

// AddReportEntry appends an entry to a report.
func (s *Session) AddReportEntry(ctx context.Context, reportName string, e *api.ReportEntry) (*api.ReportEntry, error) {
	out, err := s.reports.AddReportEntry(ctx, &api.AddReportEntryRequest{ReportName: reportName, Entry: e})
	if err != nil {
		return nil, fmt.Errorf("calling AddReportEntry: %w", err)
	}

	return out, nil
}

// UpdateReportEntry applies a partial update to a report entry.
func (s *Session) UpdateReportEntry(ctx context.Context, req *api.UpdateReportEntryRequest) (*api.ReportEntry, error) {
	out, err := s.reports.UpdateReportEntry(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("calling UpdateReportEntry: %w", err)
	}

	return out, nil
}

// DeleteReportEntry removes a report entry by id.
func (s *Session) DeleteReportEntry(ctx context.Context, id string) error {
	if _, err := s.reports.DeleteReportEntry(ctx, &api.DeleteReportEntryRequest{Id: id}); err != nil {
		return fmt.Errorf("calling DeleteReportEntry: %w", err)
	}

	return nil
}
