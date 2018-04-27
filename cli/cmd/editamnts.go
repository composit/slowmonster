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
	"os/exec"

	"github.com/composit/slowmo/cli/pkg/auth"
	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/spf13/cobra"
)

// editAmountsCmd represents the edit-amounts command
var editAmountsCmd = &cobra.Command{
	Use:   "edit-amounts",
	Short: "edits amounts",
	Long:  `edits amounts`,
	Run: func(cmd *cobra.Command, args []string) {
		s := auth.NewSession(baseURL, tokenFile, location)

		ids, err := parseIDs(ticketIDs)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		st, err := parseTime(startTime)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		et, err := parseTime(endTime)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		v, err := exec.LookPath("vim")
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		if err := tickets.EditAmounts(s, ids, st, et, v); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	},
}

func init() {
	RootCmd.AddCommand(editAmountsCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// currentCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// currentCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
	editAmountsCmd.Flags().StringVar(&ticketIDs, "ticket-ids", "", "comma-separated IDs of the tickets to include")
	editAmountsCmd.Flags().StringVar(&startTime, "start", "", "start time")
	editAmountsCmd.Flags().StringVar(&endTime, "end", "", "end time")
}
