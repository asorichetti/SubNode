#!/usr/bin/env bash
# Starts the backend and the built frontend for the UI journeys, and fails if
# either doesn't come up. Run it from the repository root.
set -euo pipefail

export SERVER_MODE=release
export DB_DRIVER=postgres DB_HOST="${DB_HOST:-localhost}" DB_PORT="${DB_PORT:-5432}"
export DB_NAME=subnode DB_USER=subnode DB_PASSWORD=subnode DB_SSLMODE=disable
export JWT_SECRET=ci-only-secret-that-is-at-least-32-characters
# The journeys log in with these too
export ADMIN_USERNAME="${SUBNODE_ADMIN_USERNAME:?}" ADMIN_PASSWORD="${SUBNODE_ADMIN_PASSWORD:?}"
# All the journeys come from one IP and would use up its limit
export RATE_LIMIT_ENABLED=false

logs="$(mktemp -d)"

wait_for() {
    local name="$1" url="$2" pid="$3"
    for _ in {1..30}; do
        if ! kill -0 "$pid" 2>/dev/null; then
            break
        fi
        if curl -sf "$url" >/dev/null; then
            echo "$name is ready"
            return
        fi
        sleep 1
    done
    echo "::error::$name did not start"
    cat "$logs/$name.log"
    exit 1
}

(cd backend && go build -o "$logs/server" ./cmd/server)
"$logs/server" >"$logs/backend.log" 2>&1 &
wait_for backend http://localhost:8080/health $!

(cd frontend && exec npx vite preview --port 3000 --host 0.0.0.0) >"$logs/frontend.log" 2>&1 &
wait_for frontend http://localhost:3000/ $!

# Through the frontend's proxy, as the browser does it
curl -sf http://localhost:3000/api/nodes >/dev/null || { echo "::error::the frontend can't reach the backend"; exit 1; }
