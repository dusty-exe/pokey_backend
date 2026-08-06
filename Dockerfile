FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /pokey \
    ./cmd/server

FROM scratch

COPY --from=build /pokey /pokey

USER 65532:65532
EXPOSE 8080

ENTRYPOINT ["/pokey"]