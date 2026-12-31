.PHONY: run
run:
	go build -o bin/swift ./cmd
	./bin/swift

clean:
	rm -rf bin

test:
	go test ./...
.PHONY: browser-image browser-test
browser-image:
	docker build -t swift-browser:v2 browser-service

browser-test: browser-image
	BROWSER_INTEGRATION=1 go test -count=1 ./internal/agent/browser
