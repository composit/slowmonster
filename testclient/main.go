package main

import (
	"context"
	"log"

	"github.com/composit/slowmo/api"
	"google.golang.org/grpc"
)

func main() {
	var conn *grpc.ClientConn

	conn, err := grpc.Dial(":7777", grpc.WithInsecure())
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	defer conn.Close()

	c := api.NewTicketServClient(conn)

	response, err := c.GetTickets(context.Background(), &api.TicketQuery{UserId: 123})
	if err != nil {
		log.Fatalf("Error when calling List: %v", err)
	}

	log.Printf("Response from server: %#v", response)
}
