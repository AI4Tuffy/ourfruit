#!/bin/bash
set -euo pipefail

if [[ ${1:-} == --ready ]]; then
  endpoint=(http://127.0.0.1:3000/api/healthz)
else
  domain=$(sed -n 's|^ROOT_URL = https://\([^/]*\)/$|\1|p' /etc/ourfruit/app.ini)
  endpoint=(--resolve "$domain:443:127.0.0.1" "https://$domain/api/healthz")
fi
curl --fail --silent --max-time 8 --retry 15 --retry-max-time 30 --retry-delay 1 --retry-connrefused --noproxy '*' "${endpoint[@]}" |
  jq -es 'length == 1 and (.[0] | .status == "pass" and .checks["database:ping"][0].status == "pass" and .checks["cache:ping"][0].status == "pass")' >/dev/null || {
    echo "Health check failed / 健康检查失败 ${endpoint[-1]}" >&2
    exit 1
  }
if [[ ${1:-} == --ready ]]; then exit 0; fi

if ! openssl x509 -in "/etc/letsencrypt/live/$domain/fullchain.pem" -noout -checkend 604800 >/dev/null; then
  echo "Check TLS renewal / 请检查 TLS 证书续期" >&2
  exit 1
fi

df -P /var/lib/ourfruit /var/lib/postgresql /var/backups/ourfruit |
  awk 'NR > 1 && $5+0 >= 85 {print "Disk usage / 磁盘用量", $6, $5; failed=1} END {exit failed}'

if [[ ! -f /var/backups/ourfruit/last-success ]] || (( $(date +%s) - $(stat -c %Y /var/backups/ourfruit/last-success) > 26 * 3600 )); then
  echo "No successful backup in 26 hours / 过去 26 小时没有成功备份" >&2
  exit 1
fi
