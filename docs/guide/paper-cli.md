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
