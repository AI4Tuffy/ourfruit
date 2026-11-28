# ourfruit

[English](README.md) · [简体中文](README.zh-cn.md)

ourfruit 是以 Gitea 為基礎的自架論文協作平台。每個儲存庫承載論文正文（`paper.md`）、補充材料（`materials/`）、可回連原文版本的討論、修訂 PR 與不可變的發布版本，詳見[文件中心](docs/README.md)、[功能設計文件](docs/design/paper-platform.md)、[PDF 建置與預覽](docs/guide/paper-pdf.md)與 [Paper CLI](docs/guide/paper-cli.md)。專案採用 [MIT 授權條款](LICENSE)。

## 建置與執行

安裝[建置所需工具](docs/dev/setup.md)後執行：

```sh
make build
./bin/ourfruit web
```

從原始碼建置時，預設工作目錄是執行檔所在目錄。專案提供的 Linux 服務使用 `/var/lib/ourfruit`，設定檔為 `/etc/ourfruit/app.ini`。可透過 `OURFRUIT_WORK_DIR` 或 `--work-path` 指定其他工作目錄。已有 Gitea 執行個體請先閱讀[部署與遷移說明](docs/guide/deployment.md#从已有实例迁移)。

執行 `make help` 可查看建置、檢查及測試指令。詳見[開發指南](docs/dev/workflow.md)與[測試指南](docs/dev/testing.md)。
