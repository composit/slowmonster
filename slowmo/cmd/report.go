package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "manage report definitions",
	}

	cmd.AddCommand(
		withTicketSync(newReportCreateCmd()),
		newReportListCmd(),
		withTicketSync(newReportDeleteCmd()),
	)

	return cmd
}

func newReportCreateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "create",
		Short: "create a new report definition",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runCreateReport(cmd.Context(), app.Client, app.UI, app.Client)
		},
	}
}

func newReportListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list report definitions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runListReports(cmd.Context(), app.Client, app.UI)
		},
	}
}

func newReportDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "delete a report definition",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app := appFromCmd(cmd)

			return runDeleteReport(cmd.Context(), app.Client, app.UI, args[0])
		},
	}
}

func runCreateReport(ctx context.Context, tickets client.TicketClient, u ui.Interactor, rc client.ReportClient) error {
	name, entries, err := buildReportDefinition(ctx, tickets, u)
	if err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return nil
		}

		return err
	}

	// A nil entries slice means the user declined to save (no entries or
	// canceled at the confirmation prompt).
	if entries == nil {
		return nil
	}

	if _, err := rc.CreateReport(ctx, name, entries); err != nil {
		return fmt.Errorf("creating report: %w", err)
	}

	u.Displayf("Created %q with %d entries.\n", name, len(entries))

	return nil
}

// buildReportDefinition gathers a report name and its entries, confirming the
// save with the user. It returns nil entries (and nil error) when there is
// nothing to save. ui.ErrSelectionCanceled is propagated for the caller.
func buildReportDefinition(ctx context.Context, tickets client.TicketClient, u ui.Interactor) (string, []*api.ReportEntry, error) {
	name, err := promptReportName(u)
	if err != nil {
		return "", nil, err
	}

	entries, err := collectReportEntries(ctx, tickets, u)
	if err != nil {
		return "", nil, err
	}

	if len(entries) == 0 {
		u.Displayln("No entries; nothing to save.")

		return "", nil, nil
	}

	confirm, err := promptYesNo(u, fmt.Sprintf("Save report %q with %d entries? [Y/n]: ", name, len(entries)), true)
	if err != nil {
		return "", nil, err
	}

	if !confirm {
		u.Displayln("Canceled.")

		return "", nil, nil
	}

	return name, entries, nil
}

// collectReportEntries prompts for report entries until the user declines to
// add another. ui.ErrSelectionCanceled is propagated to the caller.
func collectReportEntries(ctx context.Context, tickets client.TicketClient, u ui.Interactor) ([]*api.ReportEntry, error) {
	var entries []*api.ReportEntry

	for {
		entry, err := promptReportEntry(ctx, tickets, u)
		if err != nil {
			return nil, err
		}

		entries = append(entries, entry)

		more, err := promptYesNo(u, "Add another entry? [y/N]: ", false)
		if err != nil {
			return nil, err
		}

		if !more {
			return entries, nil
		}
	}
}

func runListReports(ctx context.Context, rc client.ReportClient, u ui.Interactor) error {
	rs, err := rc.ListReports(ctx)
	if err != nil {
		return fmt.Errorf("listing reports: %w", err)
	}

	if len(rs) == 0 {
		u.Displayln("No reports defined.")

		return nil
	}

	for _, r := range rs {
		u.Displayf("%s  (%d entries)\n", r.GetName(), len(r.GetEntries()))
	}

	return nil
}

func runDeleteReport(ctx context.Context, rc client.ReportClient, u ui.Interactor, name string) error {
	confirm, err := promptYesNo(u, fmt.Sprintf("Delete report %q? [y/N]: ", name), false)
	if err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return nil
		}

		return err
	}

	if !confirm {
		u.Displayln("Canceled.")

		return nil
	}

	if err := rc.DeleteReport(ctx, name); err != nil {
		return fmt.Errorf("deleting report: %w", err)
	}

	u.Displayf("Deleted %q.\n", name)

	return nil
}

func promptReportName(u ui.Interactor) (string, error) {
	for {
		u.Display("Report name: ")

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", ui.ErrSelectionCanceled
			}

			return "", fmt.Errorf("reading name: %w", err)
		}

		s = strings.TrimSpace(s)

		if errVal := reports.ValidateName(s); errVal != nil {
			u.Displayln("name must match [a-z0-9][a-z0-9-]*")

			continue
		}

		return s, nil
	}
}

func promptReportEntry(ctx context.Context, tickets client.TicketClient, u ui.Interactor) (*api.ReportEntry, error) {
	ticketID, err := pickTicket(ctx, tickets, u)
	if err != nil {
		return nil, err
	}

	metric, err := promptChoice(u, "Metric: [t]ime / [a]mount: ", map[string]string{"t": "time", "a": "amount"})
	if err != nil {
		return nil, err
	}

	style, err := promptChoice(u, "Style: [t]otal / [a]verage: ", map[string]string{"t": "total", "a": "average"})
	if err != nil {
		return nil, err
	}

	weeks, err := promptPeriodWeeks(u)
	if err != nil {
		return nil, err
	}

	goal, err := promptGoal(u, metric)
	if err != nil {
		return nil, err
	}

	return &api.ReportEntry{
		TicketId:    ticketID,
		Metric:      metric,
		Style:       style,
		PeriodWeeks: weeks,
		Goal:        goal,
	}, nil
}

func promptPeriodWeeks(u ui.Interactor) (int32, error) {
	for {
		u.Display("Period (weeks): ")

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ui.ErrSelectionCanceled
			}

			return 0, fmt.Errorf("reading weeks: %w", err)
		}

		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n <= 0 {
			u.Displayln("weeks must be a positive integer")

			continue
		}

		return int32(n), nil //nolint:gosec // period in weeks is a small positive value
	}
}

func promptChoice(u ui.Interactor, prompt string, choices map[string]string) (string, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", ui.ErrSelectionCanceled
			}

			return "", fmt.Errorf("reading choice: %w", err)
		}

		s = strings.ToLower(strings.TrimSpace(s))
		if v, ok := choices[s]; ok {
			return v, nil
		}

		u.Displayln("invalid choice")
	}
}

func promptFloat(u ui.Interactor, prompt string) (float64, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ui.ErrSelectionCanceled
			}

			return 0, fmt.Errorf("reading number: %w", err)
		}

		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			u.Displayln("invalid number")

			continue
		}

		return v, nil
	}
}

// promptGoal reads a goal for the given metric: time goals accept the
// ParseTimeGoal formats (stored as seconds), amount goals are plain floats.
func promptGoal(u ui.Interactor, metric string) (float64, error) {
	if metric == "time" {
		return promptTimeGoal(u)
	}

	return promptFloat(u, "Goal: ")
}

func promptTimeGoal(u ui.Interactor) (float64, error) {
	for {
		u.Display("Goal (e.g. 1:30, 90m, 2h, 1.5=hours): ")

		s, err := u.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ui.ErrSelectionCanceled
			}

			return 0, fmt.Errorf("reading goal: %w", err)
		}

		v, err := reports.ParseTimeGoal(s)
		if err != nil {
			u.Displayln("invalid goal (try 1:30, 90m, 2h, or plain hours like 1.5)")

			continue
		}

		return v, nil
	}
}

func promptYesNo(u ui.Interactor, prompt string, def bool) (bool, error) {
	u.Display(prompt)

	s, err := u.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return false, ui.ErrSelectionCanceled
		}

		return false, fmt.Errorf("reading yes/no: %w", err)
	}

	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return def, nil
	}

	return s == "y" || s == "yes", nil
}
