// Copyright © 2017 NAME HERE <EMAIL ADDRESS>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"os"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/reports"
)

//nolint:gochecknoglobals // cobra flag variables
var ticketIDs, startTime, endTime, reportType string

// reportCmd represents the report command
//
//nolint:gochecknoglobals // cobra command infrastructure
var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "reports times and amounts logged against ticket(s)",
	Long:  `reports times and amount logged against ticket(s)`,
	Run: func(_ *cobra.Command, _ []string) {
		ids, err := parseIDs(ticketIDs)
		if err != nil {
			u.Displayln(err)
			os.Exit(1)
		}

		st, err := parseTime(startTime, u.Location())
		if err != nil {
			u.Displayln(err, u.Location())
			os.Exit(1)
		}

		et, err := parseTime(endTime, u.Location())
		if err != nil {
			u.Displayln(err)
			os.Exit(1)
		}

		if reportErr := reports.TicketTotals(apiClient, u, ids, st, et, reportType); reportErr != nil {
			u.Displayln(reportErr)
			os.Exit(1)
		}
	},
}

//nolint:gochecknoinits // cobra command registration
func init() {
	RootCmd.AddCommand(reportCmd)

	reportCmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include in the report")
	reportCmd.Flags().StringVar(&startTime, "start", "", "start time")
	reportCmd.Flags().StringVar(&endTime, "end", "", "end time")
	reportCmd.Flags().StringVar(&reportType, "type", "total", "report type (total,daily,weekly,monthly)")
}
