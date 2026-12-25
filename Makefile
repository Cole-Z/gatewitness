.PHONY: build test vet lint demo clean

build:
	go build -o bin/gatewitness ./cmd/gatewitness

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

lint:
	"$(shell go env GOPATH)/bin/staticcheck" ./...

demo: build
	./bin/gatewitness demo

clean:
	rm -rf bin/
