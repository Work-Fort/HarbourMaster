#!/usr/bin/env bash
set -euo pipefail

DOMAIN="${1:-}"
OUTPUT_DIR="${2:-.}"

if [ -z "$DOMAIN" ]; then
  echo "Usage: $0 <domain> [output_dir]"
  echo ""
  echo "Generates a private key and CSR for SSL certificate signing."
  echo ""
  echo "Example:"
  echo "  $0 app.example.com /srv/certs"
  exit 1
fi

KEY_FILE="${OUTPUT_DIR}/${DOMAIN}.key"
CSR_FILE="${OUTPUT_DIR}/${DOMAIN}.csr"

mkdir -p "$OUTPUT_DIR"

echo "Generating 4096-bit RSA private key..."
openssl genrsa -out "$KEY_FILE" 4096

echo "Generating CSR for ${DOMAIN}..."
openssl req -new \
  -key "$KEY_FILE" \
  -out "$CSR_FILE" \
  -subj "/CN=${DOMAIN}" \
  -addext "subjectAltName=DNS:${DOMAIN},DNS:www.${DOMAIN}"

echo ""
echo "Generated files:"
echo "  Private key: ${KEY_FILE}"
echo "  CSR:         ${CSR_FILE}"
echo ""
echo "Next steps:"
echo "  1. Submit ${CSR_FILE} to your Certificate Authority"
echo "  2. When you receive the signed certificate, save it as cert.pem"
echo "  3. Copy cert.pem and ${KEY_FILE} (rename to key.pem) to /srv/certs/ on the server"
echo "  4. Traefik will auto-reload the new certificates"
echo ""
echo "CSR contents (for copy/paste to CA):"
echo ""
cat "$CSR_FILE"
