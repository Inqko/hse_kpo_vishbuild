FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod .
COPY gateway/ ./gateway/
RUN CGO_ENABLED=0 go build -buildvcs=false -o /app ./gateway

FROM alpine:3.22
WORKDIR /app
COPY --from=build /app /usr/local/bin/gateway
COPY gateway/index.html ./gateway/index.html
ENTRYPOINT ["/usr/local/bin/gateway"]
