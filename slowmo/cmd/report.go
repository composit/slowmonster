package cmd

import (
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
)

func newReportCmd() *cobra.Command {
	var ticketIDs, startTime, endTime, reportType string

	cmd := &cobra.Command{
		Use:   "report",
		Short: "reports times and amounts logged against ticket(s)",
		Long:  `reports times and amount logged against ticket(s)`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			ids, err := parseIDs(ticketIDs)
			if err != nil {
				return err
			}

			st, err := parseTime(startTime, app.UI.Location())
			if err != nil {
				return err
			}

			et, err := parseTime(endTime, app.UI.Location())
			if err != nil {
				return err
			}

			return reports.TicketTotals(app.Client, app.UI, ids, st, et, reportType)
		},
	}

	cmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include in the report")
	cmd.Flags().StringVar(&startTime, "start", "", "start time")
	cmd.Flags().StringVar(&endTime, "end", "", "end time")
	cmd.Flags().StringVar(&reportType, "type", "total", "report type (total,daily,weekly,monthly)")

	return cmd
}
