# 部署与迁移

<!-- doc-summary: 使用可执行文件启动站点，配置 systemd 服务，升级或迁移已有实例 -->

本指南供站点运维人员使用。请准备与服务器系统和架构匹配的 `ourfruit` 可执行文件，并在服务器上安装 Git。已有站点请先阅读[迁移说明](#从已有实例迁移)。

在全新 Linux 服务器上使用 PostgreSQL 和 Nginx 时，按[服务器安装包指南](linux.md)完成部署、备份和恢复。安装包已关闭注册，无需运行网页安装向导。

## 直接运行

新站点可以直接运行，也可以[使用 systemd](#使用-systemd-运行)。两种方式的默认目录不同，请选一种完成安装。

以普通用户运行 `./ourfruit --help`，在输出中核对工作目录（`WorkPath`）和配置文件（`ConfigFile`）的位置。先在配置文件的 `[server]` 段设置 `HTTP_ADDR = 127.0.0.1`，再执行 `./ourfruit web`，在本机打开 `http://127.0.0.1:3000` 完成[首次安装](admin.md#首次安装)。

若由 ourfruit 直接提供网页服务，可在配置文件的 `[server]` 段设置 `ENABLE_GZIP = true` 压缩响应。

## 使用 systemd 运行

如需将新站点设为系统服务，请把 `ourfruit` 和配套的 `ourfruit.service` 放在当前目录。以下命令使用专用账号 `git`，已有该账号时跳过创建步骤。

```bash
sudo install -m 755 ourfruit /usr/local/bin/ourfruit
sudo useradd --system --create-home --shell /bin/bash git
sudo install -d -o git -g git -m 750 /var/lib/ourfruit
sudo install -d -o root -g git -m 770 /etc/ourfruit
printf '[server]\nHTTP_ADDR = 127.0.0.1\n' | sudo -u git tee /etc/ourfruit/app.ini >/dev/null
sudo chmod 600 /etc/ourfruit/app.ini
sudo cp ourfruit.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now ourfruit
```

在自己的电脑上运行 `ssh -N -L 3300:127.0.0.1:3000 用户名@服务器`，打开 `http://127.0.0.1:3300` 完成向导。保持回环地址监听，填入正式 HTTPS 网址。在服务器上收紧权限，再配置 HTTPS 反向代理。

```bash
sudo chown root:git /etc/ourfruit/app.ini
sudo chmod 750 /etc/ourfruit && sudo chmod 640 /etc/ourfruit/app.ini
```

升级前停止服务并备份配置和数据，替换 `/usr/local/bin/ourfruit` 后执行 `sudo systemctl start ourfruit`。用 `sudo systemctl status ourfruit` 确认服务已启动。

## 从已有实例迁移

启动 ourfruit 迁移原有 Gitea 实例前，请先停止旧服务并完整备份配置、数据库、仓库目录和对象存储。上述 systemd 服务的工作目录为 `/var/lib/ourfruit`，配置文件为 `/etc/ourfruit/app.ini`。原地升级可通过 `--config` 和 `--work-path` 指向现有目录，并保留原有密钥与存储路径；若移动了目录位置，请同步更新 `app.ini` 中的 `WORK_PATH` 及所有绝对路径。

迁移时需注意以下差异项：

- **SQLite 与仓库默认路径**：新实例在 `APP_DATA_PATH` 下默认使用 `ourfruit.db` 和 `ourfruit-repositories`；若新路径不存在但旧路径 `gitea.db` / `gitea-repositories` 存在，ourfruit 会自动沿用旧路径。显式配置的 `[database] PATH` 与 `[repository] ROOT` 优先级最高。
- **数据库**：仅支持 SQLite 与 PostgreSQL。MySQL / MSSQL 实例需先用 Gitea 自带工具迁移到 PostgreSQL 再升级。
- **不再提供的功能**：Git LFS、Webhook、RSS/Atom、邮件回复、Swagger 文档、代码搜索、Git Graph、Blame、Release 页面与 API、自动合并、审计日志、GPG/X.509 签名验证、AGit 推送、外部 Markup 渲染器与 Prometheus 指标。对应配置段会被忽略，部分会在启动时输出告警。以 LFS 指针存储的文件在升级后只能看到指针文本，需先用 `git lfs migrate export` 把对象转回普通 Git 文件。
- **REST API**：移除了比较（`/compare`）、归档下载（`/archive`、`/tarball`、`/zipball`、`/bundle`）、`/contents-ext`、`/file-contents`、指派人与评审人列表、Issue 时间线、按 Issue 编辑或删除评论的旧路径，以及组织与用户改名接口。
- **团队权限**：设置团队单元权限时会忽略已移除的单元（如 `repo.releases`），旧客户端无需修改。
- **搜索与缓存**：Issue 搜索固定使用数据库，`ISSUE_INDEXER_TYPE` 等外部索引配置及原有索引目录可删除；`[cache] ADAPTER = memcache` 会回退为内存缓存。
- **存储**：仅支持本地与 MinIO（S3）存储，Azure Blob 需先迁移到 S3。
- **HTTPS 证书**：内置 ACME 自动证书已移除，`ENABLE_ACME = true` 会导致启动失败；请改用反向代理（如 Caddy、nginx + certbot）签发证书，或配置 `CERT_FILE` / `KEY_FILE`。
- **提交签名**：服务端签名只支持 SSH 密钥（`[repository.signing] SIGNING_FORMAT = ssh`），GPG 签名密钥会被停用。
- **对象存储**：若此前依赖默认桶名 `gitea`，请显式配置 `MINIO_BUCKET`。
- **Docker 镜像**：不再提供，请改用二进制加 systemd 运行（见[使用 systemd 运行](#使用-systemd-运行)），并把原容器挂载的数据目录迁到 `/var/lib/ourfruit`，同步调整配置中的绝对路径。
- **环境变量前缀**：部署环境变量应改为 `OURFRUIT_` 前缀。迁移过渡期二进制仍兼容 `GITEA_WORK_DIR`、`GITEA_CUSTOM` 与 `GITEA__section__key`，当同时存在时以 `OURFRUIT_` 为准。
- **Git Hooks 与 SSH 密钥**：迁移后请在管理后台重新生成仓库 Git Hooks 与 `authorized_keys`，并保留原 SSH 主机密钥以维持指纹一致。
- **备份导出文件名**：新版 `dump` 归档中的数据库导出文件名为 `ourfruit-db.sql`，请更新依赖 `gitea-db.sql` 的恢复脚本。
- **登录 Cookie 兼容**：如需保留现有用户登录态，请显式配置 `[session] COOKIE_NAME` 与 `[security] COOKIE_REMEMBER_NAME` 为旧值。

升级后，原有论文版本链接仍可打开。系统会在后台逐批读取已发布提交以评定证据等级。旧讨论正文中指向本站当前仓库的标准段落链接会转为结构化锚点，其他正文链接保留原样。

## Shell 自动补全

可通过二进制直接生成补全脚本（支持 `bash`、`fish`、`pwsh`、`zsh`）：

```sh
ourfruit completion <shell>
```

具体加载方式请执行 `ourfruit completion <shell> --help` 查看。
