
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

.PHONY: vet
vet:
	go vet ./cmd/... ./config/... ./internal/...

.PHONY: cov
cov:
	@sh scripts/coverage.sh

.PHONY: test
test:
	go test ./...

.PHONY: compose-config
compose-config:
	docker compose config -q

.PHONY: smoke
smoke:
	@sh scripts/smoke.sh

.PHONY: e2e
e2e:
	@sh scripts/e2e.sh

.PHONY: check
check: vet cov compose-config up smoke e2e

.PHONY: demo
demo: check

.PHONY: mock
mock:
	mockery

.PHONY: logs
logs:
	docker compose logs -f $(or $(SVC),backend)

.PHONY: logs-all
logs-all:
	docker compose logs -f
