package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

func newEditTimesCmd() *cobra.Command {
	var ticketIDs, startTime, endTime string

	cmd := &cobra.Command{
		Use:   "edit-times",
		Short: "edits times",
		Long:  `edits times`,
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

			return tickets.EditTimes(app.Client, app.UI, ids, st, et)
		},
	}

	cmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include")
	cmd.Flags().StringVar(&startTime, "start", "", "start time")
	cmd.Flags().StringVar(&endTime, "end", "", "end time")

	return cmd
}

func parseIDs(tIDs string) ([]int64, error) {
	if tIDs == "" {
		return []int64{}, nil
	}

	idStrs := strings.Split(tIDs, ",")

	ids := make([]int64, len(idStrs))

	for idx, idStr := range idStrs {
		i, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			return ids, fmt.Errorf("ticket ID is not an integer: %s: %w", idStr, err)
		}

		ids[idx] = i
	}

	return ids, nil
}

func parseTime(t string, l *time.Location) (time.Time, error) {
	if t == "" {
		return time.Time{}, nil
	}

	parsed, err := time.ParseInLocation("2006-01-02T15:04:05", t, l)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse time %q: %w", t, err)
	}

	return parsed, nil
}
