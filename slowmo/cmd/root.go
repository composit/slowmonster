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

// Package cmd provides the cobra CLI commands for slowmo.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	homedir "github.com/mitchellh/go-homedir"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

const defaultEditor = "vim"

//nolint:gochecknoglobals // cobra command infrastructure
var (
	cfgFile   string
	verbose   bool
	apiClient *client.Session
	u         ui.Interactor
)

// RootCmd represents the base command when called without any subcommands
//
//nolint:gochecknoglobals // cobra command infrastructure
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
	exitCode := run()

	closeConn()

	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func run() int {
	if err := RootCmd.Execute(); err != nil {
		//nolint:godox // known improvement
		// TODO: would it make sense to initialize u earlier?
		if u == nil {
			// u has not been initialized
			fmt.Println(err) //nolint:forbidigo // CLI output, u not initialized yet
		} else {
			u.Displayln(err)
		}

		return 1
	}

	return 0
}

func closeConn() {
	if err := apiClient.CloseConn(); err != nil {
		if u != nil {
			u.Displayln(err)
		}
	}
}

//nolint:gochecknoinits // cobra command registration
func init() {
	cobra.OnInitialize(initConfig)

	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.
	RootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.slowmo.yaml)")
	RootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose logging")

	// Cobra also supports local flags, which will only run
	// when this action is called directly.
	RootCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

// initConfig reads in config file and ENV variables if set.
func initConfig(ctx context.Context) {
	if verbose {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})))
	}

	editorName := viper.GetString("editor")
	if editorName == "" {
		editorName = defaultEditor
	}

	u = ui.NewTerminal(editorName, time.Local) //nolint:gosmopolitan // default to local timezone

	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		// Find home directory.
		home, err := homedir.Dir()
		if err != nil {
			u.Displayln(err)
			os.Exit(1)
		}

		// Search config in home directory with name ".slowmo" (without extension).
		viper.AddConfigPath(home)
		viper.AddConfigPath(".")
		viper.SetConfigName(".slowmo")

		viper.SetEnvPrefix("slowmo")
		viper.AutomaticEnv() // read in environment variables that match
	}

	// If a config file is found, read it in.
	if err := viper.ReadInConfig(); err == nil {
		slog.InfoContext(context.Background(), "Using config file", "file", viper.ConfigFileUsed())
		u.Displayln("Using config file:", viper.ConfigFileUsed())
	}

	if err := setClient(); err != nil {
		u.Displayf("Error setting up API connection: %s\n", err)
		os.Exit(1)
	}

	locStr := viper.GetString("local.location")

	location, err := getLocation(locStr)
	if err != nil {
		u.Displayf("bad time zone location given: %s\n", locStr)
		os.Exit(1)
	}

	u.SetLocation(location)
}

func getLocation(locStr string) (*time.Location, error) {
	if locStr == "" {
		return time.Local, nil //nolint:gosmopolitan // default to local timezone
	}

	loc, err := time.LoadLocation(locStr)
	if err != nil {
		return nil, fmt.Errorf("failed to load location %q: %w", locStr, err)
	}

	return loc, nil
}

var (
	// ErrAPIURLRequired is returned when the API URL is not configured.
	ErrAPIURLRequired = errors.New("api URL is required")
	// ErrAPIPortRequired is returned when the API port is not configured.
	ErrAPIPortRequired = errors.New("api port is required")
	// ErrTokenFileRequired is returned when the token file is not configured.
	ErrTokenFileRequired = errors.New("token file is required")
)

func setClient() error {
	baseURL := viper.GetString("api_url")
	if baseURL == "" {
		return ErrAPIURLRequired
	}

	port := viper.GetInt("api_port")
	if port == 0 {
		return ErrAPIPortRequired
	}

	tokenFile := viper.GetString("api_tokenfile")
	if tokenFile == "" {
		return ErrTokenFileRequired
	}

	insecure := viper.GetBool("api_insecure")

	var err error
	if apiClient, err = client.NewSession(baseURL, port, tokenFile, insecure); err != nil {
		return fmt.Errorf("error setting up API connection: %w", err)
	}

	return nil
}
