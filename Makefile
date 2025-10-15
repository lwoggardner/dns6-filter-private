.PHONY: build build-arm64 clean test

build:
	go build -o dns6-filter-private

build-arm64:
	GOOS=linux GOARCH=arm64 go build -o dns6-filter-private-arm64

clean:
	rm -f dns6-filter-private dns6-filter-private-arm64

test:
	go test -v
