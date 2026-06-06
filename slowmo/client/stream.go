package client

import (
	"errors"
	"fmt"
	"io"
)

// collectStream reads all messages from a gRPC server stream into a slice.
func collectStream[T any](stream interface{ Recv() (T, error) }) ([]T, error) {
	var items []T

	for {
		item, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return items, nil
		}

		if err != nil {
			return items, fmt.Errorf("receiving from stream: %w", err)
		}

		items = append(items, item)
	}
}
