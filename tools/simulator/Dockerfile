# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build

WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/simulator ./cmd/simulator

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=build /out/simulator /app/simulator
COPY scenarios /app/scenarios
EXPOSE 8090
USER nobody
ENV SCENARIOS_PATH=/app/scenarios/scenarios.json
ENTRYPOINT ["/app/simulator"]
