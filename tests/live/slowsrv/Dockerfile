# File Dockerfile builds the slow HTTP server of the live tests in two stages (ADR-0022 item 5): the official Go image compiles main.go,
# and the official Alpine image runs the binary. Both tags are fixed, and make live builds the image before the tests run.

FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 go build -trimpath -o /out/slowsrv main.go

FROM alpine:3.24
COPY --from=build /out/slowsrv /usr/local/bin/slowsrv
USER nobody
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/slowsrv"]
