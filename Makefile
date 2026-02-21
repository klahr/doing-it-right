.PHONY: build test clean

build:
	cd dir && go build -o ../bin/dir .

test:
	cd protocol && go test ./...
	cd engine && go test ./...
	cd dir && go test ./...

clean:
	rm -rf bin/

run:
	cd dir && go run . $(ARGS)
