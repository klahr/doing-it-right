FROM golang:1.25-alpine AS build
WORKDIR /src
COPY protocol/ protocol/
COPY server/ server/
COPY dir/ dir/
RUN cd dir && go build -o /bin/dir .

FROM alpine:3.21
COPY --from=build /bin/dir /usr/local/bin/dir
ENTRYPOINT ["dir"]
