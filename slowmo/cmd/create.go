// Copyright © 2017 Matt Rose <matt@composition9.com>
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

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/tickets"
)

//nolint:gochecknoglobals // cobra flag variable
var description string

// createCmd represents the create command
//
//nolint:gochecknoglobals // cobra command infrastructure
var createCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a ticket",
	Long:  `Create a new ticket`,
	Run: func(_ *cobra.Command, _ []string) {
		if err := tickets.Create(apiClient, u, description); err != nil {
			u.Displayln(err)
			os.Exit(1)
		}
	},
}

//nolint:gochecknoinits // cobra command registration
func init() {
	RootCmd.AddCommand(createCmd)

	createCmd.Flags().StringVar(&description, "description", "", "the description of the ticket to create")
}
