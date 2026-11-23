# Prepare build environment

Complete the steps in [build-setup.md](build-setup.md) to prepare your environment for building ourfruit from source.

## Choose a branch

By default, the cloned repository is on main branch (the current development branch for next major release, aka: main nightly).

You can switch to a versioned branch (the branch for the next minor stable release, aka: stable nightly )
or a versioned tag (matches the official releases with version numbers)

To test a Pull Request, you can fetch its code by its Pull Request number (take `PR #123456` as example):

```bash
git fetch origin pull/123456/head:pr-123456
```

# Build

Various [make tasks](../Makefile)
are provided to keep the build process as simple as possible.

Depending on requirements, the following build tags can be included.

- `bindata`: Build a single monolithic binary, with all assets included. Required for distribution and production build.
- `pam`: Enable support for PAM (Linux Pluggable Authentication Modules).
  Can be used to authenticate local users or extend authentication to methods available to PAM.

To include all assets, use the `bindata` tag:

```bash
TAGS="bindata" make build
```

## Changing default paths

ourfruit will search for a number of things from the _`CustomPath`_.
In a portable build, the work directory (_`AppWorkPath`_) defaults to the directory containing the executable.
The custom directory defaults to `custom/` under the work directory, and the configuration file (_`CustomConf`_) defaults to `$(CustomPath)/conf/app.ini`.

These values, although useful when developing, may conflict with downstream users preferences.

For packagers who need to use paths like `/etc/ourfruit/app.ini`,
they should define these values at build time for `make build` by environment variable like
`LDFLAGS='-X "module.Var1=Value1" -X "module.Var2=Value2"' TAGS="bindata" make build`.

- _`CustomConf`_: `-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomConf=/etc/ourfruit/app.ini"`
- _`AppWorkPath`_: `-X "github.com/AI4Tuffy/ourfruit/modules/setting.AppWorkPath=/var/lib/ourfruit"`
- _`CustomPath`_: `-X "github.com/AI4Tuffy/ourfruit/modules/setting.CustomPath=/var/lib/ourfruit/custom"`
- Default PID file location: `-X "github.com/AI4Tuffy/ourfruit/cmd.PIDFile=/run/ourfruit.pid"`

Add as many of the strings with their preceding `-X` to the `LDFLAGS` variable and run `make build`
with the appropriate `TAGS` as above.

Running `ourfruit help` will allow you to review what the computed settings will be for your `ourfruit`.

## Existing installations

Stop the old service and back up its configuration, database, repositories and
storage before starting ourfruit. Linux release binaries and the systemd unit use
`/var/lib/ourfruit` as their work directory. The unit reads `/etc/ourfruit/app.ini`. For an in-place upgrade, point `--config` and `--work-path` at
the existing installation and keep its secrets and absolute storage paths.
When moving files, also update `WORK_PATH` and any absolute paths in `app.ini`.

- On a new installation the default SQLite file is `ourfruit.db` and the
  repository directory is `ourfruit-repositories`, under `APP_DATA_PATH`.
  Existing `gitea.db` and `gitea-repositories` are used when their new names
  are absent. Explicit `[database] PATH` and `[repository] ROOT` take precedence.
- For an existing external search index, set `ISSUE_INDEXER_NAME` and
  `REPO_INDEXER_NAME` to its current names under `[indexer]`.
- For object storage, explicitly set `MINIO_BUCKET` or `AZURE_BLOB_CONTAINER`
  to the existing name if you relied on the old default of `gitea`.
- In the rootful image, mount persistent storage at `/var/lib/ourfruit`.
  The former `/data/gitea`, `/data/git` and `/data/ssh` directories correspond
  to `app`, `git` and `ssh` under this mount. Update absolute paths in the old
  configuration or provide corresponding mounts. In the rootless image, mount
  the old work and configuration volumes at `/var/lib/ourfruit` and `/etc/ourfruit`.
- Rename deployment environment variables to the `OURFRUIT_` prefix. The binary
  also accepts `GITEA_WORK_DIR`, `GITEA_CUSTOM` and `GITEA__section__key`
  during migration. A corresponding `OURFRUIT_` value takes precedence.
- Regenerate repository hooks and authorized keys from the administration page
  after moving the binary. Retain SSH host keys to preserve server fingerprints.
- New dump archives contain the database export in `ourfruit-db.sql`. Update
  restore scripts that read `gitea-db.sql` from the archive.
- To preserve login cookies, explicitly set `[session] COOKIE_NAME` and
  `[security] COOKIE_REMEMBER_NAME` to the previous values.
- Update checks require a release metadata URL in `[cron.update_checker]
  HTTP_ENDPOINT`. An empty endpoint skips the task, including for existing
  configurations with `ENABLED = true`.

## Cross Build

ourfruit uses the Go toolchain variables for cross-building.

For example, to cross build for Linux ARM64:

```
GOOS=linux GOARCH=arm64 TAGS="bindata" make build
```

### Adding shell autocompletion

Shell completion can be generated directly from binary with:
```sh
ourfruit completion <shell>
```

Supported values for `<shell>` are `bash`, `fish`, `pwsh` and `zsh`.
Details on how to load the completion for your shell can be found in the completion command help.

## Source Maps

By default, ourfruit generates reduced source maps for frontend files to conserve space. This can be controlled with the `ENABLE_SOURCEMAP` environment variable:

- `ENABLE_SOURCEMAP=true` generates all source maps, the default for development builds
- `ENABLE_SOURCEMAP=reduced` generates limited source maps, the default for production builds
- `ENABLE_SOURCEMAP=false` generates no source maps
