.PHONY: build test clean

build:
	cd server && go build -o ../bin/server .
	cd client && go build -o ../bin/client .

test:
	cd protocol && go test ./...
	cd server && go test ./...
	cd client && go test ./...

clean:
	rm -rf bin/

run-server:
	cd server && go run . $(ARGS)

run-client:
	cd client && go run . $(ARGS)

run:
	cd client && go run . $(ARGS)
