.PHONY: all dev backend frontend build test test-api status ollama help

help:
	@echo "Verdant - Smart Irrigation & Agronomic Intelligence Platform"
	@echo ""
	@echo "Available targets:"
	@echo "  make dev         - Start both Go backend (:8004) and Svelte frontend (:5173)"
	@echo "  make backend     - Run the Go Fiber backend on port 8004"
	@echo "  make frontend    - Run the SvelteKit frontend on port 5173"
	@echo "  make build       - Build Go binary and SvelteKit production bundle"
	@echo "  make test        - Run tests on Go backend and SvelteKit"
	@echo "  make test-api    - Run comprehensive API test suite against running backend"
	@echo "  make ollama      - Check Ollama LLM and Sarvam AI models"
	@echo "  make status      - Check health of backend, frontend, and database"

dev:
	@echo "Starting Verdant platform..."
	@bash start.sh

backend:
	@cd infosys/api && go run cmd/server/main.go

frontend:
	@cd infosys/web && npm run dev

build:
	@echo "Building Go backend..."
	@cd infosys/api && go build -o server cmd/server/main.go
	@echo "Building SvelteKit frontend..."
	@cd infosys/web && npm run build
	@echo "Build complete."

test:
	@echo "Testing Go backend..."
	@cd infosys/api && go test ./...
	@echo "Checking SvelteKit build..."
	@cd infosys/web && npm run build

test-api:
	@python3 test_stack.py

ollama:
	@ollama list

status:
	@echo "Backend Health:"
	@curl -s http://127.0.0.1:8004/health || echo "Backend offline"
	@echo ""
	@echo "Frontend Health:"
	@curl -s -I http://127.0.0.1:5173/ | head -n 3 || echo "Frontend offline"
	@echo ""
	@echo "Ollama Status:"
	@curl -s http://127.0.0.1:11434/api/tags | grep -q "models" && echo "Ollama running" || echo "Ollama offline"
