# ourfruit

[简体中文](README.zh-cn.md) · [繁體中文](README.zh-tw.md)

ourfruit is a self-hosted paper collaboration platform derived from Gitea. Every
repository hosts a manuscript (`paper.md`), supplementary materials (`materials/`),
discussions anchored to specific revisions, pull requests, and immutable published
revisions. See the [documentation hub](docs/README.md), [platform design notes](docs/design/paper-platform.md),
[PDF build and preview](docs/guide/paper-pdf.md), and [Paper CLI](docs/guide/paper-cli.md).
The project is distributed under the [MIT license](LICENSE).

## Build and run

Install the [build prerequisites](docs/dev/setup.md), then run:

```sh
make build
./bin/ourfruit web
```

A source build keeps its working files beside the binary by default. The supplied
Linux service uses `/var/lib/ourfruit` and reads `/etc/ourfruit/app.ini`.
Set `OURFRUIT_WORK_DIR` or pass `--work-path` to select a different directory.
See the [deployment and migration notes](docs/guide/deployment.md#从已有实例迁移)
before starting ourfruit with an existing Gitea installation.

Run `make help` to list build, lint and test targets. See the
[development guide](docs/dev/workflow.md) and [testing guide](docs/dev/testing.md)
for individual commands.
