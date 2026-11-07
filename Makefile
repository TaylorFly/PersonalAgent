build:
	go build -o bin/app

run:
	./bin/app

clean:
	rm -rf bin

test:
	go test ./internal/agent/ -run TestDocker -v -count=1