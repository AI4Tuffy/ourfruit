# ourfruit

[简体中文](README.zh-cn.md) · [繁體中文](README.zh-tw.md)

ourfruit is a self-hosted platform for writing, reviewing and publishing papers,
based on Gitea. Discussions and citations stay linked to the version they refer to.

This private repository contains the platform source code. For help using the
site, open **Docs** in the sidebar or start with the [user guide](docs/guide/en/getting-started.md),
[PDF guide](docs/guide/en/paper-pdf.md) or [ourfruit CLI](docs/guide/en/paper-cli.md).

Open **ourfruit CLI** in the sidebar (`/-/cli`) to download the client for Linux, macOS or Windows.
Run `make release-cli` to build the packages and checksums in `dist/cli/`.

## Build and run

Install the [build prerequisites](CONTRIBUTING.md#building-formatting-and-testing), then run:

```sh
make build
./bin/ourfruit web
```

A source build keeps its working files beside the binary by default. The supplied
Linux service uses `/var/lib/ourfruit` and reads `/etc/ourfruit/app.ini`.
Set `OURFRUIT_WORK_DIR` or pass `--work-path` to select a different directory.
See the [deployment and migration notes](docs/guide/en/deployment.md#migrating-an-existing-instance)
before starting ourfruit with an existing Gitea installation.

Run `make help` to list build, lint and test targets. See the
[team workflow](CONTRIBUTING.md) for code review and testing.

[MIT license](LICENSE)
