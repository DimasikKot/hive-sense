
.PHONY: generate-api
generate-api:
	@./scripts/generate.sh

.PHONY: up
up:
	docker compose up -d --build

.PHONY: down
down:
	docker compose down

.PHONY: down-reset
down-reset:
	docker compose down -v

.PHONY: cov
cov:
	@pkgs=$$(go list ./... | while read p; do d=$${p#hivesense/}; [ "$$d" = "$$p" ] && d=.; if ls "$$d"/*_test.go >/dev/null 2>&1; then echo "$$p"; fi; done | paste -sd, -); \
	go test -coverpkg="$$pkgs" -coverprofile=cover.out ./... && \
	go tool cover -func=cover.out | tail -1

.PHONY: test
test:
	go test ./...

.PHONY: mock
mock:
	mockery

.PHONY: logs
logs:
	docker compose logs -f $(or $(SVC),backend)
