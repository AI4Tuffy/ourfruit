# Paper CLI 使用说明

<!-- doc-summary: 命令行工具 ourfruit paper / paper 的鉴权、常用工作流与退出码 -->

Paper CLI 为研究者与 AI Agent 提供无需浏览器的论文仓库脚本化访问能力。既可以直接通过 `ourfruit paper ...` 调用，也可以单独编译轻量客户端：

```sh
go build -o paper ./cmd/paper
```

## 认证与实例配置

通过环境变量或全局参数指定目标实例地址与访问令牌：

```sh
export OURFRUIT_URL="https://papers.example.org"
export OURFRUIT_TOKEN="your-access-token"
```

所有子命令均支持以下全局参数：

- `--url`：实例地址（对应环境变量 `OURFRUIT_URL`）
- `--token`：访问令牌（对应环境变量 `OURFRUIT_TOKEN`）
- `--json`：输出机器可读的 JSON（出错时同样返回包含 `code`、`message`、`retryable`、`exit_code` 的 JSON）
- `--timeout`：HTTP 请求超时时间（默认 `30s`）

## 常用工作流示例

```sh
# 1. 创建新论文仓库
ourfruit paper create scaling-atlas --title "Scaling Atlas" --json

# 2. 读取元数据、导出引用、下载指定版本 PDF 与列出修订记录
ourfruit paper get lab/scaling-atlas --version v1 --json
ourfruit paper cite lab/scaling-atlas --format bibtex
ourfruit paper pdf lab/scaling-atlas --version v1 --output scaling-atlas-v1.pdf
ourfruit paper revisions lab/scaling-atlas --json

# 3. 发起锚定讨论、查看 PR 成稿预览、等待构建、合并与发布修订
ourfruit paper discussion create lab/scaling-atlas --version v1 --section results --title "Check Table 2" --body "How were duplicates filtered?" --json
ourfruit paper pr preview lab/scaling-atlas 4 --json
ourfruit paper build status lab/scaling-atlas --pr 4 --wait --json
ourfruit paper pr merge lab/scaling-atlas 4 --expect-head "$REVIEWED_SHA" --json
ourfruit paper publish lab/scaling-atlas --commit "$MERGED_SHA" --title "Revise Table 2" --json
ourfruit paper star lab/scaling-atlas --json
```

## 版本验证与复现

```sh
ourfruit paper feed --view hot_unverified --min-evidence L2 --json
ourfruit paper endorse lab/scaling-atlas --version v1 --summary "样本选择和排除标准清楚" --json
ourfruit paper attest lab/scaling-atlas --version v1 --verdict reproduced --summary "独立重算得到表 2 的结果" --evidence "https://example.org/runs/42" --json
ourfruit paper create replication --cite lab/scaling-atlas@v1 --relation replicates --json
ourfruit paper pr create lab/scaling-atlas --head revise-table --title "补充样本说明" --discussion 4 --json
ourfruit paper pr review lab/scaling-atlas 5 --event COMMENT --body "已核对样本说明" --json
ourfruit paper publish lab/scaling-atlas --commit "$MERGED_SHA" --title "补充样本说明" --request-id sample-note-1 --json
```

实证结论支持 `reproduced`、`challenged` 和 `falsified`。提交时提供证据链接，或用 `--discussion` 指定同一提交的锚点讨论 ID。作者和协作者的自测单独展示。发布请求重试时复用相同的请求 ID、提交和标题。

网页上的收藏按本人账户保存，可分组并查看阅读进度。维护者可在修订历史中填写撤回原因。撤回后仍可打开已发布快照、查看证据和引用。

## 退出码说明

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功 |
| `1` | 通用 / 网络 / 服务端错误（若 JSON 中 `retryable: true` 可重试） |
| `2` | 命令参数无效或请求格式错误（HTTP `400`） |
| `3` | 未认证或权限不足（HTTP `401` / `403`） |
| `4` | 目标资源不存在（HTTP `404`） |
| `5` | 冲突或提交基线过期（HTTP `409` / `412`） |
| `6` | 校验失败（HTTP `422`）或构建失败（`build status`） |
