# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder
WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG APP_VERSION=dev
ARG GIT_COMMIT=local
ARG BUILD_TIME=unknown

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -X 'main.AppVersion=${APP_VERSION}' -X 'main.GitCommit=${GIT_COMMIT}' -X 'main.BuildTime=${BUILD_TIME}'" \
    -o /out/server ./cmd/server

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /out/seeder ./cmd/seeder

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -X 'main.AppVersion=${APP_VERSION}' -X 'main.GitCommit=${GIT_COMMIT}' -X 'main.BuildTime=${BUILD_TIME}'" \
    -o /out/central ./cmd/central

FROM alpine:3.21
WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && mkdir -p /app/uploads /app/central-data/ota /app/central-data/apk

COPY --from=builder /out/server /app/server
COPY --from=builder /out/seeder /app/seeder
COPY --from=builder /out/central /app/central
COPY --from=builder /src/migrations /app/migrations

ENV PORT=8080 \
    UPLOAD_DIR=/app/uploads

EXPOSE 8080

CMD ["/app/server"]

