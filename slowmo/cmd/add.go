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
	"time"

	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

//nolint:gochecknoglobals // cobra flag variable
var amount float64

// addCmd represents the add command
//
//nolint:gochecknoglobals // cobra command infrastructure
var addCmd = &cobra.Command{
	Use:   "add",
	Short: "add an amount to a ticket",
	Long:  `add an amount to a ticket`,
	Run: func(_ *cobra.Command, _ []string) {
		amountedAt := time.Now().UTC()

		if err := tickets.Add(apiClient, u, ticketID, amount, amountedAt); err != nil {
			u.Displayln(err)
			os.Exit(1)
		}
	},
}

//nolint:gochecknoinits // cobra command registration
func init() {
	RootCmd.AddCommand(addCmd)

	addCmd.Flags().Int64Var(&ticketID, "ticket-id", 0, "the ID of the ticket to add to")
	addCmd.Flags().Float64Var(&amount, "amount", 0, "the amount to add")
}
