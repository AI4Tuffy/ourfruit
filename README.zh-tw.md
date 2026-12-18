# ourfruit

[English](README.md) · [简体中文](README.zh-cn.md)

ourfruit 是以 Gitea 為基礎的自架論文協作平台，支援共同撰寫、審閱和發表論文。討論和引用始終指向對應的論文版本。

此私有儲存庫存放平台原始碼。使用網站時，可從側邊欄開啟「文件」，也可直接閱讀[快速入門](docs/guide/getting-started.md)、[PDF 預覽與提交](docs/guide/paper-pdf.md)和 [ourfruit CLI](docs/guide/paper-cli.md)。

從側邊欄開啟「ourfruit CLI」（`/-/cli`），下載 Linux、macOS 或 Windows 用戶端。執行 `make release-cli` 可在 `dist/cli/` 產生安裝包和校驗檔案。

## 建置與執行

安裝[建置所需工具](docs/dev/setup.md)後執行：

```sh
make build
./bin/ourfruit web
```

從原始碼建置時，預設工作目錄是執行檔所在目錄。專案提供的 Linux 服務使用 `/var/lib/ourfruit`，設定檔為 `/etc/ourfruit/app.ini`。可透過 `OURFRUIT_WORK_DIR` 或 `--work-path` 指定其他工作目錄。已有 Gitea 執行個體請先閱讀[部署與遷移說明](docs/guide/deployment.md#从已有实例迁移)。

執行 `make help` 可查看建置、檢查及測試指令。團隊協作請參閱[貢獻指南](CONTRIBUTING.zh-cn.md)、[從原始碼建置](docs/dev/deployment.md)和[文件索引](docs/README.md)。

[MIT 授權條款](LICENSE)
