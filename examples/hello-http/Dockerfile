# Default: Go binary on 8080 (SAP Application spec.port default).
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /hello-http main.go

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /hello-http /hello-http
EXPOSE 8080
ENTRYPOINT ["/hello-http"]
