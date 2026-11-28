# ourfruit

[English](README.md) · [繁體中文](README.zh-tw.md)

ourfruit 是基于 Gitea 的自托管论文协作平台。每个仓库承载论文正文（`paper.md`）、补充材料（`materials/`）、可回链原文稿次的讨论、修订 PR 与不可变的发布版本，详见[文档中心](docs/README.md)、[功能设计文档](docs/design/paper-platform.md)、[PDF 构建与预览](docs/guide/paper-pdf.md)与 [Paper CLI](docs/guide/paper-cli.md)。项目采用 [MIT 许可证](LICENSE)。

## 构建和运行

安装[构建依赖](docs/dev/setup.md)后执行：

```sh
make build
./bin/ourfruit web
```

从源码构建时，默认工作目录是二进制文件所在目录。项目提供的 Linux 服务使用 `/var/lib/ourfruit`，配置文件为 `/etc/ourfruit/app.ini`。可通过 `OURFRUIT_WORK_DIR` 或 `--work-path` 指定其他工作目录。已有 Gitea 实例请先阅读[部署和迁移说明](docs/guide/deployment.md#从已有实例迁移)。

运行 `make help` 可查看构建、检查和测试命令。详见[开发指南](docs/dev/workflow.md)和[测试指南](docs/dev/testing.md)。
