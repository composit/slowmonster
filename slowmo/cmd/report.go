package cmd

import (
	"errors"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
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

			if len(ids) == 0 {
				selected, errPick := pickTicket(app)
				if errPick != nil {
					if errors.Is(errPick, ui.ErrSelectionCanceled) {
						return nil
					}

					return errPick
				}

				ids = []int64{selected}
			}

			st, err := parseTime(startTime, app.UI.Location())
			if err != nil {
				return err
			}

			if st.IsZero() {
				now := time.Now().In(app.UI.Location())
				st = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, app.UI.Location())
			}

			et, err := parseTime(endTime, app.UI.Location())
			if err != nil {
				return err
			}

			if et.IsZero() {
				et = time.Now().In(app.UI.Location())
			}

			return reports.TicketTotals(app.Client, app.UI, ids, st, et, reportType)
		},
	}

	cmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include in the report")
	cmd.Flags().StringVar(&startTime, "start", "", "start time (format: 2006-01-02T15:04:05)")
	cmd.Flags().StringVar(&endTime, "end", "", "end time (format: 2006-01-02T15:04:05)")
	cmd.Flags().StringVar(&reportType, "type", "total", "report type (total,daily,weekly,monthly)")

	return cmd
}
