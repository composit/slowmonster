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
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

// editTimesCmd represents the edit-times command
//
//nolint:gochecknoglobals // cobra command infrastructure
var editTimesCmd = &cobra.Command{
	Use:   "edit-times",
	Short: "edits times",
	Long:  `edits times`,
	Run: func(_ *cobra.Command, _ []string) {
		ids, err := parseIDs(ticketIDs)
		if err != nil {
			u.Displayln(err)
			os.Exit(1)
		}

		st, err := parseTime(startTime, u.Location())
		if err != nil {
			u.Displayln(err)
			os.Exit(1)
		}

		et, err := parseTime(endTime, u.Location())
		if err != nil {
			u.Displayln(err)
			os.Exit(1)
		}

		if editErr := tickets.EditTimes(apiClient, u, ids, st, et); editErr != nil {
			u.Displayln(editErr)
			os.Exit(1)
		}
	},
}

//nolint:gochecknoinits // cobra command registration
func init() {
	RootCmd.AddCommand(editTimesCmd)

	editTimesCmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include")
	editTimesCmd.Flags().StringVar(&startTime, "start", "", "start time")
	editTimesCmd.Flags().StringVar(&endTime, "end", "", "end time")
}

func parseIDs(tIDs string) ([]int64, error) {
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
