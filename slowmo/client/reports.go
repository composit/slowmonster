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
