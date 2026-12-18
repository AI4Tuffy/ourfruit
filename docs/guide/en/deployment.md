# Deployment and migration

<!-- doc-summary: Run the server from the executable, configure a systemd service and upgrade or migrate an existing instance -->

To run a site, you need an `ourfruit` executable for your server’s operating system and architecture, and Git installed on the server. For an existing site, read the [migration notes](#migrating-an-existing-instance) before you start.

For a fresh Linux server with PostgreSQL and Nginx, follow the [server package guide](linux.md) for installation, backups and recovery. The package disables registration and skips the web installer.

## Running the executable directly

For a new site, choose either direct startup or [systemd](#running-with-systemd). The two methods use different default directories, so complete setup only once.

Run `./ourfruit --help` as the non-root user that will run the site. Check the working directory (`WorkPath`) and configuration file (`ConfigFile`) in the output. Set `HTTP_ADDR = 127.0.0.1` under `[server]` in that file before running `./ourfruit web`. Open `http://127.0.0.1:3000` on the same machine to complete the [initial setup](admin.md#first-time-installation).

If ourfruit serves pages directly, you can set `ENABLE_GZIP = true` under `[server]` in the configuration file to compress responses.

## Running with systemd

For a new site, put `ourfruit` and the matching `ourfruit.service` file in the current directory. The service runs as the `git` user. Skip the `useradd` command if that account already exists.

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

On your computer run `ssh -N -L 3300:127.0.0.1:3000 user@server` and open `http://127.0.0.1:3300` to complete setup. Keep the loopback address and enter the final HTTPS site URL. Tighten permissions on the server, then set up an HTTPS reverse proxy.

```bash
sudo chown root:git /etc/ourfruit/app.ini
sudo chmod 750 /etc/ourfruit && sudo chmod 640 /etc/ourfruit/app.ini
```

To upgrade, stop the service and back up your configuration and data. Replace `/usr/local/bin/ourfruit`, run `sudo systemctl start ourfruit`, then check `sudo systemctl status ourfruit`.

## Migrating an existing instance

Before starting ourfruit on an existing Gitea instance, stop the old service and back up the configuration, database, repository folder and object storage in full. The systemd service above uses `/var/lib/ourfruit` as the working directory and `/etc/ourfruit/app.ini` as the configuration file by default. To upgrade in place, point `--config` and `--work-path` at the existing folders and keep the existing secrets and storage paths. If you moved folders, update `WORK_PATH` and every absolute path in `app.ini`.

Differences to watch for:

- **SQLite and repository paths**: a new instance uses `ourfruit.db` and `ourfruit-repositories` under `APP_DATA_PATH`. When the new paths do not exist but the old `gitea.db` and `gitea-repositories` do, ourfruit keeps using the old ones. An explicit `[database] PATH` and `[repository] ROOT` always win.
- **Databases**: only SQLite and PostgreSQL are supported. Move MySQL or MSSQL instances to PostgreSQL with Gitea's own tools before upgrading.
- **Removed features**: Git LFS, webhooks, RSS/Atom, replying by email, Swagger docs, code search, Git graph, blame, release pages and API, auto-merge, audit logs, GPG/X.509 signature verification, AGit pushes, external markup renderers and Prometheus metrics. Their configuration sections are ignored, and some log a warning at startup. Files stored as LFS pointers only show the pointer text after upgrading, so turn the objects back into regular Git files with `git lfs migrate export` first.
- **REST API**: removed compare (`/compare`), archive downloads (`/archive`, `/tarball`, `/zipball`, `/bundle`), `/contents-ext`, `/file-contents`, the assignee and reviewer lists, the issue timeline, the old paths for editing or deleting comments by issue, and the endpoints for renaming organizations and users.
- **Team permissions**: removed units such as `repo.releases` are ignored when setting team unit permissions, so old clients keep working.
- **Search and cache**: issue search always uses the database. `ISSUE_INDEXER_TYPE` and other external indexer settings, and the old index folders, can be deleted. `[cache] ADAPTER = memcache` falls back to the memory cache.
- **Storage**: only local storage and MinIO (S3) are supported. Move Azure Blob storage to S3 first.
- **HTTPS certificates**: the built-in ACME certificates are removed, and `ENABLE_ACME = true` stops startup. Get certificates from a reverse proxy (such as Caddy or nginx with certbot), or set `CERT_FILE` and `KEY_FILE`.
- **Commit signing**: server-side signing only supports SSH keys (`[repository.signing] SIGNING_FORMAT = ssh`), GPG signing keys are turned off.
- **Object storage**: if you relied on the default bucket name `gitea`, set `MINIO_BUCKET` explicitly.
- **Docker images**: no longer provided. Run the binary with systemd instead (see [Running with systemd](#running-with-systemd)), move the data folder the container mounted to `/var/lib/ourfruit` and update the absolute paths in the configuration.
- **Environment variable prefix**: deployment environment variables should use the `OURFRUIT_` prefix. During the transition the binary still accepts `GITEA_WORK_DIR`, `GITEA_CUSTOM` and `GITEA__section__key`, and `OURFRUIT_` wins when both are set.
- **Git hooks and SSH keys**: after migrating, regenerate the repositories' Git hooks and `authorized_keys` in Site Administration, and keep the old SSH host keys so fingerprints stay the same.
- **Backup file names**: the database export in new `dump` archives is named `ourfruit-db.sql`, so update restore scripts that expect `gitea-db.sql`.
- **Sign-in cookies**: to keep existing users signed in, set `[session] COOKIE_NAME` and `[security] COOKIE_REMEMBER_NAME` to the old values.

After upgrading, existing links to paper versions keep working. The site reads published commits in batches in the background to assess their evidence levels. Standard passage links in old discussions that point at the current repository on this site become structured anchors, other links in the text stay as they are.

## Shell completion

The binary generates completion scripts for `bash`, `fish`, `pwsh` and `zsh`:

```sh
ourfruit completion <shell>
```

Run `ourfruit completion <shell> --help` to see how to load them.
