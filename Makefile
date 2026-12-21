run:
	set -a && source .env && set +a && go run ./cmd/main.go

clean:
	rm -rf bin

test:
	go test ./...