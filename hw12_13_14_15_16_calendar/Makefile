BIN_DIR := ./bin
BIN_CALENDAR := "$(BIN_DIR)/calendar"
BIN_SCHEDULER := "$(BIN_DIR)/calendar_scheduler"
BIN_SENDER := "$(BIN_DIR)/calendar_sender"
DOCKER_IMG="calendar:develop"

GIT_HASH := $(shell git log --format="%h" -n 1)
LDFLAGS := -X main.release="develop" -X main.buildDate=$(shell date -u +%Y-%m-%dT%H:%M:%S) -X main.gitHash=$(GIT_HASH)

#Postgres
POSTGRES_USER ?= postgres
POSTGRES_PASSWORD ?= password
POSTGRES_DB ?= calendar
POSTGRES_PORT ?= 5435
POSTGRES_CONTAINER := postgres-calendar
POSTGRES_DSN ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable

#RabbitMQ
RABBIT_USER ?= rabbit
RABBIT_PASSWORD ?= password
RABBIT_PORT ?= 5672
RABBIT_PORT_UI ?= 15672
RABBIT_CONTAINER := rabbitmq

#Protobuf / gRPC (ДЗ13)
BUF_VERSION ?= v1.50.0
PROTOC_GEN_GO_VERSION ?= v1.36.12
PROTOC_GEN_GRPC_VERSION ?= v1.5.1
GOBIN := $(shell go env GOPATH)/bin


run-postgres:
	docker run -d --name $(POSTGRES_CONTAINER) \
	-e POSTGRES_USER=$(POSTGRES_USER) \
	-e POSTGRES_PASSWORD=$(POSTGRES_PASSWORD) \
	-e POSTGRES_DB=$(POSTGRES_DB) \
	-p $(POSTGRES_PORT):5432 \
	-v postgres-data:/var/lib/postgresql/data \
	postgres:17

run-rabbit:
	docker run -d --name $(RABBIT_CONTAINER) \
	-p $(RABBIT_PORT):5672 \
	-p $(RABBIT_PORT_UI):15672 \
	-e RABBITMQ_DEFAULT_USER=$(RABBIT_USER) \
	-e RABBITMQ_DEFAULT_PASS=$(RABBIT_PASSWORD) \
	rabbitmq:management

build:
	go build -v -o $(BIN_CALENDAR) -ldflags "$(LDFLAGS)" ./cmd/calendar
	go build -v -o $(BIN_SCHEDULER) -ldflags "$(LDFLAGS)" ./cmd/calendar_scheduler
	go build -v -o $(BIN_SENDER) -ldflags "$(LDFLAGS)" ./cmd/calendar_sender

run: build
	$(BIN_CALENDAR) -config ./configs/config.yaml

run-scheduler: build
	$(BIN_SCHEDULER) -config ./configs/scheduler_config.yaml

run-sender: build
	$(BIN_SENDER) -config ./configs/sender_config.yaml

build-img:
	docker build \
		--build-arg=LDFLAGS="$(LDFLAGS)" \
		-t $(DOCKER_IMG) \
		-f build/Dockerfile .

run-img: build-img
	docker run $(DOCKER_IMG)

version: build
	$(BIN_CALENDAR) version

test:
	go test -race ./...

test-integration:
	go test -race ./internal/storage/sql

migrate:
	goose -dir ./migrations postgres "$(POSTGRES_DSN)" up

# Ставит рядом с кодом компилятор protobuf (buf) и плагины go/go-grpc.
# protoc как бинарник не нужен: buf умеет компилировать .proto сам.
install-proto-deps:
	@if ! command -v buf >/dev/null 2>&1; then \
		GOBIN="$(GOBIN)" go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION); \
	fi
	@if ! command -v protoc-gen-go >/dev/null 2>&1; then \
		GOBIN="$(GOBIN)" go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION); \
	fi
	@if ! command -v protoc-gen-go-grpc >/dev/null 2>&1; then \
		GOBIN="$(GOBIN)" go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GRPC_VERSION); \
	fi

# generate - генерация кода gRPC-сервера из Protobuf-спецификаций (ДЗ13).
# Директива //go:generate объявлена в пакете api (api/generate.go).
generate: install-proto-deps
	PATH="$(GOBIN):$$PATH" go generate ./...

install-lint-deps:
	@if ! command -v golangci-lint >/dev/null 2>&1 || ! golangci-lint --version | grep -q 'version 2.15.0'; then \
		GOBIN="$(shell go env GOPATH)/bin" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0; \
	fi

lint: install-lint-deps
	golangci-lint run --timeout=2m ./...

.PHONY: build run run-scheduler run-sender build-img run-img version test test-integration lint migrate generate install-proto-deps install-lint-deps
