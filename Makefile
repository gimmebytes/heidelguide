.PHONY: run dev build test test-visual deps clean docker lint deploy docs docs-check

# Application
APP_NAME := heidelguide
BINARY := bin/server
CMD := ./cmd/server

# Deployment (SSH)
DEPLOY_HOST ?= gimmebytes-apps-prod
CONTAINER_NAME := $(APP_NAME)

# Deployment (Scaleway Serverless Containers)
SCW_REGISTRY ?= $(error SCW_REGISTRY is not set – add it to .envrc)
SCW_CONTAINER_ID ?= $(error SCW_CONTAINER_ID is not set – add it to .envrc)

# URLs for frontend dependencies
HTMX_URL := https://unpkg.com/htmx.org/dist/htmx.min.js
ALPINE_URL := https://unpkg.com/alpinejs/dist/cdn.min.js
TAILWIND_URL := https://cdn.tailwindcss.com/3.4.17
MERMAID_URL := https://cdn.jsdelivr.net/npm/mermaid@11.17.2/dist/mermaid.min.js

## run: Compile and start the application
run:
	go run $(CMD)

## dev: Start the application with hot-reload (requires Air), opens browser when ready
dev:
	@(until curl -s http://localhost:8080 > /dev/null 2>&1; do sleep 0.2; done; open http://localhost:8080) &
	air

## build: Compile the Go binary to bin/server
build:
	@mkdir -p bin
	go build -o $(BINARY) $(CMD)

## test: Run all Go unit tests
test:
	go test ./...

## lint: Run golangci-lint
lint:
	golangci-lint run

## deps: Download frontend dependencies (HTMX, Alpine.js, Tailwind CSS, Mermaid)
deps:
	@mkdir -p static/js static/css
	curl -sL -o static/js/htmx.min.js $(HTMX_URL)
	curl -sL -o static/js/alpine.min.js $(ALPINE_URL)
	curl -sL -o static/js/tailwind-cdn.js $(TAILWIND_URL)
	curl -sL -o static/js/mermaid.min.js $(MERMAID_URL)

## clean: Remove build artifacts and database
clean:
	rm -rf bin/
	rm -f heidelberg.db

## test-visual: Run Playwright visual regression tests
test-visual:
	cd tests && npx playwright test

## docker: Build the Docker image
docker:
	docker build -t $(APP_NAME) .

## deploy: Build Docker image and deploy to remote host via SSH
deploy: docker
	docker save $(APP_NAME):latest | gzip | ssh $(DEPLOY_HOST) "gunzip | docker load"
	ssh $(DEPLOY_HOST) "docker stop $(CONTAINER_NAME) 2>/dev/null || true"
	ssh $(DEPLOY_HOST) "docker rm $(CONTAINER_NAME) 2>/dev/null || true"
	ssh $(DEPLOY_HOST) "docker run -d --restart unless-stopped --name $(CONTAINER_NAME) -p 8080:8080 $(APP_NAME):latest"

## deploy-scw: Build amd64 image, push to Scaleway registry, redeploy container
deploy-scw:
	docker buildx build --platform=linux/amd64 -t $(SCW_REGISTRY)/$(APP_NAME):latest --push .
	scw container container redeploy container-id=$(SCW_CONTAINER_ID)

## docs: Regenerate the generated sections in README.md and docs/*.md
docs:
	go run ./cmd/docgen

## docs-check: Fail if generated docs are stale or docs reference missing files or symbols
docs-check:
	go run ./cmd/docgen -check
