#!/usr/bin/env bash
set -e

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "=========================================================="
echo " Starting Verdant Platform (Next.js + FastAPI)"
echo " Backend:  Python FastAPI (:8004)"
echo " Frontend: Next.js + TypeScript PWA (:3000)"
echo " Database: PostgreSQL / Supabase + Alembic"
echo " ML:       In-Process GradientBoosting + FAO-56 Optimizer"
echo "=========================================================="

if curl -s http://127.0.0.1:8004/health >/dev/null 2>&1; then
    echo "FastAPI backend is already running on port 8004."
else
    echo "Starting FastAPI backend on port 8004..."
    cd "$DIR/infosys/backend"
    nohup venv/bin/python -m uvicorn app.main:app --host 0.0.0.0 --port 8004 </dev/null >/tmp/verdant_api.log 2>&1 & disown
    sleep 2
fi

if curl -s -I http://127.0.0.1:3000/ >/dev/null 2>&1; then
    echo "Next.js frontend is already running on port 3000."
else
    echo "Starting Next.js frontend on port 3000..."
    cd "$DIR/infosys/frontend"
    nohup npm run start -- -p 3000 -H 0.0.0.0 </dev/null >/tmp/verdant_web.log 2>&1 & disown
    sleep 2
fi

echo ""
echo "Platform Ready:"
echo "  Frontend URL: http://localhost:3000"
echo "  Backend URL:  http://localhost:8004"
echo "  Health Check: http://localhost:8004/api/v1/health/detailed"
echo "=========================================================="
