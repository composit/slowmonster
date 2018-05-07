// Copyright © 2017 Matt Rose <EMAIL ADDRESS>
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

	"github.com/composit/slowmo/cli/pkg/app"
	"github.com/composit/slowmo/cli/pkg/interact"
	homedir "github.com/mitchellh/go-homedir"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile string
	session *app.Session
)

// RootCmd represents the base command when called without any subcommands
var RootCmd = &cobra.Command{
	Use:   "slowmo",
	Short: "A tracker of times and things",
	Long: `A tracker of the following:
  * times
  * things`,
	// Uncomment the following line if your bare application
	// has an action associated with it:
	//	Run: func(cmd *cobra.Command, args []string) { },
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := RootCmd.Execute(); err != nil {
		session.Displayln(err)
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.
	RootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.slowmo.yaml)")

	// Cobra also supports local flags, which will only run
	// when this action is called directly.
	RootCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

// initConfig reads in config file and ENV variables if set.
func initConfig() {
	session = &app.NewSession{
		Interactor: &interact.Terminal{editor: "vim"},
	}

	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		// Find home directory.
		home, err := homedir.Dir()
		if err != nil {
			session.Displayln(err)
			os.Exit(1)
		}

		// Search config in home directory with name ".slowmo" (without extension).
		viper.AddConfigPath(home)
		viper.AddConfigPath(".")
		viper.SetConfigName(".slowmo")
	}

	viper.AutomaticEnv() // read in environment variables that match

	// If a config file is found, read it in.
	if err := viper.ReadInConfig(); err == nil {
		session.Displayln("Using config file:", viper.ConfigFileUsed())
	}

	session.API.URL = viper.GetString("api.url")
	if session.API.URL == "" {
		session.Displayln("API URL is required")
		os.Exit(1)
	}

	session.API.TokenFile = viper.GetString("api.tokenfile")
	if session.API.TokenFile == "" {
		session.Displayln("Token file is required")
		os.Exit(1)
	}

	locStr := viper.GetString("local.location")
	var err error
	session.CLI.Location, err = getLocation(locStr)
	if err != nil {
		session.Displayf("bad time zone location given: %s\n", locStr)
		os.Exit(1)
	}

	//TODO make this configurable
	editor := "vim"

	session := session.NewSession(baseURL, tokenFile, editor, location)
}

func getLocation(locStr string) (*time.Location, error) {
	if locStr == "" {
		return time.Local, nil
	}

	return time.LoadLocation(locStr)
}
