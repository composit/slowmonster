package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/internal/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/picker"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// reportTicketClient bundles the picker dependency with the reports surface.
type reportTicketClient interface {
	client.TicketClient
	client.ReportClient
}

func newReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "manage report definitions",
	}

	cmd.AddCommand(
		newReportCreateCmd(),
		newReportListCmd(),
		newReportDeleteCmd(),
	)

	return cmd
}

func newReportCreateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "create",
		Short: "create a new report definition",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runCreateReport(app.Client, app.UI, app.Client)
		},
	}
}

func newReportListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list report definitions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			return runListReports(app.Client, app.UI)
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

			return runDeleteReport(app.Client, app.UI, args[0])
		},
	}
}

func runCreateReport(tickets client.TicketClient, u ui.Interactor, rc client.ReportClient) error {
	name, err := promptReportName(u)
	if err != nil {
		if errors.Is(err, ui.ErrSelectionCanceled) {
			return nil
		}

		return err
	}

	var entries []*api.ReportEntry

	for {
		entry, errEntry := promptReportEntry(tickets, u)
		if errors.Is(errEntry, ui.ErrSelectionCanceled) {
			return nil
		}

		if errEntry != nil {
			return errEntry
		}

		entries = append(entries, entry)

		more, errMore := promptYesNo(u, "Add another entry? [y/N]: ", false)
		if errMore != nil {
			return errMore
		}

		if !more {
			break
		}
	}

	if len(entries) == 0 {
		u.Displayln("No entries; nothing to save.")

		return nil
	}

	confirm, err := promptYesNo(u, fmt.Sprintf("Save report %q with %d entries? [Y/n]: ", name, len(entries)), true)
	if err != nil {
		return err
	}

	if !confirm {
		u.Displayln("Canceled.")

		return nil
	}

	if _, err := rc.CreateReport(name, entries); err != nil {
		return fmt.Errorf("creating report: %w", err)
	}

	u.Displayf("Created %q with %d entries.\n", name, len(entries))

	return nil
}

func runListReports(rc client.ReportClient, u ui.Interactor) error {
	rs, err := rc.ListReports()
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

func runDeleteReport(rc client.ReportClient, u ui.Interactor, name string) error {
	confirm, err := promptYesNo(u, fmt.Sprintf("Delete report %q? [y/N]: ", name), false)
	if err != nil {
		return err
	}

	if !confirm {
		u.Displayln("Canceled.")

		return nil
	}

	if err := rc.DeleteReport(name); err != nil {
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

func promptReportEntry(tickets client.TicketClient, u ui.Interactor) (*api.ReportEntry, error) {
	ticketID, err := pickTicketWithClient(tickets, u)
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

	period, err := promptChoice(u, "Period: [d]ay / [w]eek / [m]onth / [y]ear: ", map[string]string{"d": "day", "w": "week", "m": "month", "y": "year"})
	if err != nil {
		return nil, err
	}

	goal, err := promptFloat(u, "Goal: ")
	if err != nil {
		return nil, err
	}

	return &api.ReportEntry{
		TicketId: ticketID,
		Metric:   metric,
		Style:    style,
		Period:   period,
		Goal:     goal,
	}, nil
}

func pickTicketWithClient(tc client.TicketClient, u ui.Interactor) (string, error) {
	apiTickets, err := tc.GetTickets()
	if err != nil {
		return "", fmt.Errorf("failed to fetch tickets: %w", err)
	}

	items := make([]picker.Item, len(apiTickets))
	for i := range apiTickets {
		items[i] = picker.Item{
			ID:    apiTickets[i].GetId(),
			Label: fmt.Sprintf("%s - %s", apiTickets[i].GetId(), apiTickets[i].GetDescription()),
		}
	}

	id, err := picker.Pick(u, items, "open tickets")
	if err != nil {
		return "", fmt.Errorf("ticket selection failed: %w", err)
	}

	return id, nil
}

func promptChoice(u ui.Interactor, prompt string, choices map[string]string) (string, error) {
	for {
		u.Display(prompt)

		s, err := u.Read()
		if err != nil {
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

func promptYesNo(u ui.Interactor, prompt string, def bool) (bool, error) {
	u.Display(prompt)

	s, err := u.Read()
	if err != nil {
		return false, fmt.Errorf("reading yes/no: %w", err)
	}

	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return def, nil
	}

	return s == "y" || s == "yes", nil
}
