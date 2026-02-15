.PHONY: build build-server build-client test clean

build: build-server build-client

build-server:
	cd server && go build -o ../bin/server .

build-client:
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
