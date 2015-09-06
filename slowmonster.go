package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
)

func main() {
	command := os.Args[1]
	taskId := os.Args[2]
	switch command {
	case "start":
		startTask(taskId, "http://example.com")
	}
}

func startTask(taskId string, address string) bool {
	resp, err := http.PostForm(address, url.Values{"id": {taskId}})
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()

	fmt.Printf("Started: %s\n", taskId)
	return true
}
