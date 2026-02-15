FROM golang:1.25-alpine AS build

WORKDIR /src

# Copy module files first for layer caching
COPY protocol/go.mod protocol/
COPY server/go.mod server/go.sum server/
RUN cd server && go mod download

# Copy source
COPY protocol/ protocol/
COPY server/ server/

RUN cd server && CGO_ENABLED=0 go build -o /bin/server .

FROM alpine:3.21

RUN apk add --no-cache ca-certificates
COPY --from=build /bin/server /usr/local/bin/server

EXPOSE 8080

ENTRYPOINT ["server"]
CMD ["-addr", ":8080"]
