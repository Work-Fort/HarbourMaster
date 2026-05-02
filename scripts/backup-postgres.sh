#!/usr/bin/env bash
set -euo pipefail

STACK_NAME="${STACK_NAME:-docker-deployment}"
BACKUP_DIR="${BACKUP_DIR:-/srv/backups/postgres}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="backup_${TIMESTAMP}.sql.gz"

mkdir -p "$BACKUP_DIR"

DB_CONTAINER=$(docker ps --filter "label=com.docker.swarm.service.name=${STACK_NAME}_db" --format '{{.ID}}' | head -1)

if [ -z "$DB_CONTAINER" ]; then
  echo "ERROR: PostgreSQL container not found" >&2
  exit 1
fi

echo "Backing up PostgreSQL to ${BACKUP_DIR}/${BACKUP_FILE}..."

docker exec "$DB_CONTAINER" pg_dumpall -U docker_deployment | gzip > "${BACKUP_DIR}/${BACKUP_FILE}"

echo "Backup complete: ${BACKUP_DIR}/${BACKUP_FILE} ($(du -h "${BACKUP_DIR}/${BACKUP_FILE}" | cut -f1))"

echo "Pruning backups older than ${RETENTION_DAYS} days..."
find "$BACKUP_DIR" -name "backup_*.sql.gz" -mtime +"$RETENTION_DAYS" -delete

echo "Current backups:"
ls -lh "$BACKUP_DIR"/backup_*.sql.gz 2>/dev/null || echo "  (none)"
