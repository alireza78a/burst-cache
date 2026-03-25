FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /burstcache ./cmd/burstcache

FROM alpine:3.19
RUN apk add --no-cache ca-certificates
COPY --from=build /burstcache /usr/local/bin/burstcache
ENTRYPOINT ["burstcache"]
