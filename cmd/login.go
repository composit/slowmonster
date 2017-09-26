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
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
	"strings"
	"syscall"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"golang.org/x/crypto/ssh/terminal"
)

type user struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token  string `json: "token"`
	Errors string `json: "errors"`
}

var (
	email    string
	password string
)

const (
	url = "http://amplerecompense.com:3000/api/sessions"
)

// loginCmd represents the login command
var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to slowmonster",
	Long: `Log in to slowmonster using the email and password of an existing user.
Your session token is saved in ~/.slowmo-token.
Currently, logged in sessions persist indefinitely.`,
	Run: func(cmd *cobra.Command, args []string) {
		if err := getEmail(); err != nil {
			panic(err)
		}

		if err := getPwd(); err != nil {
			panic(err)
		}

		resp, err := callLogin()
		if err != nil {
			panic(err)
		}

		if resp.Errors != "" {
			fmt.Println(resp.Errors)
			os.Exit(1)
		}

		fmt.Printf("Got the token! %s\n", resp.Token)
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

	loginCmd.Flags().StringVar(&email, "email", "", "the email of the slowmonster user to log in as")
}

func getEmail() error {
	if email == "" {
		reader := bufio.NewReader(os.Stdin)

		fmt.Print("Email, please: ")

		e, err := reader.ReadString('\n')
		if err != nil {
			return errors.Wrap(err, "Email broke a thing")
		}

		email = strings.TrimSpace(e)

		return nil
	}

	return nil
}

func getPwd() error {
	fmt.Print("Password, please: ")

	bytePassword, err := terminal.ReadPassword(int(syscall.Stdin))
	fmt.Println("")
	if err != nil {
		return errors.Wrap(err, "Password broke a thing")
	}

	password = strings.TrimSpace(string(bytePassword))

	return nil
}

func callLogin() (*loginResponse, error) {
	fmt.Printf("login called for %s - %s\n", email, password)

	body := struct {
		User user `json:"user"`
	}{
		User: user{
			Email:    email,
			Password: password,
		},
	}

	b, err := json.Marshal(body)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to build the request body")
	}

	// Build the request
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(b))
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to create the request")
	}
	req.Header.Set("Content-Type", "application/json")

	// For control over HTTP client headers,
	// redirect policy, and other settings,
	// create a Client
	// A Client is an HTTP client
	client := &http.Client{}

	// Send the request via a client
	// Do sends an HTTP request and
	// returns an HTTP response
	resp, err := client.Do(req)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed contacting the server")
	}

	// Callers should close resp.Body
	// when done reading from it
	// Defer the closing of the body
	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to read the response body")
	}

	fmt.Printf("### %s", string(rBody))
	var r *loginResponse
	if err := json.Unmarshal(rBody, &r); err != nil {
		return &loginResponse{}, errors.Wrap(err, "failed to process the server response")
	}

	return r, nil
}
