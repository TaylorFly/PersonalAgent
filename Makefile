.PHONY: run
run:
	go run ./cmd

clean:
	rm -rf bin

test:
	go test ./...
.PHONY: browser-image browser-test
browser-image:
	docker build -t gin-browser:v2 browser-service

browser-test: browser-image
	BROWSER_INTEGRATION=1 go test -count=1 ./internal/agent/browser
