#!/usr/bin/env bash
set -euo pipefail

DOMAIN="${1:-localhost}"
OUTPUT_DIR="${2:-./certs}"
DAYS="${3:-365}"

mkdir -p "$OUTPUT_DIR"

echo "Generating self-signed certificate for ${DOMAIN} (valid ${DAYS} days)..."

openssl req -x509 -newkey rsa:2048 -nodes \
  -keyout "${OUTPUT_DIR}/key.pem" \
  -out "${OUTPUT_DIR}/cert.pem" \
  -days "$DAYS" \
  -subj "/CN=${DOMAIN}" \
  -addext "subjectAltName=DNS:${DOMAIN},DNS:*.${DOMAIN},IP:127.0.0.1"

echo ""
echo "Generated files:"
echo "  Certificate: ${OUTPUT_DIR}/cert.pem"
echo "  Private key: ${OUTPUT_DIR}/key.pem"
echo ""
echo "For local Docker Swarm testing:"
echo "  export APP_DOMAIN=${DOMAIN}"
echo "  # The certs volume in docker-stack.yml mounts from /srv/certs"
echo "  # Copy these files there, or update the volume path for local testing"
echo ""
echo "Certificate details:"
openssl x509 -in "${OUTPUT_DIR}/cert.pem" -noout -subject -dates -ext subjectAltName
