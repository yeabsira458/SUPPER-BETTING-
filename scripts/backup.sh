#!/usr/bin/env bash
# ==============================================================================
# Automated Encrypted Database Backup Script
# Conforms to Security Hardening Blueprint Step 6.2
# ==============================================================================

set -euo pipefail

# Configuration with environment defaults
DB_HOST="${DB_HOST:-localhost}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:-betting_platform}"
DB_USER="${DB_USER:-betting_user}"
DB_PASSWORD="${DB_PASSWORD:-betting_password}"

BACKUP_DIR="${BACKUP_DIR:-/var/backups/betting_platform}"
BACKUP_S3_BUCKET="${BACKUP_S3_BUCKET:-betting-platform-backups}"
BACKUP_ENCRYPTION_KEY="${BACKUP_ENCRYPTION_KEY:-supper_bet_secure_aes256_passphrase}"
RETENTION_DAYS="${RETENTION_DAYS:-30}"

TIMESTAMP=$(date +"%Y%m%d_%H%M%S")
BACKUP_RAW="${BACKUP_DIR}/${DB_NAME}_${TIMESTAMP}.sql.gz"
BACKUP_ENC="${BACKUP_RAW}.enc"
LOG_FILE="${BACKUP_DIR}/backup.log"

mkdir -p "${BACKUP_DIR}"

log() {
    echo "[$(date +'%Y-%m-%d %H:%M:%S')] $1" | tee -a "${LOG_FILE}"
}

log "Starting encrypted PostgreSQL backup for database: ${DB_NAME}..."

# 1. Execute compressed pg_dump
export PGPASSWORD="${DB_PASSWORD}"
if pg_dump -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" -F c -b -v | gzip -c > "${BACKUP_RAW}"; then
    log "Database dumped and gzipped successfully: ${BACKUP_RAW}"
else
    log "ERROR: pg_dump failed!"
    exit 1
fi
unset PGPASSWORD

# 2. Encrypt the backup using OpenSSL AES-256-CBC with PBKDF2 salt
log "Encrypting backup with AES-256-CBC..."
if openssl enc -aes-256-cbc -salt -pbkdf2 -in "${BACKUP_RAW}" -out "${BACKUP_ENC}" -k "${BACKUP_ENCRYPTION_KEY}"; then
    log "Encrypted file generated: ${BACKUP_ENC}"
    rm -f "${BACKUP_RAW}"  # Securely delete raw unencrypted dump
else
    log "ERROR: OpenSSL encryption failed!"
    exit 1
fi

# 3. Offsite upload to S3 / Object Storage (if AWS CLI or MinIO is configured)
if command -v aws &> /dev/null; then
    log "Uploading encrypted backup to s3://${BACKUP_S3_BUCKET}/db-backups/..."
    if aws s3 cp "${BACKUP_ENC}" "s3://${BACKUP_S3_BUCKET}/db-backups/$(basename "${BACKUP_ENC}")" --sse aws:kms; then
        log "S3 upload completed successfully."
    else
        log "WARNING: S3 upload failed; keeping local encrypted backup."
    fi
else
    log "INFO: 'aws' CLI not detected in PATH; local encrypted backup retained in ${BACKUP_DIR}."
fi

# 4. Prune local backups older than retention threshold
log "Pruning local backups older than ${RETENTION_DAYS} days..."
find "${BACKUP_DIR}" -name "${DB_NAME}_*.sql.gz.enc" -type f -mtime +"${RETENTION_DAYS}" -delete

log "Backup routine completed successfully."
exit 0
