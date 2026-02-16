.PHONY: build test clean

build:
	cd client && go build -o ../bin/client .

test:
	cd protocol && go test ./...
	cd server && go test ./...
	cd client && go test ./...

clean:
	rm -rf bin/

run:
	cd client && go run . $(ARGS)
