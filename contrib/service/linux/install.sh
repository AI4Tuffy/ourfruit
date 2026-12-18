#!/bin/bash
set -euo pipefail
umask 077

fail() {
  echo "$*" >&2
  exit 1
}

[[ $EUID == 0 ]] || fail "Run with sudo / 请用 sudo 运行"
[[ $# == 3 ]] || fail "Usage / 用法: $0 DOMAIN ADMIN EMAIL | $0 DOMAIN --restore BACKUP_DIR"
export OURFRUIT_DOMAIN=$1
[[ ${#1} -le 253 && $1 =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])$ ]] || fail "Invalid domain / 域名无效"
if [[ $2 == --restore ]]; then
  backup=$(realpath "$3")
else
  [[ $2 =~ ^[a-zA-Z0-9]([a-zA-Z0-9._-]{0,38}[a-zA-Z0-9])?$ && ! $2 =~ [._-]{2} ]] || fail "Invalid admin name / 管理员用户名无效"
  [[ $3 =~ ^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$ ]] || fail "Invalid email / 邮箱无效"
fi

cd "$(dirname "$0")"
sha256sum --quiet --check SHA256SUMS
./ourfruit --version
for tool in nginx git psql createuser createdb pg_dump pg_restore runuser envsubst curl jq openssl flock; do
  command -v "$tool" >/dev/null || fail "Missing / 缺少 $tool"
done
cert=/etc/letsencrypt/live/$1
[[ -s $cert/privkey.pem ]] || fail "Missing TLS key / 缺少 TLS 私钥"
openssl verify -purpose sslserver -verify_hostname "$1" -untrusted "$cert/fullchain.pem" "$cert/fullchain.pem"
openssl x509 -in "$cert/fullchain.pem" -noout -checkend 604800
nginx -t
systemctl is-active --quiet nginx.service || fail "Start Nginx first / 请先启动 Nginx"
if (exec 3<>/dev/tcp/127.0.0.1/3000) 2>/dev/null; then fail "Port 3000 is in use / 端口 3000 已被占用"; fi
for path in /etc/ourfruit /var/lib/ourfruit /usr/local/bin/ourfruit /usr/local/lib/ourfruit \
  /etc/nginx/conf.d/ourfruit.conf /etc/systemd/system/ourfruit* /run/ourfruit-first-login; do
  if [[ -e $path || -L $path ]]; then fail "Already exists / 已存在 $path"; fi
done
if getent passwd git >/dev/null || getent group git >/dev/null; then
  fail "The git user or group already exists / git 用户或组已存在"
fi
pg=(runuser -u postgres --)
existing=$("${pg[@]}" psql -XAt -h /run/postgresql -p 5432 -d postgres -c \
  "SELECT 1 FROM pg_roles WHERE rolname='git' UNION SELECT 1 FROM pg_database WHERE datname='ourfruit'")
[[ -z $existing ]] || fail "PostgreSQL role or database exists / PostgreSQL 角色或数据库已存在"

if [[ -n ${backup:-} ]]; then
  (cd "$backup" && sha256sum binary.sha256 database.dump config.tar data.tar | cmp - SHA256SUMS)
  sha256sum ourfruit | cut -d' ' -f1 | cmp - "$backup/binary.sha256" || fail "Use the matching binary / 请使用原版本程序"
  tar -xOf "$backup/config.tar" ./app.ini | grep -Fx "ROOT_URL = https://$1/" >/dev/null ||
    fail "Use the original domain / 请使用原域名"
  pg_restore --list "$backup/database.dump" >/dev/null
fi

stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
envsubst '${OURFRUIT_DOMAIN}' < nginx.conf > "$stage/ourfruit.conf"
printf 'events {}\nhttp { include %s/ourfruit.conf; }\n' "$stage" > "$stage/nginx.conf"
nginx -t -c "$stage/nginx.conf"

useradd --system --user-group --home-dir /var/lib/ourfruit --no-create-home --shell /usr/sbin/nologin git
install -d -o git -g git -m 750 /var/lib/ourfruit
install -d -o root -g git -m 750 /etc/ourfruit
install -d -o root -g root -m 700 /var/backups/ourfruit
install -d -m 755 /usr/local/lib/ourfruit /etc/systemd/system/ourfruit.service.d
install -m 755 ourfruit /usr/local/bin/
install -m 755 backup.sh check.sh /usr/local/lib/ourfruit/
install -m 644 ourfruit.service ourfruit-alert@.service ourfruit-{backup,check}.{service,timer} /etc/systemd/system/
install -m 644 production.conf /etc/systemd/system/ourfruit.service.d/

"${pg[@]}" createuser -h /run/postgresql -p 5432 --no-createdb --no-createrole --no-superuser git
"${pg[@]}" createdb -h /run/postgresql -p 5432 --owner=git ourfruit
app=(runuser -u git -- /usr/local/bin/ourfruit --work-path /var/lib/ourfruit --config /etc/ourfruit/app.ini)
if [[ -n ${backup:-} ]]; then
  tar --no-same-owner -C /etc/ourfruit -xf "$backup/config.tar"
  runuser -u git -- tar -C /var/lib/ourfruit -xf - < "$backup/data.tar"
  runuser -u git -- pg_restore -h /run/postgresql -p 5432 -d ourfruit --no-owner --no-acl --exit-on-error < "$backup/database.dump"
else
  for key in SECRET_KEY INTERNAL_TOKEN JWT_SECRET; do
    runuser -u git -- /usr/local/bin/ourfruit generate secret "$key" > "/etc/ourfruit/${key,,}"
  done
  envsubst '${OURFRUIT_DOMAIN}' < app.ini > /etc/ourfruit/app.ini
fi
chown root:git /etc/ourfruit
chmod 750 /etc/ourfruit
chgrp git /etc/ourfruit/{app.ini,secret_key,internal_token,jwt_secret}
chmod 640 /etc/ourfruit/{app.ini,secret_key,internal_token,jwt_secret}

cd /var/lib/ourfruit
"${app[@]}" migrate
if [[ -z ${backup:-} ]]; then
  "${app[@]}" admin user create --username "$2" --email "$3" --admin \
    --random-password --random-password-length 32 --must-change-password > /run/ourfruit-first-login
  echo "Temporary password / 临时密码: sudo cat /run/ourfruit-first-login"
fi
systemctl daemon-reload
systemctl enable --now ourfruit.service
/usr/local/lib/ourfruit/check.sh --ready
systemctl start ourfruit-backup.service
install -m 644 "$stage/ourfruit.conf" /etc/nginx/conf.d/ourfruit.conf
nginx -t
systemctl reload nginx.service
systemctl start ourfruit-check.service
systemctl enable --now ourfruit-backup.timer ourfruit-check.timer
echo "Site / 站点: https://$1/"
