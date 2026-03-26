package cmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/picker"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

func newStopCmd() *cobra.Command {
	var timeID int64

	cmd := &cobra.Command{
		Use:   "stop",
		Short: "stop a ticket",
		Long:  `stop a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if timeID == 0 {
				selected, err := pickRunningTime(app)
				if err != nil {
					if errors.Is(err, ui.ErrSelectionCanceled) {
						return nil
					}

					return err
				}

				timeID = selected
			}

			stopTime := time.Now().UTC()

			return tickets.Stop(app.Client, app.UI, timeID, &stopTime)
		},
	}

	cmd.Flags().Int64Var(&timeID, "time-id", 0, "the ID of the time to stop")

	return cmd
}

func pickRunningTime(app *App) (int64, error) {
	q := api.TimeQuery{
		OmitEnded: true,
	}

	apiTimes, err := app.Client.GetTimes(&q)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch running times: %w", err)
	}

	items := make([]picker.Item, len(apiTimes))
	for i := range apiTimes {
		items[i] = picker.Item{
			ID:    apiTimes[i].GetId(),
			Label: fmt.Sprintf("%d - %d - %s", apiTimes[i].GetId(), apiTimes[i].GetTicketId(), apiTimes[i].GetDescription()),
		}
	}

	id, err := picker.Pick(app.UI, items, "running times")
	if err != nil {
		return 0, fmt.Errorf("time selection failed: %w", err)
	}

	return id, nil
}
