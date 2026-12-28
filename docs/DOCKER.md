# SubNode Docker Compose

## Development

```bash
# Start all services
cd compose
docker-compose up --build

# Or use Makefile
make dev
```

This runs in debug mode with the account `admin`/`admin` and known secrets, so its
ports are only open to your own machine.

## Production

```bash
# Create production environment
cd compose
cp .env.example .env
# Edit .env: POSTGRES_PASSWORD, JWT_SECRET and ADMIN_PASSWORD are required

# Start production services
docker-compose -f docker-compose.prod.yaml up -d
```

PostgreSQL only reads `POSTGRES_PASSWORD` when it creates its volume. If yours is
from before this variable was required, its password is `subnode`: set that, or
change the password in the database first (`ALTER USER subnode PASSWORD '...'`).

### TLS

The production setup serves plain HTTP on port 80. For TLS, put your own proxy in
front of it:

1. Set the proxy's address in `nginx-edge.conf`, as described there. Otherwise all
   clients share one rate limit.
2. Make sure that clients can't get around the proxy. If it runs on the same host,
   change the frontend's port to `"127.0.0.1:8081:80"`. The proxy's address is then
   the gateway of the Compose network (`docker network inspect compose_default`).

Apply both with:

```bash
docker compose -f docker-compose.prod.yaml up -d
docker compose -f docker-compose.prod.yaml restart frontend  # reads nginx-edge.conf again
```

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| POSTGRES_USER | Database user | subnode |
| POSTGRES_PASSWORD | Database password, used when the volume is first created | none, required |
| POSTGRES_DB | Database name | subnode |
| JWT_SECRET | JWT signing secret, at least 32 characters (`openssl rand -base64 48`) | none, required |
| JWT_EXPIRY | JWT token expiry (minutes) | 60 |
| ADMIN_USERNAME | Name of the first admin account | admin |
| ADMIN_PASSWORD | Password of the first admin account, not `admin` | none, required |
| CORS_ALLOWED_ORIGINS | Other origins allowed to call the API, comma-separated | none (same-origin only) |
| TRUSTED_PROXIES | CIDRs whose `X-Forwarded-For` is trusted for client IPs | 172.16.0.0/12 |
| RATE_LIMIT_ENABLED | Enable rate limiting | true |
| RATE_LIMIT_REQUESTS | Max requests per window | 100 |
| RATE_LIMIT_WINDOW | Rate limit window (minutes) | 15 |

## Services

- **postgres**: PostgreSQL database
- **backend**: Go backend API
- **frontend**: React frontend (Nginx)

## Access

| | Development | Production |
|---|---|---|
| Frontend | http://localhost:3000 | http://localhost |
| API | http://localhost:3000/api | http://localhost/api |
| Health check | http://localhost:8080/health | http://localhost/health |

In production only the frontend has a port. The backend and PostgreSQL are
reachable from the other containers.

## Data Persistence

PostgreSQL data is stored in a Docker volume named `postgres-data`.

## Running the backend with SQLite

The backend can use an SQLite file instead of PostgreSQL. Keep the file on a
volume, or it is lost with the container:

```bash
docker build -t subnode-backend backend
docker run -p 8080:8080 -v subnode-data:/data \
  -e DB_DRIVER=sqlite -e DB_SQLITE_PATH=/data/subnode.db \
  -e JWT_SECRET="$(openssl rand -base64 48)" \
  -e ADMIN_PASSWORD=choose-a-password \
  subnode-backend
```

Keep the same `JWT_SECRET` between runs, or everyone is signed out. Run only one
backend per database file, and use local storage: SQLite's write-ahead log
doesn't work over network filesystems such as NFS. Recent writes can be in
`subnode.db-wal`, so back up with `sqlite3 subnode.db ".backup backup.db"`
instead of copying the file.

## Cleanup

```bash
docker-compose down
docker-compose down -v  # Remove volumes
```
