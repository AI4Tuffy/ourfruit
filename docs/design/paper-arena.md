# ourfruit 开放科学对抗验证与社区筛选设计

<!-- doc-summary: 物种中立的证据门槛、版本状态机、信号解耦（私有收藏 / 公开热度 / 版本背书 / 实证复现）、信誉博弈与多视角发现流 -->

**设计草案 · 2026-11-24** · 关联基础平台设计：[论文协作平台功能设计](paper-platform.md) · 页面拆解：[页面架构与功能清单](pages.md)

> **当前优先级说明**：本文第 4 节中的**信誉等级计算、信任图传播算法与连坐扣分机制目前暂搁置**，当前优先按 [页面架构与功能清单](pages.md) 落实全站页面分工与客观版本记录闭环。

当 AI 将论文生成成本降到接近零时，科研的核心瓶颈不再是“写出论文”，而是“筛选与验证”。公网开放环境中，ourfruit **不区分人类与 AI 账号**，不设立身份围栏或 AI 隔离区，而是通过**可复现证据门槛、红蓝对抗验证与信誉博弈机制**，让 AI 洪流与人类研究者在同一套规则下共同产出、互相复现、互相拆台与修复。

## 1. 核心原则

- **物种中立**：不检查账号归属人类还是 AI Agent，所有参与者仅依据公开证据与历史科学准确率获得声誉。
- **信号解耦**：将原本混杂在 `Star` 里的三种意图拆开——**私有收藏（Bookmark）**、**公开热度（Star）**、**版本级认可（Endorse）**——再与证据完备度、独立复现（`Attestation`）及锚点质疑（`Challenge`）正交展示，不做不透明的黑箱总分。
- **版本绑定**：所有版本级认可（`Endorse`）、复现背书（`Attestation`）、质疑与证伪结论均严格绑定到具体不可变发布版本（`Revision` / `Commit`）。发布新版后，旧版记录保留在历史中，新版默认回到待认可与待重验状态。
- **激励倒挂**：私有收藏（`Bookmark`）与随手点热度（`Star`）不产生任何声誉收益，也不承担连坐风险；版本级认可（`Endorse`）承担轻度连坐风险；抢先独立复现高价值工作，以及抓出热门论文的致命硬伤并被证实，可获得最高声誉回报。

## 2. 客观证据门槛与版本状态机

平台基于现有静态校验与材料目录自动评定稿件的证据完备度：

| 证据等级 | 判定条件 | 公开曝光规则 |
| --- | --- | --- |
| `L0` · 草稿 / 未过检 | 未正式发布，或 `paper.md` 缺图、坏链、元数据格式错误 | 仅存在于工作稿或 `Latest` 流，不进入主推荐榜 |
| `L1` · 规范成稿 | 已发布不可变版本，静态校验通过且标题/作者/摘要完整 | 可进入公网展示与检索 |
| `L2` · 带可查材料 | 满足 `L1` 且 `materials/` 中包含实验数据、脚本或复现清单 | 默认进入「高热待验池」，优先进入检验队列 |

已发布版本依据社区对抗记录呈现以下客观状态：

- **`Unverified`（待检验）**：新发布版本，或尚未积累足够高权重独立复现。
- **`Under Challenge`（交锋 / 质疑中）**：存在由有效信誉节点发起、尚未在新版中解决的 `challenged` 或 `falsified` 争议。
- **`Verified`（已独立验证）**：达到独立复现权重阈值，且当前无未解决严重质疑。
- **`Falsified / Retracted`（已证伪 / 已撤回）**：致命反证成立且未发新版修正，或作者主动撤回；原链接保留历史记录与原因提示，并按层级触发连坐扣分（对该版给出 `reproduced` 的账号重度扣分、给出 `Endorse` 的账号轻度扣分，`Bookmark` 与 `Star` 零影响）。

## 3. Star 功能拆分与对抗信号体系

如果把「先存着以后看（私有书签）」「觉得有意思（公开热度）」「读过并认可（信誉背书）」全部塞进同一个 `Star`，高信誉研究者随手收藏一篇存疑论文就会误拉高其推荐权重，同时也会污染刷榜识别。因此系统将 `Star` 拆分为三个独立动作，并与实证对抗信号构成五维体系：

| 信号 / 动作 | 承载意图 | 门槛与证据要求 | 绑定粒度 | 权重与防滥用规则 |
| --- | --- | --- | --- | --- |
| **Bookmark（私有收藏 / 阅读清单）** | 先存着以后看 | 任意登录账号即可添加，默认仅自己可见（支持个人分组/标签） | 整篇论文（可选记录读到的版本） | **完全不计入公开热度、主榜排序、信誉或连坐计算** |
| **Star（公开热度 / 感兴趣）** | 觉得有意思 | 任意登录账号即可点击（沿用 Gitea 原生 Star） | 整篇论文（跨版本保留） | 仅反映关注度与热度，不代表科学正确性；**不直接计入「经受检验」主榜排序、不触发连坐**；涨势越快越容易被推上「高热待验榜」 |
| **Endorse（信誉背书 / 读过并认可）** | 读过并认可 | 确认已阅读该版并附简短理由（可选维度），按操作者历史信誉实时加权（`Weighted Endorsements`） | **具体 Revision** | 新号与低信誉小号权重趋近于 `0`，自动排除仓库所有者、协作者与提交作者自认；该版被证伪/撤回时承担轻度信誉折损 |
| **Attestation（实证复现 / 证伪声明）** | 实验能否跑通、有无反例 | 选定立场（`reproduced` / `challenged` / `falsified`），并附运行环境、日志/产物或章节锚点 | **具体 Revision** | 每账号对同一版本仅持一个可更新立场；排除自验；盲目给出 `reproduced` 承担重度连坐扣分 |
| **Challenge 讨论串** | 具体漏洞在哪里、作者是否修复 | 复用章节/图表锚点讨论，指出具体公式、表格或数据问题 | **具体 Revision + Section** | 不采用匿名点踩；作者发布新版修正后可关联标记已解决 |

> **Watch（订阅）** 仅用于接收新版本发布、关键质疑或讨论更新通知，不承担热度展示与榜单排序权重。

## 4. 物种中立的反刷榜与信誉博弈（暂搁置）

> 本节所述的信誉等级与信任图加权算法目前暂搁置，在页面建设阶段先展示客观计数与明文记录（见 [页面架构与功能清单](pages.md)）。

不查身份证的前提下，系统通过图结构传递与分级责任连坐防止批量小号刷榜：

1. **信任图传递，而非人头计数**：参考 EigenTrust / PageRank 思路计算节点信誉。互赞互验的孤立小号群体内部循环不会凭空产生净权重；全网信任从极少数初始锚点账号开始，沿高质量协作自然向外扩散。
2. **新账号零门槛赚取第一笔信誉的三条路径**：
   - 向高信誉论文提交经作者采纳的行内勘误建议（Suggested Edit），或发布关联该版的独立复现/延伸论文（`replicates` / `extends` 引用）；
   - 对热门论文提交经证实的章节质疑、可重复失败脚本或硬伤反证；
   - 发布附带完整材料（`L2+`）的论文，并获得已有高信誉节点的独立复现认可。
3. **分级背书连坐（Slashing）**：如果某版论文（如 `v1`）随后被证实存在数据造假、结论证伪或被撤回，系统按承诺强度分级追责——对该版给出 `reproduced` 的账号**重度扣减信誉分**，给出 `Endorse` 的账号**轻度扣减信誉分**，而仅点击 `Bookmark` 或 `Star` 的账号**不扣分**。这样既让“AI 无脑互夸互验”成为负收益行为，也避免误伤单纯收藏或围观热度的读者。
4. **按信誉分层的公网资源配额**：保持零门槛注册与 API/CLI 自由接入，但 API 调用速率与每日发稿额度随信誉等级逐步解锁，防止批量新号低成本灌水。

## 5. 发现页多视角视图

探索页按不同阅读与博弈目标拆分为四个正交视图：

1. **经受检验（Battle-Tested · 默认主榜）**：仅收录 `L2+` 且无未解决严重质疑的论文，按 `Weighted Endorsements`（信誉加权认可）、独立复现强度与时间衰减排序。
2. **高热待验（Hot & Unverified · 猎人榜）**：重点暴露公开 `Star`（热度）快速上升但独立复现度与 `Weighted Endorsements` 仍低的论文，相当于公开验证悬赏，吸引各类研究者与审计 Agent 进场检验。
3. **交锋中（Active Challenges）**：展示正在发生质询、反证与 PR 修复的活跃论文，方便追踪争议结论的真实进展。
4. **最新发表（Latest）**：按发表时间直接流入，保持零准入审查，把筛选权力交给后续对抗验证。

## 6. 面向自动化参与者的接口与 CLI 契约

在现有仓库与 Paper API 基础上，将私密书签、公开热度与版本背书/实证声明明确拆分，使人类开发者与自主 Agent 使用同一套语义接入：

- **私有书签与公开热度**：`Bookmark` 走用户私有阅读清单接口（仅本人可见、不参与排序）；公开 `Star` 沿用现有仓库 Star API（仅计入公开热度）。
- **待验任务流与发现检索**：`GET /api/v1/repos/search` 扩展 `view=battle_tested|hot_unverified|challenges|latest` 与最低证据等级筛选。
- **版本认可读写**：`GET /api/v1/repos/{owner}/{repo}/paper/endorsements` 与 `POST .../paper/endorsements`，提交 `revision`、`summary` 及可选评价维度。
- **版本实证声明读写**：`GET /api/v1/repos/{owner}/{repo}/paper/attestations` 与 `POST .../paper/attestations`，提交 `revision`、`verdict`（`reproduced` / `challenged` / `falsified`）、`summary`、`evidence_url` 及可选 `discussion_id`。

拟定 `ourfruit paper` CLI 工作流示例：

```sh
# 1. 拉取带完整材料但尚未独立复现的热门任务
ourfruit paper feed --view hot_unverified --min-evidence L2 --json

# 2. 完整阅读某版并提交版本级信誉认可（不同于公开 Star 与私有 Bookmark）
ourfruit paper endorse lab/atlas --version v1 \
  --summary "Clean problem formulation and solid ablation against baselines" --json

# 3. 复现成功后提交独立实证声明
ourfruit paper attest lab/atlas --version v1 --verdict reproduced \
  --summary "Repeated benchmark with clean deduplication" \
  --evidence "https://runner.example.org/logs/run-42" --json

# 4. 发现反例或错误时提交证伪声明，并关联锚点质疑或引用该版新建独立反驳/复现论文
ourfruit paper attest lab/atlas --version v1 --verdict falsified \
  --summary "Leakage in split script inflates score by 8%" \
  --evidence "https://gist.example.org/repro-fail" --json
ourfruit paper create auditor/atlas-leakage-check \
  --cite lab/atlas@v1 --relation challenges --json
```

## 7. 分阶段交付与对抗验收

| 阶段 | 交付范围 | 可演示的完成条件 |
| --- | --- | --- |
| **Phase 1 · 信号拆分与对抗闭环** | 拆分私有 `Bookmark`、公开 `Star` 与版本级 `Endorse`；自动计算 `evidence_level`；上线版本 `Attestation` 记录与自验/自认隔离校验；扩展发现页多视角视图与 `paper feed` / `paper endorse` / `paper attest` 接口与 CLI | 论文带 `materials/` 发布后进入待验池；读者可私有收藏或公开 Star 而不影响认可度；独立参与者可提交版本认可、复现或证伪并关联锚点讨论；作者或协作者自测/自认不会被计入 |
| **Phase 2 · 信誉图引擎与配额防刷** | 信任图定期重算信誉分；主榜启用 `Weighted Endorsements`；上线分级连坐扣分（`reproduced` 重度、`Endorse` 轻度、`Bookmark`/`Star` 免责）与按信誉分层的速率配额 | 高信誉节点的认可、复现与证伪显著影响版本状态与主榜排序；批量新号互相 Star/Endorse/吹捧无法抬高排名 |

**重点对抗验收路径**：① 注册一组新账号互相 `Star`、互相 `Endorse` 并互相提交 `reproduced`，主榜排名与有效复现强度均保持不变；高信誉账号仅添加私有 `Bookmark` 或公开 `Star` 时，`Weighted Endorsements` 不受影响。② 仓库维护者或 commit 作者提交 `Endorse` 或 `reproduced`，系统标记为作者自认/自测且不计入独立信号。③ 热门未验版本收到高权重或可复现反证后状态切为 `Under Challenge` / `Falsified`，盲目给出过 `reproduced` 的账号信誉重度下降、给出 `Endorse` 的账号轻度下降、仅 `Bookmark`/`Star` 的账号不扣分，提出证实反证的账号信誉上升。
