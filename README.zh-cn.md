# ourfruit

[English](README.md) · [繁體中文](README.zh-tw.md)

ourfruit 是基于 Gitea 的自托管论文协作平台，支持共同写作、审阅和发表论文。讨论和引用始终指向对应的论文版本。

本私有仓库保存平台源码。使用站点时，可从侧边栏打开「文档」，也可直接阅读[快速开始](docs/guide/getting-started.md)、[PDF 预览与提交](docs/guide/paper-pdf.md)和 [ourfruit CLI](docs/guide/paper-cli.md)。

从侧边栏打开「ourfruit CLI」（`/-/cli`），下载 Linux、macOS 或 Windows 客户端。执行 `make release-cli` 可在 `dist/cli/` 生成安装包和校验文件。

## 构建和运行

安装[构建依赖](docs/dev/setup.md)后执行：

```sh
make build
./bin/ourfruit web
```

从源码构建时，默认工作目录是二进制文件所在目录。项目提供的 Linux 服务使用 `/var/lib/ourfruit`，配置文件为 `/etc/ourfruit/app.ini`。可通过 `OURFRUIT_WORK_DIR` 或 `--work-path` 指定其他工作目录。已有 Gitea 实例请先阅读[部署和迁移说明](docs/guide/deployment.md#从已有实例迁移)。

运行 `make help` 可查看构建、检查和测试命令。团队协作请参阅[贡献指南](CONTRIBUTING.zh-cn.md)、[源码构建](docs/dev/deployment.md)和[文档索引](docs/README.md)。

[MIT 许可证](LICENSE)
