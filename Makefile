run:
	go run ./cmd/main.go

clean:
	rm -rf bin

test:
	go test ./internal/agent/ -run TestDocker -v -count=1