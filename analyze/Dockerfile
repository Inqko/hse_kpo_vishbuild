FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod .
COPY analyze/ ./analyze/
RUN CGO_ENABLED=0 go build -buildvcs=false -o /app ./analyze

FROM alpine:3.22
WORKDIR /app
COPY --from=build /app /usr/local/bin/analyze
ENTRYPOINT ["/usr/local/bin/analyze"]
