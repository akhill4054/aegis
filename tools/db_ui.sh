
#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="$ROOT_DIR/.env"

IMAGE="sosedoff/pgweb:0.17.0"
CONTAINER_NAME="aegis-pgweb"
PORT="${PGWEB_PORT:-8081}"

if ! command -v docker >/dev/null 2>&1; then
    echo "Error: Docker is not installed or not in PATH."
    exit 1
fi

if ! docker info >/dev/null 2>&1; then
    echo "Error: Docker daemon is not running."
    exit 1
fi

# Read DATABASE_URL from environment or root .env and convert
# PostgreSQL keyword/value connection strings into a URI.
PGWEB_URL="$(
    python3 - "$ENV_FILE" <<'PY'
import os
import shlex
import sys
from pathlib import Path
from urllib.parse import quote, urlencode, urlsplit, urlunsplit, parse_qsl

from dotenv import dotenv_values

env_file = Path(sys.argv[1])
raw = os.environ.get("DATABASE_URL") or dotenv_values(env_file).get("DATABASE_URL")

if not raw:
    sys.exit("Error: DATABASE_URL not found in environment or root .env")

raw = raw.strip()

if raw.startswith(("postgres://", "postgresql://")):
    parsed = urlsplit(raw)
    query = dict(parse_qsl(parsed.query, keep_blank_values=True))
    query["sslmode"] = "disable"
    host = parsed.hostname or "localhost"

    if host in ("localhost", "127.0.0.1", "::1"):
        host = "host.docker.internal"

    user = quote(parsed.username or "", safe="")
    password = quote(parsed.password or "", safe="")
    auth = user + (":" + password if parsed.password is not None else "")

    netloc = auth + "@" if auth else ""
    netloc += f"[{host}]" if ":" in host else host

    if parsed.port:
        netloc += f":{parsed.port}"

    print(urlunsplit((
        parsed.scheme,
        netloc,
        parsed.path,
        urlencode(query),
        parsed.fragment,
    )))
    sys.exit(0)

# PostgreSQL libpq keyword/value format.
params = {}
for token in shlex.split(raw):
    if "=" not in token:
        sys.exit(f"Unsupported connection parameter: {token}")
    key, value = token.split("=", 1)
    params[key] = value

host = params.get("host", "localhost")

if host in ("localhost", "127.0.0.1", "::1"):
    host = "host.docker.internal"

if "," in host:
    sys.exit("Multiple database hosts are not supported by this launcher.")

database = params.get("dbname") or params.get("database")
if not database:
    sys.exit("Missing dbname in DATABASE_URL.")

user = params.get("user", "")
password = params.get("password")

auth = quote(user, safe="")
if password is not None:
    auth += ":" + quote(password, safe="")

netloc = auth + "@" if auth else ""
netloc += f"[{host}]" if ":" in host else host
netloc += ":" + params.get("port", "5432")

query = {
    key: params[key]
    for key in (
        "sslmode",
        "sslrootcert",
        "sslcert",
        "sslkey",
        "connect_timeout",
        "application_name",
    )
    if key in params
}

query["sslmode"] = "disable"

print(urlunsplit((
    "postgresql",
    netloc,
    "/" + quote(database, safe=""),
    urlencode(query),
    "",
)))
PY
)"

echo "Pulling $IMAGE..."
docker pull "$IMAGE"

# Remove a stale instance, if any.
docker rm -f "$CONTAINER_NAME" >/dev/null 2>&1 || true

DOCKER_ARGS=()

# Docker Desktop provides host.docker.internal automatically.
# On Linux, explicitly map it to the Docker host gateway.
if [[ "$(uname -s)" != "Darwin" ]]; then
    DOCKER_ARGS+=(--add-host=host.docker.internal:host-gateway)
fi

echo
echo "Starting PostgreSQL browser..."
echo "URL: http://127.0.0.1:$PORT"
echo "Press Ctrl+C to stop."
echo

if [[ "$(uname -s)" == "Darwin" ]]; then
    docker run --rm \
        --name "$CONTAINER_NAME" \
        -p "127.0.0.1:$PORT:8081" \
        -e "PGWEB_DATABASE_URL=$PGWEB_URL" \
        "$IMAGE" \
        --skip-open
else
    docker run --rm \
        --name "$CONTAINER_NAME" \
        --add-host=host.docker.internal:host-gateway \
        -p "127.0.0.1:$PORT:8081" \
        -e "PGWEB_DATABASE_URL=$PGWEB_URL" \
        "$IMAGE" \
        --skip-open
fi
