#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
export PATH="$HOME/.local/bin:$PATH"

for tool in go podman; do
  if ! command -v "$tool" >/dev/null; then
    printf 'Cannot find %s. Check the OpenIDEA run environment PATH.\n' "$tool" >&2
    exit 1
  fi
done

if ! podman ps --quiet >/dev/null 2>&1; then
  podman machine start
fi

dependencies=(fantasyhub_postgres_1 fantasyhub_redis_1 fantasyhub_rabbitmq_1)
podman start "${dependencies[@]}" fantasyhub_parser_1

for ((attempt = 0; attempt < 45; attempt++)); do
  health=$(podman inspect --format '{{.State.Health.Status}}' "${dependencies[@]}")
  if [[ "$health" == $'healthy\nhealthy\nhealthy' ]]; then
    mkdir -p bin
    go build -o bin/fantasy-dev ./cmd/server
    exec ./bin/fantasy-dev -workers
  fi
  sleep 1
done

printf 'Timed out waiting for PostgreSQL, Redis, and RabbitMQ. Check Podman container health:\n' >&2
podman ps -a --filter name=fantasyhub
exit 1
