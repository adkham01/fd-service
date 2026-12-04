# Goals Hub. Run `make` to list the tasks.

BINARY      := goals-hub
GIT_SHA     := $(shell git rev-parse HEAD 2>/dev/null || echo dev)
GOLANGCI    := v2.15.0
# Terraform from its official image, run as you so that it leaves no root-owned files behind.
TERRAFORM   := docker run --rm --user "$(shell id -u):$(shell id -g)" -e HOME=/tmp -v "$(CURDIR)/terraform:/tf" -w /tf hashicorp/terraform:1.17

# Settings come from .env if it exists: plain KEY=value lines, no quotes, no $ or # in values.
ifneq (,$(wildcard .env))
include .env
export
endif

# The local PostgreSQL from docker-compose.yml, unless .env says otherwise.
POSTGRES_URL      ?= postgres://postgres:password@127.0.0.1:5432/postgres?sslmode=disable
TEST_DATABASE_URL ?= $(POSTGRES_URL)
export POSTGRES_URL

# Where the image is published and which environment it is promoted to.
AWS_REGION     ?= us-east-1
AWS_ACCOUNT_ID ?= $(shell aws sts get-caller-identity --query Account --output text 2>/dev/null)
ECR_REPOSITORY ?= goals-hub
ECR_REGISTRY   := $(AWS_ACCOUNT_ID).dkr.ecr.$(AWS_REGION).amazonaws.com
ENVIRONMENT    ?= staging

.DEFAULT_GOAL := help
.PHONY: help build run test test-integration cover fmt vet lint tidy check \
        up down reset db logs psql migrate migrate-status seed docker-build \
        tf-check ecr-login publish promote deploy clean

help: ## Show this list
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

##@ Develop

build: ## Build the binary into bin/
	go build -trimpath -o bin/$(BINARY) ./cmd/$(BINARY)

run: ## Run the server on your machine (needs .env and `make db migrate`)
	go run ./cmd/$(BINARY) serve

test: ## Run the tests that need no database
	go test -race -cover ./...

test-integration: ## Run all tests, including the PostgreSQL ones (needs `make db`)
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -cover -count=1 ./...

cover: ## Write coverage.out and print the total (PostgreSQL tests included)
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

fmt: ## Format the code
	gofmt -w .

vet: ## Run go vet
	go vet ./...

lint: ## Run golangci-lint (through Docker if it isn't installed)
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; \
	else docker run --rm -v "$(CURDIR):/app" -w /app golangci/golangci-lint:$(GOLANGCI) golangci-lint run; fi

tidy: ## Tidy go.mod and go.sum
	go mod tidy

check: fmt vet lint test ## Everything CI checks before the tests that need a database

##@ Database and local stack

db: ## Start only PostgreSQL (port 5432)
	docker compose up --detach --wait postgres

migrate: ## Apply the database migrations
	go run ./cmd/$(BINARY) migrate

migrate-status: ## Show which migrations have been applied
	go run ./cmd/$(BINARY) migrate status

seed: ## Replace the local data with demo data (deletes everything first)
	docker compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 < scripts/seed.sql

psql: ## Open a psql shell on the local database
	docker compose exec postgres psql -U postgres

up: ## Build and start PostgreSQL, the migrations and the app
	docker compose up --build --detach --wait

down: ## Stop everything and keep the data
	docker compose down --remove-orphans

reset: ## Stop everything and delete the database volume
	docker compose down --remove-orphans --volumes

logs: ## Follow the logs of the local stack
	docker compose logs --follow

docker-build: ## Build the Docker image as goals-hub:local
	docker build --tag goals-hub:local .

##@ Infrastructure and release

tf-check: ## Check the Terraform: format, validate and a mocked plan (through Docker; downloads providers)
	$(TERRAFORM) fmt -check -recursive
	$(TERRAFORM) init -backend=false -input=false
	$(TERRAFORM) validate
	$(TERRAFORM) test

ecr-login: ## Sign in to Amazon ECR
	aws ecr get-login-password --region $(AWS_REGION) | docker login --username AWS --password-stdin $(ECR_REGISTRY)

publish: ecr-login ## Build the image for linux/amd64 and push it tagged with the commit SHA
	docker buildx build --platform linux/amd64 --tag $(ECR_REGISTRY)/$(ECR_REPOSITORY):$(GIT_SHA) --push .

promote: ecr-login ## Tag the pushed image of this commit for ENVIRONMENT (staging by default)
	docker buildx imagetools create --tag $(ECR_REGISTRY)/$(ECR_REPOSITORY):$(ENVIRONMENT) $(ECR_REGISTRY)/$(ECR_REPOSITORY):$(GIT_SHA)

deploy: ## Run the migrations on ECS and roll out the promoted image (needs Terraform state access)
	ECS_CLUSTER_NAME="$$(terraform -chdir=terraform output -raw cluster_name)" \
	ECS_SERVICE_NAME="$$(terraform -chdir=terraform output -raw service_name)" \
	ECS_CONTAINER_NAME="$$(terraform -chdir=terraform output -raw container_name)" \
	./scripts/deploy.sh

clean: ## Delete build output
	rm -rf bin coverage.out
