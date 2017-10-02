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
	"fmt"
	"os"

	"github.com/composit/slowmo/slowmo"
	"github.com/spf13/cobra"
)

var username, password string

// loginCmd represents the login command
var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to slowmonster",
	Long: `Log in to slowmonster using the username and password of an existing user.
Your session token is saved in ~/.slowmo-token.
Currently, logged in sessions persist indefinitely.`,
	Run: func(cmd *cobra.Command, args []string) {
		sm := slowmo.NewSlowMo(baseURL)

		token, err := sm.Do(username, password)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		if err := slowmo.WriteToken(tokenFile, token); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		fmt.Printf("Logged in as %s to %s\n", username, baseURL)
	},
}

func init() {
	RootCmd.AddCommand(loginCmd)

	// Here you will define your flags and configuration settings.

	// Cobra supports Persistent Flags which will work for this command
	// and all subcommands, e.g.:
	// loginCmd.PersistentFlags().String("foo", "", "A help for foo")

	// Cobra supports local flags which will only run when this command
	// is called directly, e.g.:
	// loginCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")

	loginCmd.Flags().StringVar(&username, "username", "", "the username of the slowmonster user to log in as")
}
