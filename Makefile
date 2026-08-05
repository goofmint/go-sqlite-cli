.PHONY: build test clean

build:
	go build -o sqlite .

test:
	go test -v ./...

clean:
	rm -f sqlite
