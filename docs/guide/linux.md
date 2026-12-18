# Linux 服务器安装包

<!-- doc-summary: 在全新 Ubuntu 服务器安装 PostgreSQL 和 Nginx，关闭注册，配置备份、监控与恢复 -->

适用于全新 Ubuntu 24.04 服务器，使用 systemd、本机 PostgreSQL 和本地文件存储。安装包只创建一个新管理员，默认关闭公开注册和 Git SSH。公开内容仍允许匿名阅读。已有站点请勿运行安装脚本。

## 准备服务器

1. 用正式域名替换 `papers.example.org`，将 A 记录和使用中的 AAAA 记录指向服务器。公网开放 TCP 80 和 443，限制运维 SSH 来源，禁止公网访问 3000 和 5432。首次验证结束前可以限制 443 的来源。
2. 校准系统时钟并安装系统安全更新。留足本地存储，需容纳在线数据和约 7 份完整备份。
3. 使用默认 PostgreSQL 集群和本机 peer 认证。服务器上的 `git` 用户和组、数据库角色 `git`、数据库 `ourfruit` 以及应用目录必须尚未创建。

```bash
sudo apt-get update
sudo apt-get install nginx postgresql postgresql-client git curl openssl ca-certificates gettext-base jq certbot restic
sudo systemctl enable --now nginx postgresql
sudo certbot certonly --webroot -w /var/www/html -d papers.example.org --deploy-hook 'systemctl reload nginx'
sudo certbot renew --dry-run
```

## 安装与首次登录

将与 CPU 架构匹配的安装包和 `.sha256` 文件放进独立目录，向发布方核对 SHA-256。以下命令假设目录中只有一个安装包。将 `siteowner` 和邮箱替换为你的管理员信息。

```bash
sha256sum -c ourfruit-linux-*.tar.gz.sha256
tar -xzf ourfruit-linux-*.tar.gz
cd ourfruit-linux-*/
sudo ./install.sh papers.example.org siteowner owner@example.org
sudo cat /run/ourfruit-first-login
```

立即打开 `https://papers.example.org/-/admin`，使用生成的临时密码登录，改用至少 15 个字符的独立密码，绑定验证器并离线保管恢复码。确认能重新登录后执行 `sudo rm /run/ourfruit-first-login`。该文件仅 root 可读，重启后会消失。

- 在后台创建其他用户。仓库访问、站点管理和管理员 API 需要两步验证。邮件通知和自助密码找回需要另行配置 SMTP。
- 配置位于 `/etc/ourfruit/app.ini`，修改后执行 `sudo systemctl restart ourfruit`。应用只监听 `127.0.0.1:3000`，Nginx 提供 HTTPS，单个请求上限为 128 MiB。
- 对外开放前，用无痕窗口确认 `/user/sign_up` 显示关闭注册，`/-/admin` 跳转登录。用管理员账号保存并重开一篇私有草稿。

## 备份与告警

安装时运行首次备份。之后每天按服务器时间 03:00 停止应用，备份数据库、配置、密钥和 `/var/lib/ourfruit/data` 下的持久数据，再启动应用。停机时长取决于数据量。登录会话和临时目录不备份。`/var/backups/ourfruit` 中的本地副本含明文密钥，仅 root 可读，保留约 7 天。

上线前配置独立的异地仓库。以下示例使用 SFTP。先为 root 配置受限的备份密钥、核对远端主机指纹，再在新服务器上创建一次仓库密码并离线保存副本。恢复时必须使用原密码。

```bash
sudo sh -c 'umask 077 && set -C && openssl rand -hex 32 > /root/ourfruit-restic.key'
sudo touch /etc/ourfruit-backup.env
sudo chmod 600 /etc/ourfruit-backup.env
sudoedit /etc/ourfruit-backup.env
```

把以下两行写入文件，替换实际的备份地址。

```ini
RESTIC_REPOSITORY=sftp:backup@backup.example.org:/srv/ourfruit
RESTIC_PASSWORD_FILE=/root/ourfruit-restic.key
```

空仓库只需初始化一次。备份上传在应用重启后进行。使用独立的备份端保留策略，定期验证恢复。

```bash
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic init'
sudo systemctl start ourfruit-backup.service
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic check --read-data'
sudo systemctl start ourfruit-check.service
sudo systemctl list-timers 'ourfruit-*'
```

每 5 分钟检查本站 HTTPS、证书、数据库、缓存、磁盘和备份。证书有效期不到 7 天、磁盘用量达到 85% 或 26 小时没有成功备份时会告警。失败写入系统日志，如已配置 `sendmail` 则通知本机 root。请将 root 邮件转发至值班地址并验证收件，另配外部可用性监控。检查日志可用 `sudo journalctl -u ourfruit -u ourfruit-check -u ourfruit-backup`。

## 恢复与回退

保留每次部署的原始安装包及校验文件。升级前暂停写入，手动执行一次备份并核对异地副本。若需回退，请在隔离的新服务器上恢复升级前的完整快照。快照之后的写入需要另行处理。

1. 在新服务器上完成准备步骤，使用原域名、匹配的 TLS 证书和相同的 PostgreSQL 主版本。先保持流量在原服务器上，必要时使用 DNS 验证签发证书。
2. 恢复异地仓库配置、访问凭据和原密码，从可信仓库取回选定快照。也可直接复制整个本地时间戳目录。
3. 解压对应的原始安装包，在包内运行以下命令。将 `SNAPSHOT_ID` 和时间戳替换为所选快照的值。

```bash
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic snapshots --tag ourfruit'
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic restore SNAPSHOT_ID --target /root/restore --verify'
sudo ./install.sh papers.example.org --restore /root/restore/var/backups/ourfruit/20261214T030000Z
sudo systemctl start ourfruit-check.service
```

恢复沿用原管理员、密码和两步验证。核对论文、附件、仓库历史及备份定时器后再切换流量。保持旧站只读或关停，避免两边同时写入。
