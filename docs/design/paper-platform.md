# ourfruit 论文协作平台功能设计

<!-- doc-summary: 论文仓库结构、REST API、首版用户流程、Agent CLI/API 规划与交付路线 -->

**评审草案 · 2026-11-23** · 页面拆分与各页职责见 [页面架构与功能清单](pages.md)

读者可以从论文的章节或图表发起讨论，询问方法、分享复现结果、提出行内修改建议，或引用原稿新建独立的复现与延伸论文。作者团队通过同仓分支修改原稿并提修订请求（PR），在浏览器里看修改后的成稿，确认后合并。研究团队可以授权 AI 通过 CLI 完成同样的操作，并自动发布下一版。半年后，从旧引用点进来的读者仍能看到当时的正文、图表和作者名单。

**整站一篇论文对应一个仓库，已有仓库也通过同一入口阅读和协作。** Git 保存稿件、材料和修改历史，每条发布记录指向具体提交。这样，修正一个公式、补交一份实验结果，以及收藏待读论文、表达关注热度、对具体版本给出认可和讨论，都可以沿用同一套账号、权限和记录体系。

## 试用论文仓库首页

1. 新建论文时填写标题，系统默认在默认分支创建 `paper.md`。已有仓库直接进入论文页，缺少稿件时，维护者可点「添加正文」补上。打开页面不会改写已有提交。它可以是普通 Markdown，也可以在文件开头填写下面的元数据。

   ```markdown
   ---
   title: 重复样本如何影响基准评测？
   authors: [林夏, 周言]
   abstract: 比较原始记录数和去重后的独立问题数。
   references:                  # 可选；发布修订时自动建立站内引用索引
     - paper: chenmo/dedup-pilot
       version: v1              # 指向精确发布版本
       relation: extends        # cites | extends | replicates | challenges
     - doi: 10.48550/arXiv.2401.00001
   ---

   ## 实验结果
   ```

2. 打开仓库首页阅读。点击章节或表格旁的讨论入口即可提问，回复沿用仓库现有的账号和通知。讨论保留当时所读提交的原文链接。
3. 在「修订记录」选择「发布修订」，填写修改摘要。发布后首页展示该提交的稿件。后续编辑先进入工作稿，下一次正式发布后再面向读者。旧稿可从修订记录按日期打开。
4. 如有排版好的 PDF，将 `paper.pdf` 放在同一提交的根目录。提供有效的 `CITATION.cff` 或 `CITATION.bib` 可以启用引用入口。阅读页始终提供精确到提交的固定链接。
5. 将随稿公开的实验数据、复现脚本和附录放入 `materials/`，例如 `materials/data/sample-counts.csv`。补充材料页按所读稿次展示这些文件，可逐个下载或打包下载。补充材料只收录该目录内的数据、脚本、附录等文件，略过 README、正文和隐藏文件。

### 已可调用的 REST 接口

| 操作 | 接口与行为 |
| --- | --- |
| 新建论文 | `POST /api/v1/user/repos`，传 `name`、可选 `paper_title`。首次推送已有 Git 历史时可显式传 `auto_init: false`。 |
| 读取一稿 | `GET /api/v1/repos/{owner}/{repo}/paper` 返回标题、作者、摘要、提交和各项材料的下载地址。用 `draft=true`、`revision=<发布记录 ID>` 或 `paper_commit=<完整提交 ID>` 选稿。 |
| 发布修订 | `POST /api/v1/repos/{owner}/{repo}/paper/revisions`，传 `commit` 和 `title`。相同提交重试返回已发布记录；未发布且落后于工作稿的提交返回 HTTP 409。 |
| 讨论与协作 | 已有 Issue 编号和回复可在 `/discussions` 阅读。Agent 对 `/api/v1/repos/{owner}/{repo}/discussions` 用 GET 列表、用 POST 发起话题；可传 `commit` 和 `section` 定位原文。回复、PR 和 Star 沿用原有 API。 |
| 版本、引用、PDF 与构建 | `GET /api/v1/repos/{owner}/{repo}/paper/revisions` 列出已发布版本，`/paper/citation` 返回 APA/BibTeX 引用，`/paper/pdf` 获取当前或指定版本 PDF，`/paper/builds` 查询 PR 或提交的校验与构建状态。 |
| PR 成稿预览 | `GET /api/v1/repos/{owner}/{repo}/pulls/{index}/paper-preview` 返回基准稿、候选稿渲染 HTML、PDF 链接与静态校验结果。 |

PDF 构建工作流配置详见 [PDF 构建与预览](../guide/paper-pdf.md)，命令行用法详见 [Paper CLI 使用说明](../guide/paper-cli.md)。

## 1. 当前 Gitea 底座能复用什么

上节列出已可试用的入口。下表概括平台沿用的能力和后续方向。

| 用户要做的事 | 工作树已有能力 | 论文平台需要补齐 |
| --- | --- | --- |
| 建论文、找论文 | 个人和组织仓库、模板建仓、Explore 搜索、Topic。[仓库 API](../../routers/api/v1/repo/repo.go) · [Explore](../../routers/web/explore/repo.go) | 按论文标题或作者找论文 |
| 收藏、订阅、讨论 | Star、Watch、Issue、标签、评论和通知。[Star](../../models/repo/star.go) · [Watch](../../models/repo/watch.go) · [API 路由](../../routers/api/v1/api.go) | 将单一 `Star` 拆分为私有收藏（`Bookmark`）、公开热度（沿用 `Star`）与版本级信誉背书（`Endorse`）；用「引用 / 被引用（`Cited by`）」替代 Git `Fork`；讨论支持整篇、章节、图表与行内建议修改，并可关联到修订记录 |
| 团队修订、审核合并 | 同仓分支、PR、逐行评审、请求修改、受保护分支和状态检查。[PR 评审](../../routers/api/v1/repo/pull_review.go) · [分支保护](../../models/git/protected_branch.go) | 移除面向用户的论文 Fork；PR 专用于作者团队同仓协作与成稿预览（核对公式、图表与引用），外部协作改用行内建议修改与引用新建独立论文 |
| 生成、发布、引用 | 仓库提交可携带 `paper.pdf` 并进行静态校验；论文修订（`paper_revision`）保存标签、说明与归档 PDF；仓库首页识别 `CITATION.cff`、`CITATION.bib`，有效的 CFF 可生成 APA 和 BibTeX。[PDF 解析](../../services/paper/pdf.go) · [论文修订](../../models/paper/paper_revision.go) · [引用入口](../../routers/web/repo/view_home.go) | 提供静态校验流程与可归档的引用快照，已发布的论文修订及其标签不可修改或删除。[论文 API](../../routers/api/v1/paper/paper.go) |
| 让 Agent 操作 | REST API 已覆盖 Issue、PR、评审、Star、论文修订等操作，访问令牌有读写范围。[API 路由](../../routers/api/v1/api.go) · [令牌范围](../../models/auth/access_token_scope.go) | 在论文 REST API 上提供专用 CLI，补充构建任务查询 |

## 2. 首版用户流程

### 创建论文与整理材料

- **新建**。个人或组织选择「新建论文」，设置仓库可见性，用模板生成可直接预览的 Markdown 稿件。已有仓库使用相同的正文入口。Git 地址、既有 Issue 和 PR 继续沿用。
- **编辑**。网页编辑器与 Git 操作同一份原稿。模板以 `paper.md` 为入口，文件头保存标题、有序作者、摘要、关键词和正文许可；正文可引用仓库内的图片、表格、公式和参考文献。页面上的元数据编辑也生成 Git 修改，作者能在 PR 中看到署名和顺序的变化。
- **导入与署名**。后续可从现有 CFF 预填标题和作者，由维护者确认。此后论文页和各版引用以该版原稿为准，版本号和发布日期由发布记录提供。Git 贡献者和 Agent 操作者显示在贡献记录里，论文署名按原稿排列。
- **实验材料**。作者可关联同一仓库内的代码、结果、附录，也可填外部数据集及其版本或 DOI。站内材料链接固定到本版提交，外部链接保留作者填入的版本标识。读者从正文即可找到某张图用到的数据和脚本。

### 阅读、收藏与发现

- 论文首页默认打开最新已发布版，展示标题、作者、摘要、目录、正文，以及顶栏的「收藏（Bookmark）」「感兴趣（Star）」「引用（Cited by N）」与正文的「下载 PDF」「认可此版」「订阅（Watch）」。点击「引用」可复制 APA/BibTeX 或「基于此文新建论文」（只预填版本级 `references` 元数据，不拷贝原正文与署名）；点击被引用计数进入 `/citations` 查看引用与被引用谱系。标题下的稿次选择器显示「11 月 20 日修订」或「11 月 8 日首次发布」，旁边用一句话交代本次改动。导航中的「修订记录」列出历次发布日期和修订摘要。跨年时补年份，同日多次修订时补时间。首次发布前，有仓库读取权限的人看到「草稿」。
- 把原先混杂在 `Star` 中的反馈拆成清晰动作：
  - **收藏（Bookmark）**：「先存着以后看」的私有书签/阅读清单，绑定整篇论文，默认仅自己可见，不计入公开热度、榜单排序或信誉计算。
  - **感兴趣（Star）**：「觉得有意思」的公开热度信号，绑定整篇论文，沿用原有 Star 接口与计数，新版本发布后保留；仅反映关注热度与驱动待验发现，不代表科学正确性。
  - **认可此版（Endorse）**：「读过并认可」的版本级信誉背书，需绑定具体已发布版本并附简短理由，发布新版后重新累计，用于高质量论文筛选（详见 [开放科学对抗验证与社区筛选设计](paper-arena.md)）。
  - **订阅（Watch）**：用于接收新版本发布或关键讨论通知。发布页显示版本、日期、修改说明、源提交和关联 PR，论文的学术评审状态单独展示。
- 「发现论文」首版收录公开且已发布的论文，按标题、作者或关键词检索，可按学科主题筛选，按最新发布或公开热度（Star）排序；进入公网对抗筛选阶段后，主榜切换为按信誉加权认可（`Weighted Endorsements`）与独立复现排序，并增设「高热待验」等视图（详见 [paper-arena.md](paper-arena.md)）。每篇只显示一条结果，点击进入最新版。私有仓库的阅读页、附件、预览和 API 均沿用仓库可见性。

### 从正文发起讨论、提出修改

1. 读者可在「讨论」页点「发起讨论」，也可在首次发布稿的表 2 旁点「讨论此表」，问「同一道题换了编号，还算一个样本吗？」。后者自动附上该版表格的固定链接。作者和其他读者可直接回复，也可开新话题分享复现或提出勘误。讨论列表按最近回复展示，读者可以一直交流。
2. 外部读者或外部 Agent 无需 Fork：可在讨论中直接发起**行内建议修改（Suggested Edit）**，由作者团队一键采纳入工作稿；若涉及大段复现、延伸研究或反驳论证，则通过**「引用此版新建独立论文」**保留独立署名并建立 `replicates` / `extends` / `challenges` 谱系（如需长期合著再邀请加入协作者）。作者团队（合著者与授权团队 Agent）直接在同仓分支提交修订 PR（可同时包含正文、修正后的表格和生成脚本），并关联原讨论；讨论保留原文及来回回复，合并后显示对应的修订记录。
3. PR 页面保留源码差异与逐行评论，增加基准稿和候选稿的 HTML 预览、候选 PDF 及构建结果。每个预览标明提交；新提交到达时显示「构建中」。审阅人可要求修改、批准或按仓库规则合并。公开 PR 意见与版本一起可追溯，期刊或会议的录用状态单独记录。
4. 11 月 20 日修订稿发布后，原讨论仍指向 11 月 8 日首次发布稿中的表 2。读者可在修订记录里看到「更正表 2 的去重样本数」，并沿链接查看讨论和改动。

讨论页收录该仓库所有普通 Issue，沿用原有编号、评论、权限和通知。PR 有独立入口。通过正文发起的讨论附带所读提交和章节链接。论文 PR 可以关联讨论，开放交流的话题无需指定负责人或关闭。[GitHub Discussions](https://docs.github.com/en/discussions/collaborating-with-your-community-using-discussions/about-discussions) · [GitLab 讨论串](https://docs.gitlab.com/user/discussions/)

### 自动发布与引用

| 触发 | 平台行为 | 读者或作者看到什么 |
| --- | --- | --- |
| PR 建立或更新 | 用平台维护的构建模板为具体提交生成 HTML/PDF，检查引用、图片路径和必填字段 | PR 显示预览或可定位到文件的错误；草稿预览附提交号 |
| 合并到默认分支 | 构建实际合并后的提交。默认更新工作稿；维护者可预先开启「合并后自动发布」 | 开启后，检查通过即生成下一版，无须再次点击发布。设置页说明启用者及适用分支 |
| 手动或 CLI 发布 | 有发布权限者选择默认分支上的确定提交，填写修改说明，或采用已合并 PR 的摘要。服务端核对发布条件 | 网页和 CLI 返回同一个发布任务，完成后得到版本地址和引用 |
| 构建失败、请求超时或重复投递 | 失败保留诊断和前一成功版；重试同一发布请求返回原任务或结果；同一论文同一提交只发布一次 | 不占用公开版本号，不出现半套产物。连续合并时依分支先后发布，旧任务晚完成也不会覆盖新版 |

首版的「发布」指在本实例形成可引用的预印本。公开发布要求仓库可公开读取；私有仓库可在原可见范围内试读和验证。因论文协作不再使用跨仓 Fork PR，PR 预览仅面向作者团队的同仓分支且只处理稿件材料、不运行稿件自带脚本，从源头规避不可信代码执行风险。

每次发布固定版本号（`v1`、`v2`…）、源提交、作者顺序、发布者、时间、HTML、PDF 及校验值。阅读页用日期和修订摘要指代稿次；精确引用、固定链接、CLI 和 API 保留稳定版本号。读者可复制该版链接、APA 或 BibTeX。论文改名后原引用仍可解析。仓库转私有后，读取旧版本也须鉴权。

普通 Release 编辑、标签移动或附件替换均不得改变已发布快照。更正发新版；撤回时由维护者填写原因，原链接展示原因和日期。最新一版被撤回后，论文首页提示撤回事宜，并链接到仍可阅读的历史版本。

## 3. 给 AI Agent 的 CLI 和 API

首版交付一个可指向自托管实例的用户端 CLI（命令为 `ourfruit paper ...` 或独立二进制 `paper`）。创建论文、查询或下载指定版本、Star、发起和回复讨论、创建与评审 PR、合并、查构建、发布及导出引用都应能无浏览器完成。协作命令复用现有 REST API。论文接口补充话题定位、预览、发布任务、版本和引用。上游 Gitea 的 `gt` 已提供通用协作命令，可参考它的 JSON 输出和退出码约定。[Gitea CLI](https://blog.gitea.com/release-of-gitea-cli-1.0.0/)

以下为**流程示意**（实际已实现子命令与参数以 [Paper CLI 使用说明](../guide/paper-cli.md) 为准）。例如，作者 Agent 用 `paper create lab/atlas --template markdown --visibility public --json` 建论文，外部研究者 Agent 可用 `paper create chenmo/atlas-repro --cite lab/atlas@v1 --relation replicates --json` 引用已有版本并新建独立论文，读者 Agent 用 `paper star lab/atlas --json` 表达公开感兴趣（私有书签与版本级 `paper endorse` 使用独立命令与接口，互不混淆）；规划中还将提供 `/api/v1/repos/{owner}/{repo}/paper/citations` 读写双向引用图谱。下面的修订流程假设各账号已配置实例和相应权限的令牌，且仅具备同仓写权限的作者团队或授权协作者通过同仓分支推送修订；外部读者则通过讨论中的行内建议修改或引用新建独立论文参与协作。

```sh
paper discussion create lab/atlas --version v1 --section results --title "表 2 是怎么处理重复样本的？" --json
paper pr create lab/atlas --head fix-table-2 --base main --discussion "$DISCUSSION_NUMBER" --json
paper build status lab/atlas --pr "$PR_NUMBER" --wait --json
paper pr merge lab/atlas "$PR_NUMBER" --expect-head "$REVIEWED_SHA" --json
paper publish lab/atlas --commit "$MERGED_SHA" --request-id "$REQUEST_ID" --json
paper job get lab/atlas "$JOB_ID" --wait --json
```

- **身份与权限**。Agent 使用可撤销、限定到目标论文的凭据，按授权读取、讨论/提交实证、同仓修订、合并或发布。合并服从仓库分支保护；直接调用发布 API 也要检查发布权限。审计记录显示实际执行账号、授权者、目标提交和结果。
- **机器可读结果**。支持显式实例、环境变量令牌、非交互模式和稳定的 JSON 字段。异步调用返回 `job_id`、`status`、`commit`，成功后返回 `version` 和 `url`。查询与等待指向同一任务，错误包含稳定的 `code`、可读说明及是否可重试。
- **重试与冲突**。同一请求标识与相同参数返回已有结果；同一标识换了提交则报冲突。合并时校验已审阅的 PR 头提交。权限不足、构建失败和版本冲突有可区分的退出码，Agent 可决定修稿、重新评审或稍后查询。示例最后两步适用于显式发布；已开启自动发布的仓库可直接按合并提交查询发布结果。

## 4. 交付顺序与验收

| 优先级 | 交付范围 | 可演示的完成条件 |
| --- | --- | --- |
| P0 · 首版 | 论文模板与存量仓库补稿、Markdown 到 HTML/PDF、阅读与搜索、Star/Watch、可定位原文的讨论、同仓成稿预览 PR、修订记录、版本引用、CLI/API 和自动发布 | 作者首次发布后，读者从表 2 提问。作者回复，团队协作者通过同仓分支关联 PR。授权 Agent 查询预览并按策略合并后，读者按日期和改动找到修订稿，原讨论与引用仍能打开首次发布稿 |
| P1 · 扩展作者群 | LaTeX 多文件与 BibTeX 工程、已有 PDF 导入、版本间正文差异、按版本邀请同行给出具名评审、关联 ORCID、可选 DOI 归档 | LaTeX 工程可从 PR 预览到发布；仅有 PDF 的论文可收藏、讨论和按版替换文件；评审与 DOI 可定位到对应版本 |
| P2 · 研究协作 | 结构化复现报告、引用关系、作者和学科订阅、基于同一 API 的 MCP 工具 | 读者能从某版的结果跳到复现材料和报告；Agent 能从 MCP 获得与 CLI 一致的版本和权限结果 |

**首版验收还要覆盖三条失败路径。** ① 删除稿件引用的图片，PR 标出缺失路径，既有发布版仍可读。② 对同一提交重复发起发布，同时合入下一次修改，最终每个成功提交只有一个版本，最新版顺序正确。③ 用只有贡献权限的 Agent 直接请求发布，或匿名访问私有预览及其 PDF 直链，服务端拒绝访问。

### 当前进展与待办

> 现存架构问题的系统性评估与分阶段改进排期见 [架构问题与改进安排](improvement-plan.md)。

- **已完成（P0 主链路）**：论文阅读与目录/章节锚点讨论、不可变修订发布与保护、PR 成稿预览与静态校验状态检查、合并后自动发布开关、论文元数据索引与发现页检索排序、站内 PDF 内嵌预览（仓库 `paper.pdf`）、APA/BibTeX 引用接口与 `ourfruit paper` / 独立 `paper` CLI。
- **上线前待补齐**：
  - Web 阅读页「引用此版」在缺少 `CITATION.cff` / `CITATION.bib` 时支持基于 `paper.md` frontmatter 兜底生成引用。
  - 补齐 `zh-CN` 论文界面文案（需先确认是否自行维护非英文 locale）。
  - 为已有实例提供存量仓库论文索引回填命令。
  - 实现已发布版本撤回机制（填写撤回原因、首页提示并保留历史版本可读）。
  - CLI 补齐 `pr create --discussion`、`pr review`、`publish --request-id` 幂等键，以及 `create --cite ... --relation ...`。
  - **去 Fork 化与双向引用**：`已完成` 物理删除 Fork 能力（含 Web / API 入口与同步上游）、顶栏 `引用（Cited by N）`、`paper.md` 的 `references` 字段与 `paper_citation` 索引（发布修订时写入，只解析到已发布版本，按读者权限过滤）、`/citations` 谱系页与「基于此文新建论文」。`待补齐` 讨论中的行内建议修改（Suggested Edit）、`/paper/citations` API 与 CLI `create --cite`、存量修订的引用回填。
- **验收与测试待补充**：
  - 补充浏览器 E2E 测试，覆盖论文阅读、锚点讨论、PR 成稿预览与 PDF 切换。
- **后续阶段（P1 / P2）**：按上表推进 LaTeX 多文件与 BibTeX 工程、纯 PDF 导入、渲染级版本对比、按版本具名同行评审、ORCID 关联与可选 DOI 归档，以及结构化复现报告、跨论文引用图谱（`cites` / `extends` / `replicates` / `challenges`）、订阅和基于同套 API 的 MCP 工具。
- **公网筛选与对抗验证方向**：公网开放部署采用物种中立（不区分人类与 AI）的红蓝对抗验证与信誉筛选机制，并将单一 `Star` 明确拆分为私有收藏（`Bookmark`）、公开热度（`Star`）与版本级信誉背书（`Endorse`），详见 [开放科学对抗验证与社区筛选设计](paper-arena.md)。

## 5. 设计取舍的依据

- GitHub 在仓库首页提供引用入口，Manubot 将论文源文件放进 Git，在 PR 上检查构建，在主分支更新后产出 HTML 和 PDF。ourfruit 可以把这套操作做成建论文时就能选的模板。[GitHub 引用文件](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-citation-files) · [Manubot 论文模板](https://github.com/manubot/rootstock)
- GitLab 为分支或合并请求提供独立预览地址。论文评审也需要打开候选稿，特别是源码差异难以显示的公式换行和图表排版。[GitLab Review Apps](https://docs.gitlab.com/ci/review_apps/)
- Zenodo 将新版本链接到已有记录，每版有独立的文件、元数据和持久标识。首版先提供站内固定版本地址；接入外部归档后，页面须区分本版 DOI、论文的其他版本及期刊发表记录。[Zenodo 版本管理](https://help.zenodo.org/docs/deposit/manage-versions/)
- 论文协作不像开源代码那样通过 `Fork` 复制别人的正文并另起署名，而是通过**版本级结构化引用**建立学术谱系；因此平台禁用面向用户的论文 `Fork`，将 PR 收敛为作者团队的同仓修订审核，外部协作则通过锚点讨论（含行内建议修改）、实证声明与「引用并新建独立论文」完成。
