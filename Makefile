COMPOSE := docker compose --env-file .env -f infra/docker-compose.yml
MIGRATE := $(COMPOSE) run --rm migrate

GO_IMAGE := golang:1.26
GOLANGCI_IMAGE := golangci/golangci-lint:v2.16.0
GO_RUN := docker run --rm -v "$(CURDIR)/api:/src" -v queuetix-go-mod:/go/pkg/mod -v queuetix-go-cache:/root/.cache -w /src

NPM := npm --prefix web
WEB_DEPS := web/node_modules/.package-lock.json

ifneq ($(OS),Windows_NT)
MIGRATE_NEW_USER := --user $(shell id -u):$(shell id -g)
endif

.PHONY: up down migrate-up migrate-down migrate-new test test-api test-web lint lint-api lint-web

up:
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) down

migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down 1

migrate-new:
	$(if $(strip $(name)),,$(error usage: make migrate-new name=<name>))
	$(COMPOSE) run --rm --no-deps $(MIGRATE_NEW_USER) migrate create -ext sql -dir /migrations -seq -digits 4 $(name)

test: test-api test-web

test-api:
	$(GO_RUN) $(GO_IMAGE) go test ./... -race

test-web: $(WEB_DEPS)
	$(NPM) test

lint: lint-api lint-web

lint-api:
	$(GO_RUN) $(GOLANGCI_IMAGE) golangci-lint run

lint-web: $(WEB_DEPS)
	$(NPM) run lint

$(WEB_DEPS): web/package.json web/package-lock.json
	$(NPM) ci
