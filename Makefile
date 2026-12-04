.PHONY: all dev backend frontend build test test-api status ollama help

help:
	@echo "Verdant - Smart Irrigation & Agronomic Intelligence Platform (Next.js + FastAPI)"
	@echo ""
	@echo "Available targets:"
	@echo "  make dev         - Start FastAPI backend (:8004) and Next.js frontend (:3000)"
	@echo "  make backend     - Run the FastAPI backend on port 8004"
	@echo "  make frontend    - Run the Next.js frontend on port 3000"
	@echo "  make build       - Build Next.js production bundle"
	@echo "  make test        - Run FastAPI pytest suite and Next.js typecheck/build"
	@echo "  make test-api    - Run live API end-to-end integration tests"
	@echo "  make status      - Check health of backend, frontend, and Ollama"

dev:
	@bash start.sh

backend:
	@cd infosys/backend && venv/bin/python -m uvicorn app.main:app --host 0.0.0.0 --port 8004 --reload

frontend:
	@cd infosys/frontend && npm run dev -- -p 3000

build:
	@cd infosys/frontend && npm run build

test:
	@cd infosys/backend && venv/bin/python -m pytest -q
	@cd infosys/frontend && npx tsc --noEmit && npm run build

test-api:
	@python3 test_stack.py

status:
	@echo "Backend Health:"
	@curl -s http://127.0.0.1:8004/api/v1/health/detailed || echo "Backend offline"
	@echo ""
	@echo "Frontend Health:"
	@curl -s -I http://127.0.0.1:3000/ | head -n 3 || echo "Frontend offline"
	@echo ""
	@echo "Ollama Status:"
	@curl -s http://127.0.0.1:11434/api/tags | grep -q "models" && echo "Ollama running" || echo "Ollama offline"
