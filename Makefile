run:
	go run ./cmd/main.go

clean:
	rm -rf bin

test:
	go test ./...