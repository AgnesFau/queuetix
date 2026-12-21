FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM alpine:3.22 AS base
RUN adduser -D -H -u 10001 app
USER app

FROM base AS seed
COPY --from=build /out/seed /usr/local/bin/seed
ENTRYPOINT ["seed"]

FROM base AS ops
COPY --from=build /out/ops /usr/local/bin/ops
ENTRYPOINT ["ops"]

FROM base AS worker
COPY --from=build /out/worker /usr/local/bin/worker
ENTRYPOINT ["worker"]

FROM base AS api
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
ENTRYPOINT ["api"]
