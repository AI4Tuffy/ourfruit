# Linux server package

<!-- doc-summary: Set up PostgreSQL and Nginx on a fresh Ubuntu server with registration disabled, backups, monitoring and recovery -->

Use a fresh Ubuntu 24.04 server with systemd, local PostgreSQL and local file storage. The installer creates one administrator. Public registration and Git over SSH are disabled. Visitors can still read public content. Do not run this installer on an existing site.

## Prepare the server

1. Replace `papers.example.org` with your domain. Point its A record and any active AAAA record at the server. Open TCP ports 80 and 443, limit SSH to trusted sources and block public access to 3000 and 5432. You can restrict access to 443 during initial verification.
2. Synchronize the clock and apply system security updates. Allow disk space for live data and about seven full backups.
3. Use the default PostgreSQL cluster with local peer authentication. The `git` system user, group and database role, the `ourfruit` database and the application directories must be available for creation.

```bash
sudo apt-get update
sudo apt-get install nginx postgresql postgresql-client git curl openssl ca-certificates gettext-base jq certbot restic
sudo systemctl enable --now nginx postgresql
sudo certbot certonly --webroot -w /var/www/html -d papers.example.org --deploy-hook 'systemctl reload nginx'
sudo certbot renew --dry-run
```

## Install and sign in

Put the package for your CPU architecture and its `.sha256` file in a separate directory. Confirm the SHA-256 digest with the publisher. These commands assume the directory holds one package. Replace `siteowner` and the email address with your administrator's details.

```bash
sha256sum -c ourfruit-linux-*.tar.gz.sha256
tar -xzf ourfruit-linux-*.tar.gz
cd ourfruit-linux-*/
sudo ./install.sh papers.example.org siteowner owner@example.org
sudo cat /run/ourfruit-first-login
```

Immediately visit `https://papers.example.org/-/admin`, sign in with the generated temporary password and choose a unique password of at least 15 characters. Enroll an authenticator and store recovery codes offline. Sign in again to confirm access, then run `sudo rm /run/ourfruit-first-login`. Only root can read this file. It disappears on reboot.

- Create additional accounts in Site Administration. Two-factor enrollment is required for repositories, site administration and API requests by administrators. Email notifications and self-service password resets require separate SMTP setup.
- Edit `/etc/ourfruit/app.ini` and run `sudo systemctl restart ourfruit` to apply changes. The application listens on `127.0.0.1:3000`. Nginx serves HTTPS and limits requests to 128 MiB each.
- Before opening access, use a private browser window to verify that `/user/sign_up` says registration is disabled and `/-/admin` redirects to sign-in. Save and reopen a private draft as an administrator.

## Backups and alerts

The installer runs the first backup. Every day at 03:00 server time the application stops while the database, configuration, keys and persistent data under `/var/lib/ourfruit/data` are copied. Downtime depends on data volume. Sessions and temporary files are excluded. The local backups in `/var/backups/ourfruit` contain unencrypted keys. Only root can read them. Retention is about seven days.

Before launch, configure an independent offsite repository. For SFTP, set up a restricted backup key for root and verify the remote host key. Generate the repository password once on the new server and keep an offline copy. You need the original password for recovery.

```bash
sudo sh -c 'umask 077 && set -C && openssl rand -hex 32 > /root/ourfruit-restic.key'
sudo touch /etc/ourfruit-backup.env
sudo chmod 600 /etc/ourfruit-backup.env
sudoedit /etc/ourfruit-backup.env
```

Enter both lines, replacing the destination with your own.

```ini
RESTIC_REPOSITORY=sftp:backup@backup.example.org:/srv/ourfruit
RESTIC_PASSWORD_FILE=/root/ourfruit-restic.key
```

Initialize an empty repository only once. Uploads start after the application restarts. Set a separate retention policy at the backup destination and test recovery regularly.

```bash
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic init'
sudo systemctl start ourfruit-backup.service
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic check --read-data'
sudo systemctl start ourfruit-check.service
sudo systemctl list-timers 'ourfruit-*'
```

Every five minutes the server checks local HTTPS, certificate validity, the database, cache, disk space and backup age. Alerts trigger with seven days left on the certificate, at 85% disk usage or after 26 hours without a successful backup. Failures go to the system journal and to local root if `sendmail` is configured. Forward root mail to the on-call address and test delivery. Monitor availability externally as well. Inspect logs with `sudo journalctl -u ourfruit -u ourfruit-check -u ourfruit-backup`.

## Recovery and rollback

Keep each original package and checksum. Before an upgrade, pause writes, run a backup and verify the offsite copy. To roll back, restore the complete pre-upgrade snapshot on an isolated fresh server. Handle writes made since the snapshot separately.

1. Prepare a new server with the same domain, matching certificate and the same PostgreSQL major version. Leave traffic on the original server and use DNS validation for certificate issuance if needed.
2. Restore the offsite repository settings, credentials and original password. Retrieve the chosen snapshot from a trusted repository or copy one complete local timestamp directory.
3. Extract the matching original package. Run these commands from its directory, substituting the chosen snapshot ID and timestamp.

```bash
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic snapshots --tag ourfruit'
sudo bash -c 'set -a; source /etc/ourfruit-backup.env; restic restore SNAPSHOT_ID --target /root/restore --verify'
sudo ./install.sh papers.example.org --restore /root/restore/var/backups/ourfruit/20261214T030000Z
sudo systemctl start ourfruit-check.service
```

Use the original administrator account, password and second factor. Verify papers, attachments, repository history and backup timers before switching traffic. Keep the old site read-only or stopped to prevent writes on both servers.
