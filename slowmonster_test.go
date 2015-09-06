package main

import (
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
)

func ExampleStartOutput() {
	startTask("testTask", "http://google.com")
	// Output: Started testTask
}

func TestStartHitsApi(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Hello, Client")
	}))
	defer testServer.Close()

	testServer.URL = "http://example.com"

	fmt.Printf("%s\n", testServer.URL)

	res, err := http.Get(testServer.URL)
	if err != nil {
		log.Fatal(err)
	}

	greeting, err := ioutil.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%s", greeting)
}
