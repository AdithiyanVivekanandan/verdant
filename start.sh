#!/usr/bin/env bash
set -e

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "=========================================================="
echo " Starting Verdant Refactored Stack"
echo " Backend:  Go Fiber API (:8004)"
echo " Frontend: SvelteKit (:5173)"
echo " Database: Supabase PostgreSQL"
echo " AI:       Ollama (mashriram/sarvam-1, llama3.2)"
echo " ML:       Embedded Random Forest 24h Forecaster"
echo "=========================================================="

# Check if Go backend is already running
if curl -s http://127.0.0.1:8004/health >/dev/null 2>&1; then
    echo "Go backend is already running on port 8004."
else
    echo "Starting Go backend on port 8004..."
    cd "$DIR/infosys/api"
    nohup ./server </dev/null >/tmp/verdant_api.log 2>&1 & disown
    sleep 1
    echo "Go backend started."
fi

# Check if Svelte frontend is already running
if curl -s -I http://127.0.0.1:5173/ >/dev/null 2>&1; then
    echo "Svelte frontend is already running on port 5173."
else
    echo "Starting SvelteKit frontend on port 5173..."
    cd "$DIR/infosys/web"
    nohup npm run dev -- --host 0.0.0.0 --port 5173 </dev/null >/tmp/verdant_web.log 2>&1 & disown
    sleep 2
    echo "Svelte frontend started."
fi

echo ""
echo "Platform Ready:"
echo "  Frontend URL: http://localhost:5173"
echo "  Backend URL:  http://localhost:8004"
echo "  Health Check: http://localhost:8004/health"
echo "=========================================================="
