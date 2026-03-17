generate:
	protoc --go_out=. --go-grpc_out=. api/*.proto

test:
	go test -race ./...

lint:
	golangci-lint run --config ~/.config/golangci-lint/golangci-lint.yml --timeout 5m

format:
	fd -e go -E '*.pb.go' | xargs gofumpt -w
	fd -e go -E '*.pb.go' | xargs goimports -w -local git.sr.ht/~mr_mattr/slowmonster
