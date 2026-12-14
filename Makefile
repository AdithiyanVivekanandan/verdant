.PHONY: dev backend frontend build test status help

help:
	@echo "Verdant - Smart Irrigation Platform (Next.js + FastAPI + ML + TimescaleDB)"
	@echo "  make dev     - Start Docker Compose stack"
	@echo "  make status  - Check Docker Compose service status"

dev:
	@docker compose up -d --build

status:
	@docker compose ps
