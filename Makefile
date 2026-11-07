build:
	go build -o bin/app

run:
	./bin/app

clean:
	rm -rf bin

test_agent:
	go test ./internal/agent/ -run TestAgent -v -count=1