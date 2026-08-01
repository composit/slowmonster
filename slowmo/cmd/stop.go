package cmd

import (
	"context"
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
	var timeID string

	cmd := &cobra.Command{
		Use:   "stop",
		Short: "stop a ticket",
		Long:  `stop a ticket`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			if timeID == "" {
				selected, err := pickRunningTime(cmd.Context(), app)
				if err != nil {
					if errors.Is(err, ui.ErrSelectionCanceled) {
						return nil
					}

					return err
				}

				timeID = selected
			}

			stopTime := time.Now().UTC()

			return tickets.Stop(cmd.Context(), app.Client, app.UI, timeID, &stopTime)
		},
	}

	cmd.Flags().StringVar(&timeID, "time-id", "", "the ID of the time to stop")

	return cmd
}

func pickRunningTime(ctx context.Context, app *App) (string, error) {
	q := api.TimeQuery{
		OmitEnded: true,
	}

	apiTimes, err := app.Client.GetTimes(ctx, &q)
	if err != nil {
		return "", fmt.Errorf("failed to fetch running times: %w", err)
	}

	items := make([]picker.Item, len(apiTimes))
	for i := range apiTimes {
		items[i] = picker.Item{
			ID:    apiTimes[i].GetId(),
			Label: fmt.Sprintf("%s - %s - %s", apiTimes[i].GetId(), apiTimes[i].GetTicketId(), apiTimes[i].GetDescription()),
		}
	}

	id, err := picker.Pick(app.UI, items, "running times")
	if err != nil {
		return "", fmt.Errorf("time selection failed: %w", err)
	}

	return id, nil
}
