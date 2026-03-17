test:
	go test -v -race ./...

lint:
	golangci-lint --file ~/.config/golangci-lint/golangci-lint.yml run --timeout 5m

format:
	fd -e go -E '*.pb.go' | xargs gofumpt -w
	fd -e go -E '*.pb.go' | xargs goimports -w -local git.sr.ht/~mr_mattr/slowmonster
