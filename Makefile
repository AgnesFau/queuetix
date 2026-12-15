COMPOSE := docker compose --env-file .env -f infra/docker-compose.yml
MIGRATE := $(COMPOSE) run --rm migrate

ifneq ($(OS),Windows_NT)
MIGRATE_NEW_USER := --user $(shell id -u):$(shell id -g)
endif

.PHONY: migrate-up migrate-down migrate-new

migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down 1

migrate-new:
	$(if $(strip $(name)),,$(error usage: make migrate-new name=<name>))
	$(COMPOSE) run --rm --no-deps $(MIGRATE_NEW_USER) migrate create -ext sql -dir /migrations -seq -digits 4 $(name)
