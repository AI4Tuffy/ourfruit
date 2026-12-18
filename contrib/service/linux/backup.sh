#!/bin/bash
set -euo pipefail
umask 077

root=/var/backups/ourfruit
cd "$root"
exec 9>.lock
flock -n 9
systemctl is-active --quiet ourfruit.service
snapshot=$(date -u +%Y%m%dT%H%M%SZ)
stage=$(mktemp -d .partial.XXXXXXXX)
restart=false
cleanup() {
  if $restart; then systemctl start ourfruit.service; fi
  rm -rf -- "$stage"
}
trap cleanup EXIT

restart=true
systemctl stop ourfruit.service
runuser -u git -- pg_dump -h /run/postgresql -p 5432 -Fc ourfruit > "$stage/database.dump"
tar -C /etc/ourfruit -cf "$stage/config.tar" .
tar -C /var/lib/ourfruit --exclude=data/sessions --exclude=data/tmp -cf "$stage/data.tar" data
sha256sum /usr/local/bin/ourfruit | cut -d' ' -f1 > "$stage/binary.sha256"
systemctl start ourfruit.service
restart=false
/usr/local/lib/ourfruit/check.sh --ready

(
  cd "$stage"
  pg_restore --list database.dump >/dev/null
  sha256sum binary.sha256 database.dump config.tar data.tar > SHA256SUMS
)
mv -T "$stage" "$snapshot"
if [[ -n ${RESTIC_REPOSITORY:-} ]]; then
  restic backup --tag ourfruit "$root/$snapshot"
elif [[ -e /etc/ourfruit-backup.env ]]; then
  echo "Missing RESTIC_REPOSITORY / 未设置 RESTIC_REPOSITORY" >&2
  exit 1
fi
touch last-success
find . -regextype posix-extended -maxdepth 1 -type d -regex './[0-9]{8}T[0-9]{6}Z' -mtime +6 -exec rm -rf -- {} +
