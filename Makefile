COMPOSE := docker compose --env-file .env -f infra/docker-compose.yml
MIGRATE := $(COMPOSE) run --rm migrate

GOLANGCI_IMAGE := golangci/golangci-lint:v2.16.0
GOLANGCI := docker run --rm -v "$(CURDIR)/api:/src" -v queuetix-golangci-mod:/go/pkg/mod -v queuetix-golangci-cache:/root/.cache -w /src $(GOLANGCI_IMAGE)

NPM := npm --prefix web
WEB_DEPS := web/node_modules/.package-lock.json

ifneq ($(OS),Windows_NT)
MIGRATE_NEW_USER := --user $(shell id -u):$(shell id -g)
endif

.PHONY: up down migrate-up migrate-down migrate-new seed-admin seed-events seed-users reconcile-fix mock-pay loadtest loadtest-verify test test-api test-web lint lint-api lint-web

up:
	$(COMPOSE) up -d --build --wait

down:
	$(COMPOSE) --profile "*" down

migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down 1

migrate-new:
	$(if $(strip $(name)),,$(error usage: make migrate-new name=<name>))
	$(COMPOSE) run --rm --no-deps $(MIGRATE_NEW_USER) migrate create -ext sql -dir /migrations -seq -digits 4 $(name)

seed-admin:
	$(COMPOSE) run --rm --build seed admin

seed-events:
	$(COMPOSE) run --rm --build seed events

seed-users:
	@mkdir -p loadtest
	$(COMPOSE) build seed
	$(COMPOSE) run --rm -T seed users $(or $(N),10000) $(TTL) > loadtest/users.csv

reconcile-fix:
	$(if $(strip $(EVENT)),,$(error usage: make reconcile-fix EVENT=<event slug or id>))
	$(COMPOSE) run --rm --build ops reconcile-fix $(EVENT)

loadtest:
	$(if $(strip $(SCENARIO)),,$(error usage: make loadtest SCENARIO=<name>, see loadtest/README.md))
	sh loadtest/run.sh $(SCENARIO)

loadtest-verify:
	sh loadtest/verify.sh $(EVENT)

mock-pay:
	$(if $(strip $(ORDER)),,$(error usage: make mock-pay ORDER=<order id> [STATUS=settlement|pending|cancel|expire|deny]))
	$(COMPOSE) run --rm --build ops mock-pay $(ORDER) $(STATUS)

test: test-api test-web

test-api:
	$(COMPOSE) run --rm api-test

test-web: $(WEB_DEPS)
	$(NPM) test

lint: lint-api lint-web

lint-api:
	$(GOLANGCI) golangci-lint run

lint-web: $(WEB_DEPS)
	$(NPM) run lint

$(WEB_DEPS): web/package.json web/package-lock.json
	$(NPM) ci
