package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
)

// ReportLineDTO is the MCP-side shape of a report entry ("line").
// Time-metric Goal is seconds (per day when style=average).
type ReportLineDTO struct {
	ID          string  `json:"id"`
	TicketID    string  `json:"ticket_id"`
	Metric      string  `json:"metric"`
	Style       string  `json:"style"`
	PeriodWeeks int32   `json:"period_weeks"`
	Goal        float64 `json:"goal"`
}

// ReportDTO is the MCP-side shape of a report definition.
type ReportDTO struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Lines []ReportLineDTO `json:"lines"`
}

// ExecutedLineDTO is one evaluated line in a run result.
// Time-metric Goal and Value are seconds (per day when style=average).
// Today is the raw total since local midnight in the user's timezone
// (seconds for time metric), never averaged.
type ExecutedLineDTO struct {
	TicketID          string  `json:"ticket_id"`
	TicketDescription string  `json:"ticket_description"`
	Metric            string  `json:"metric"`
	Style             string  `json:"style"`
	PeriodWeeks       int32   `json:"period_weeks"`
	Goal              float64 `json:"goal"`
	Value             float64 `json:"value"`
	Today             float64 `json:"today"`
}

// ExecutedReportDTO is a report's run result.
type ExecutedReportDTO struct {
	Name        string            `json:"name"`
	GeneratedAt string            `json:"generated_at"`
	Lines       []ExecutedLineDTO `json:"lines"`
}

func lineToDTO(e *api.ReportEntry) ReportLineDTO {
	return ReportLineDTO{
		ID: e.GetId(), TicketID: e.GetTicketId(), Metric: e.GetMetric(),
		Style: e.GetStyle(), PeriodWeeks: e.GetPeriodWeeks(), Goal: e.GetGoal(),
	}
}

func reportToDTO(r *api.Report) ReportDTO {
	out := ReportDTO{ID: r.GetId(), Name: r.GetName(), Lines: make([]ReportLineDTO, 0, len(r.GetEntries()))}
	for _, e := range r.GetEntries() {
		out.Lines = append(out.Lines, lineToDTO(e))
	}

	return out
}

func executedToDTO(e *api.ExecutedReport) ExecutedReportDTO {
	out := ExecutedReportDTO{Name: e.GetName(), GeneratedAt: formatUnixNano(e.GetGeneratedAt()), Lines: make([]ExecutedLineDTO, 0, len(e.GetEntries()))}
	for _, en := range e.GetEntries() {
		out.Lines = append(out.Lines, ExecutedLineDTO{
			TicketID: en.GetTicketId(), TicketDescription: en.GetTicketDescription(),
			Metric: en.GetMetric(), Style: en.GetStyle(), PeriodWeeks: en.GetPeriodWeeks(),
			Goal: en.GetGoal(), Value: en.GetValue(), Today: en.GetToday(),
		})
	}

	return out
}

// formatRunReports renders executed reports as readable, multi-line text for
// the MCP result's Content block. Clients that surface only Content — notably
// the Claude.ai connector — read this and nothing else, so the evaluated
// values must live here, not just in the structured output.
func formatRunReports(executed []ExecutedReportDTO) string {
	if len(executed) == 0 {
		return "ran 0 reports"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "ran %d reports\n", len(executed))

	for i := range executed {
		r := &executed[i]
		fmt.Fprintf(&b, "%s (generated %s)\n", r.Name, r.GeneratedAt)

		for j := range r.Lines {
			l := &r.Lines[j]
			fmt.Fprintf(&b, "  %s\t%s\t%s\t%dw\tvalue %s\ttoday %s\tgoal %s\n",
				l.TicketDescription, l.Metric, l.Style, l.PeriodWeeks,
				reports.FormatValue(l.Metric, l.Style, l.Value), reports.FormatToday(l.Metric, l.Today),
				reports.FormatGoal(l.Metric, l.Goal))
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

// formatReportDetail renders a report definition and its lines for get_report's
// Content block. The per-line id is included because the model needs it to
// target update_report_line / delete_report_line.
func formatReportDetail(d *ReportDTO) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d lines)\n", d.Name, len(d.Lines))

	for i := range d.Lines {
		l := &d.Lines[i]
		fmt.Fprintf(&b, "  id %s\tticket %s\t%s\t%s\t%dw\tgoal %s\n",
			l.ID, l.TicketID, l.Metric, l.Style, l.PeriodWeeks, reports.FormatGoal(l.Metric, l.Goal))
	}

	return strings.TrimRight(b.String(), "\n")
}

// ListReportsInput is the input for list_reports.
type ListReportsInput struct{}

// ListReportsOutput is the output for list_reports.
type ListReportsOutput struct {
	Reports []ReportDTO `json:"reports"`
}

// GetReportInput is the input for get_report.
type GetReportInput struct {
	Name string `json:"name"`
}

// GetReportOutput is the output for get_report.
type GetReportOutput struct {
	Report ReportDTO `json:"report"`
}

// RunReportsInput is the input for run_reports.
type RunReportsInput struct{}

// RunReportsOutput is the output for run_reports.
type RunReportsOutput struct {
	Reports []ExecutedReportDTO `json:"reports"`
}

// ReportLineInput is a line in create_report.
type ReportLineInput struct {
	TicketID    string  `json:"ticket_id"`
	Metric      string  `json:"metric"`
	Style       string  `json:"style"`
	PeriodWeeks int32   `json:"period_weeks"`
	Goal        float64 `json:"goal"`
}

func (l ReportLineInput) toProto() *api.ReportEntry {
	return &api.ReportEntry{
		TicketId: l.TicketID, Metric: l.Metric, Style: l.Style,
		PeriodWeeks: l.PeriodWeeks, Goal: l.Goal,
	}
}

// CreateReportInput is the input for create_report.
type CreateReportInput struct {
	Name  string            `json:"name"`
	Lines []ReportLineInput `json:"lines"`
}

// CreateReportOutput is the output for create_report.
type CreateReportOutput struct {
	Report ReportDTO `json:"report"`
}

// UpdateReportInput is the input for update_report.
type UpdateReportInput struct {
	Name    string `json:"name"`
	NewName string `json:"new_name"`
}

// UpdateReportOutput is the output for update_report.
type UpdateReportOutput struct {
	Report ReportDTO `json:"report"`
}

// DeleteReportInput is the input for delete_report.
type DeleteReportInput struct {
	Name string `json:"name"`
}

// DeleteReportOutput is the output for delete_report.
type DeleteReportOutput struct {
	OK bool `json:"ok"`
}

// AddReportLineInput is the input for add_report_line.
type AddReportLineInput struct {
	ReportName  string  `json:"report_name"`
	TicketID    string  `json:"ticket_id"`
	Metric      string  `json:"metric"`
	Style       string  `json:"style"`
	PeriodWeeks int32   `json:"period_weeks"`
	Goal        float64 `json:"goal"`
}

// AddReportLineOutput is the output for add_report_line.
type AddReportLineOutput struct {
	Line ReportLineDTO `json:"line"`
}

// UpdateReportLineInput is the input for update_report_line. Optional fields
// are pointers so omission means "leave unchanged".
type UpdateReportLineInput struct {
	TicketID    *string  `json:"ticket_id,omitempty"`
	Metric      *string  `json:"metric,omitempty"`
	Style       *string  `json:"style,omitempty"`
	PeriodWeeks *int32   `json:"period_weeks,omitempty"`
	Goal        *float64 `json:"goal,omitempty"`
	ID          string   `json:"id"`
}

// UpdateReportLineOutput is the output for update_report_line.
type UpdateReportLineOutput struct {
	Line ReportLineDTO `json:"line"`
}

// DeleteReportLineInput is the input for delete_report_line.
type DeleteReportLineInput struct {
	ID string `json:"id"`
}

// DeleteReportLineOutput is the output for delete_report_line.
type DeleteReportLineOutput struct {
	OK bool `json:"ok"`
}

func registerReportTools(s *mcp.Server, getSession getSessionFunc) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_reports",
		Description: "List all report definitions for the user (name + lines).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, listReportsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_report",
		Description: "Get a single report definition by name, including its lines and their ids.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, getReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "run_reports",
		Description: "Execute all of the user's reports and return their evaluated values. Each line's today is the raw total since local midnight in the user's timezone (seconds for time metric; never averaged).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, runReportsHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_report",
		Description: "Create a report. name must match ^[a-z0-9][a-z0-9-]*$. Each line: ticket_id, metric (time|amount), style (total|average), period_weeks (>0), goal. Time-metric goals are in seconds (2 hours → 7200; per day when style=average); amount goals are plain quantities.",
	}, createReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_report",
		Description: "Rename a report. new_name must match ^[a-z0-9][a-z0-9-]*$.",
	}, updateReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_report",
		Description: "Delete a report and all its lines.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteReportHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_report_line",
		Description: "Append a line to an existing report. metric (time|amount), style (total|average), period_weeks (>0). Time-metric goals are in seconds (2 hours → 7200; per day when style=average); amount goals are plain quantities.",
	}, addReportLineHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_report_line",
		Description: "Partial update of a report line by id. Only provided fields change. Time-metric goals are in seconds (2 hours → 7200; per day when style=average).",
	}, updateReportLineHandler(getSession))

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_report_line",
		Description: "Delete a single report line by id.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)},
	}, deleteReportLineHandler(getSession))
}

func listReportsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, ListReportsInput) (*mcp.CallToolResult, ListReportsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ ListReportsInput) (*mcp.CallToolResult, ListReportsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, ListReportsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, ListReportsOutput{}, internalErr(err)
		}

		reps, err := sess.ListReports(ctx)
		if err != nil {
			return nil, ListReportsOutput{}, GRPCStatusToMCPError(err)
		}

		out := ListReportsOutput{Reports: make([]ReportDTO, 0, len(reps))}
		for _, r := range reps {
			out.Reports = append(out.Reports, reportToDTO(r))
		}

		return summaryResult(fmt.Sprintf("%d reports", len(out.Reports))), out, nil
	}
}

func getReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, GetReportInput) (*mcp.CallToolResult, GetReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in GetReportInput) (*mcp.CallToolResult, GetReportOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, GetReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, GetReportOutput{}, internalErr(err)
		}

		r, err := sess.GetReport(ctx, in.Name)
		if err != nil {
			return nil, GetReportOutput{}, GRPCStatusToMCPError(err)
		}

		dto := reportToDTO(r)

		return summaryResult(formatReportDetail(&dto)), GetReportOutput{Report: dto}, nil
	}
}

func runReportsHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, RunReportsInput) (*mcp.CallToolResult, RunReportsOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ RunReportsInput) (*mcp.CallToolResult, RunReportsOutput, error) {
		if err := requireScope(ctx, "slowmo.read"); err != nil {
			return nil, RunReportsOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, RunReportsOutput{}, internalErr(err)
		}

		executed, err := sess.RunReports(ctx)
		if err != nil {
			return nil, RunReportsOutput{}, GRPCStatusToMCPError(err)
		}

		out := RunReportsOutput{Reports: make([]ExecutedReportDTO, 0, len(executed))}
		for _, e := range executed {
			out.Reports = append(out.Reports, executedToDTO(e))
		}

		return summaryResult(formatRunReports(out.Reports)), out, nil
	}
}

func createReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, CreateReportInput) (*mcp.CallToolResult, CreateReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in CreateReportInput) (*mcp.CallToolResult, CreateReportOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, CreateReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, CreateReportOutput{}, internalErr(err)
		}

		entries := make([]*api.ReportEntry, 0, len(in.Lines))
		for _, l := range in.Lines {
			entries = append(entries, l.toProto())
		}

		r, err := sess.CreateReport(ctx, in.Name, entries)
		if err != nil {
			return nil, CreateReportOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("created " + in.Name), CreateReportOutput{Report: reportToDTO(r)}, nil
	}
}

func updateReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateReportInput) (*mcp.CallToolResult, UpdateReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateReportInput) (*mcp.CallToolResult, UpdateReportOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateReportOutput{}, internalErr(err)
		}

		r, err := sess.UpdateReport(ctx, in.Name, in.NewName)
		if err != nil {
			return nil, UpdateReportOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("renamed to " + in.NewName), UpdateReportOutput{Report: reportToDTO(r)}, nil
	}
}

func deleteReportHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteReportInput) (*mcp.CallToolResult, DeleteReportOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteReportInput) (*mcp.CallToolResult, DeleteReportOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteReportOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteReportOutput{}, internalErr(err)
		}

		if err := sess.DeleteReport(ctx, in.Name); err != nil {
			return nil, DeleteReportOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("deleted"), DeleteReportOutput{OK: true}, nil
	}
}

func addReportLineHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, AddReportLineInput) (*mcp.CallToolResult, AddReportLineOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in AddReportLineInput) (*mcp.CallToolResult, AddReportLineOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, AddReportLineOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, AddReportLineOutput{}, internalErr(err)
		}

		entry := &api.ReportEntry{
			TicketId: in.TicketID, Metric: in.Metric, Style: in.Style,
			PeriodWeeks: in.PeriodWeeks, Goal: in.Goal,
		}

		out, err := sess.AddReportEntry(ctx, in.ReportName, entry)
		if err != nil {
			return nil, AddReportLineOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("added line"), AddReportLineOutput{Line: lineToDTO(out)}, nil
	}
}

func updateReportLineHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, UpdateReportLineInput) (*mcp.CallToolResult, UpdateReportLineOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateReportLineInput) (*mcp.CallToolResult, UpdateReportLineOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, UpdateReportLineOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, UpdateReportLineOutput{}, internalErr(err)
		}

		req := &api.UpdateReportEntryRequest{
			Id: in.ID, TicketId: in.TicketID, Metric: in.Metric,
			Style: in.Style, PeriodWeeks: in.PeriodWeeks, Goal: in.Goal,
		}

		out, err := sess.UpdateReportEntry(ctx, req)
		if err != nil {
			return nil, UpdateReportLineOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("updated line"), UpdateReportLineOutput{Line: lineToDTO(out)}, nil
	}
}

func deleteReportLineHandler(getSession getSessionFunc) func(context.Context, *mcp.CallToolRequest, DeleteReportLineInput) (*mcp.CallToolResult, DeleteReportLineOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in DeleteReportLineInput) (*mcp.CallToolResult, DeleteReportLineOutput, error) {
		if err := requireScope(ctx, "slowmo.write"); err != nil {
			return nil, DeleteReportLineOutput{}, err
		}

		sess, err := getSession(ctx)
		if err != nil {
			return nil, DeleteReportLineOutput{}, internalErr(err)
		}

		if err := sess.DeleteReportEntry(ctx, in.ID); err != nil {
			return nil, DeleteReportLineOutput{}, GRPCStatusToMCPError(err)
		}

		return summaryResult("deleted line"), DeleteReportLineOutput{OK: true}, nil
	}
}
