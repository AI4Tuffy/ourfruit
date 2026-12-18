# ourfruit CLI

<!-- doc-summary: 下载与校验 ourfruit CLI，连接站点，编辑和发布论文，查询版本与退出码 -->

从侧边栏打开 **ourfruit CLI**（`/-/cli`），选择 macOS / Linux 或 Windows PowerShell，复制安装命令并在终端运行。脚本会选择适合当前系统和处理器的 ZIP，校验 SHA-256 后安装。重新运行同一条命令即可更新。macOS 和 Linux 需要 `curl`、`unzip` 和 `sha256sum` 或 `shasum`。

运行 `ourfruit --version` 确认安装。复制的命令只调整当前终端的 `PATH`。如果新终端找不到 `ourfruit`，将 `~/.local/bin`（Windows 下为 `%USERPROFILE%\.local\bin`）加入用户的 `PATH`。

运行 `ourfruit uninstall` 卸载客户端。论文和登录信息会保留。如需退出账号，请先运行 `ourfruit auth logout`。

也可以手动下载 ZIP，对照页面上的 SHA-256 校验后解压。在解压目录运行 `./ourfruit install`，PowerShell 用 `.\ourfruit.exe install`。客户端与服务端程序同名，请分目录存放。

## 连接站点

首次运行 `ourfruit auth login` 时，CLI 会自动打开 [ourfruit.org](https://ourfruit.org) 的授权页。请在浏览器中核对账号并确认授权。登录成功后，CLI 会记住这个站点。

```sh
ourfruit auth login
ourfruit auth status
ourfruit cli version --check
ourfruit paper feed --limit 5
ourfruit paper --help
```

连接其他站点时，运行 `ourfruit --url https://papers.example.org auth login`，也可以设置环境变量 `OURFRUIT_URL`。站点地址应包含子路径，省略 `/api/v1`。除本机回环地址外，请使用 HTTPS。

`ourfruit auth login --no-browser` 只打印授权链接，请在同一台电脑打开。创建组织论文时用 `auth login --organization` 申请组织权限。凭据保存在系统密钥环，登录可以自动续期。请先解锁密钥环。`ourfruit auth switch @alice` 切换已登录的账号，`ourfruit auth logout` 清除本机当前登录。在网站的「设置」→「应用」中可撤销授权。

自动化脚本使用个人访问令牌时，请用 `OURFRUIT_URL` 或 `--url` 指定签发令牌的站点。在[个人设置](settings.md#应用与令牌)创建令牌后，使用终端的隐藏输入或 CI 密钥设置 `OURFRUIT_TOKEN`。运行 `ourfruit cli status` 核对账号、站点和权限。切换站点前，先清除原站点令牌。

按需授权。访问私有原稿需要仓库读取权限 `read:repository`，提交修改需要 `write:repository` 和仓库写权限。读取私人收藏列表需要 `read:user`，收藏操作不接受仅限公开资源的令牌。

所有命令组均支持 `--url`、`--token`、`--timeout`（单次 HTTP 请求默认 `30s`）和 `--json`。推荐通过环境变量传递令牌，避免把它留在命令历史中。成功时 `--json` 返回结果，失败时返回一个 `error` 对象，含 `code`、`message`、`retryable` 和 `exit_code`。

## 与网页共同写作

安装 Git 后，在新目录的上一级创建论文。默认创建公开论文，私有论文加 `--private`。已有网页论文用 `ourfruit repo clone alice/my-research`，再进入论文目录。

```sh
ourfruit init my-research --title "My research"
cd my-research
ourfruit author invite @bob
ourfruit author list
```

创建者自动署名。受邀人用自己的账号运行 `ourfruit author invitations`，然后用 `ourfruit author accept --repo alice/my-research` 接受，把 `accept` 换成 `decline` 可拒绝。也可以在网页的「合著邀请」里处理。私有论文需先给受邀人阅读权限，署名不授予写权限。

在「工作稿作者」或用 `ourfruit author up @bob`、`down @bob` 调整顺序，`remove @bob` 可取消邀请或移除合著者。合著者用 `ourfruit author leave` 退出。发布前请核对已接受的作者和顺序，旧版署名保持不变。

`paper.yaml` 只填写论文信息。标题必填，使用 LaTeX 源码时加 `body_format: latex`。

```yaml
title: My research
abstract: We compared two methods.
keywords: [data, analysis]
language: en
```

`paper.md` 写正文，`references.yaml` 写参考文献列表，无引用时填 `[]`。例如正文写 `[@study]`，参考文献可写成以下形式。

```yaml
- cite_key: study
  doi: 10.1000/example
```

在默认分支的仓库根目录操作。网页上有更新时先运行 `ourfruit sync` 快进同步，有分歧时用 Git 合并。

```sh
ourfruit preview
ourfruit preview -o preview.html
ourfruit submit -m "Update results"
ourfruit publish
```

预览读取本地稿件和站点已确认的作者，LaTeX 显示源码。加 `--offline` 可离线预览，不读取署名。`submit` 将三个稿件文件和可选的 `paper.pdf`、`figures/`、`materials/` 一起提交到网页工作稿。`publish` 发布当前已提交的版本，同一提交重复发布返回已有版本。只想创建远端论文时用 `ourfruit paper create`，旧版单文件格式加 `--legacy`。

## 编辑工作稿

将 `lab/scaling-atlas` 换成目标论文。下列操作只下载 `paper.md`。多文件论文的这个文件仅含正文，旧版单文件论文还包含开头的元数据。指定版本时可将 `--draft` 换成 `--version v1`、`--revision ID` 或 `--commit SHA`。已有同名文件时可用 `-o` 另存，确认要覆盖后才使用 `--force`。

```sh
ourfruit paper source lab/scaling-atlas --draft -o paper.md --json
```

编辑后，将输出的文件 `sha` 填入 `--sha`。下例创建分支并提交修改，省略 `--new-branch` 会直接提交到基础分支，默认使用仓库默认分支。若文件已被其他人修改，请另存最新原稿，合并改动后再提交。发布时使用审核过的提交 `commit`。

```sh
ourfruit paper update lab/scaling-atlas --file paper.md --sha "$FILE_SHA" --new-branch revise-table --message "补充表 2" --json
ourfruit paper pr create lab/scaling-atlas --head revise-table --title "补充表 2"
```

要取得整个仓库及历史记录，可安装 Git 并运行 `ourfruit repo clone lab/scaling-atlas`。此命令通过 HTTP(S) 克隆，后续的推送使用本机 Git 凭据。

## 检索和收藏

```sh
ourfruit paper feed --query scaling --page 1 --limit 10 --json
ourfruit paper citations lab/scaling-atlas --version v1
ourfruit paper attestations lab/scaling-atlas --verdict reproduced
ourfruit paper endorsements lab/scaling-atlas
ourfruit paper bookmark save lab/scaling-atlas --version v1 --collection "待读"
ourfruit paper bookmark list --json
ourfruit paper bookmark remove lab/scaling-atlas
```

向核验报告添加 `--discussion` 时填写讨论 ID，回复讨论和关联修订请求时用话题编号。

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
ourfruit paper feed --view materials --json
ourfruit paper endorse lab/scaling-atlas --version v1 --summary "样本选择和排除标准清楚" --json
ourfruit paper attest lab/scaling-atlas --version v1 --verdict reproduced --summary "独立重算得到表 2 的结果" --evidence "https://example.org/runs/42" --json
ourfruit paper create replication --cite lab/scaling-atlas@v1 --relation replicates --json
ourfruit paper pr create lab/scaling-atlas --head revise-table --title "补充样本说明" --discussion 4 --json
ourfruit paper pr review lab/scaling-atlas 5 --event COMMENT --body "已核对样本说明" --json
ourfruit paper publish lab/scaling-atlas --commit "$MERGED_SHA" --title "补充样本说明" --request-id sample-note-1 --json
```

`ourfruit paper feed` 默认按论文首次发布时间排序，发布新版本不会让论文重新排到前面。用 `--view materials` 找带材料的版本，或用 `--view challenges` 找有质疑记录的版本。旧视图 `battle_tested` 和 `hot_unverified` 已停用，显式请求会返回 HTTP 410。

`ourfruit paper get --json` 返回版本的 `lifecycle` 与 `report_summary`。报告各自计入复现（`reproduced`）、质疑（`challenged`）或反证（`falsified`）。认可和未结质疑讨论另计。每个账号对每版最多留一份当前报告，重复提交会更新原记录。提交时给出证据链接，或用 `--discussion` 指定同一提交的讨论 ID。站内讨论 URL 须指向本仓同一发布提交的锚点，读取它需要讨论权限；使用令牌时还需 `read:issue` 范围。

合著者可在 `ourfruit paper attest` 命令中加 `--coauthor` 主动披露，旧版单文件论文也可以在验证页与该版发布人共同确认署名。报告总数含关联方，详情注明已知关系。撤下自己的报告用 `ourfruit paper attest lab/scaling-atlas --version v1 --withdraw`，撤下认可用 `ourfruit paper endorse` 的同一选项。发布请求重试时复用相同的请求 ID、提交和标题。

网页上的收藏按本人账户保存，可分组并查看阅读进度。维护者可在修订历史中填写撤回原因。撤回后仍可打开已发布快照、查看证据和引用。

## 自动下载与版本查询

从站点根地址发送 `GET /api/v1/cli`，读取客户端名称、文档地址和 `latest_release_url`。下载就绪时，`GET /api/v1/cli/releases/latest` 返回本站当前提供的版本、`checksums_url` 和 `assets`。按 `os`（`darwin`、`windows`、`linux`）和 `arch`（`amd64`、`arm64`）选择文件，从 `browser_download_url` 下载并核对 `sha256`。

要固定版本，可请求 `GET /api/v1/cli/releases/{version}`。每个站点只提供当前随站发布的版本。未打包时发现接口会省略 `latest_release_url`，请求不可用的版本会返回 HTTP 404。

## 退出码说明

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功 |
| `1` | 通用 / 网络 / 服务端错误（若 JSON 中 `retryable: true` 可重试） |
| `2` | 命令参数无效、请求格式错误（HTTP `400`）或显式请求已停用的论文视图（HTTP `410`） |
| `3` | 未认证或权限不足（HTTP `401` / `403`） |
| `4` | 目标资源不存在（HTTP `404`） |
| `5` | 本地文件已存在、冲突或提交基线过期（HTTP `409` / `412`） |
| `6` | 校验失败，包括原稿 SHA 过期（HTTP `422`）或构建失败（`build status`） |
