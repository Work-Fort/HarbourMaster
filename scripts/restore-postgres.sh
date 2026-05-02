#!/usr/bin/env bash
set -euo pipefail

STACK_NAME="${STACK_NAME:-docker-deployment}"

if [ $# -lt 1 ]; then
  echo "Usage: $0 <backup_file.sql.gz>"
  echo ""
  echo "Available backups:"
  ls -lh /srv/backups/postgres/backup_*.sql.gz 2>/dev/null || echo "  (none found)"
  exit 1
fi

BACKUP_FILE="$1"

if [ ! -f "$BACKUP_FILE" ]; then
  echo "ERROR: Backup file not found: $BACKUP_FILE" >&2
  exit 1
fi

DB_CONTAINER=$(docker ps --filter "label=com.docker.swarm.service.name=${STACK_NAME}_db" --format '{{.ID}}' | head -1)

if [ -z "$DB_CONTAINER" ]; then
  echo "ERROR: PostgreSQL container not found" >&2
  exit 1
fi

echo "WARNING: This will restore from ${BACKUP_FILE}"
echo "All current data will be overwritten."
read -p "Continue? (y/N) " -n 1 -r
echo

if [[ ! $REPLY =~ ^[Yy]$ ]]; then
  echo "Aborted."
  exit 0
fi

echo "Scaling down web and worker services..."
docker service scale "${STACK_NAME}_web=0" "${STACK_NAME}_worker=0" --detach

sleep 5

echo "Restoring from ${BACKUP_FILE}..."
gunzip -c "$BACKUP_FILE" | docker exec -i "$DB_CONTAINER" psql -U docker_deployment -d postgres

echo "Scaling services back up..."
docker service scale "${STACK_NAME}_web=2" "${STACK_NAME}_worker=1" --detach

echo "Restore complete."
