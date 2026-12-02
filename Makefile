.PHONY: up down logs build ps restart

up:
	docker compose up -d

down:
	docker compose down

logs:
	docker compose logs -f

build:
	docker compose build

ps:
	docker compose ps

restart:
	docker compose restart

env:
	@if [ ! -f .env ]; then \
		echo ".env not found. Create it with:"; \
		echo "echo 'YM_TOKEN=your_token' > .env"; \
		exit 1; \
	fi
	@echo ".env found"
	@grep -E '^YM_TOKEN=' .env | sed 's/=.*/=***/' || echo "YM_TOKEN not set in .env"

clean:
	@echo "🧹 Cleaning local artifacts..."
	@rm -rf api/bin fetcher/.venv
	@echo "🧹 Cleaning Docker resources..."
	@docker compose down -v --remove-orphans 2>/dev/null || true
	@docker compose rm -f -v 2>/dev/null || true

help:
	@echo "Available commands:"
	@echo "  make dev       — run locally (Go + Python socket server)"
	@echo "  make up        — start containers in background"
	@echo "  make down      — stop containers"
	@echo "  make logs      — follow container logs"
	@echo "  make build     — rebuild images"
	@echo "  make ps        — list running containers"
	@echo "  make restart   — restart containers"
	@echo "  make env       — check .env file"
	@echo "  make clean     — remove local artifacts + Docker volumes"
	@echo "  make help      — show this message"
