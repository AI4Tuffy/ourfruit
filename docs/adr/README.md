# 架构决策记录（ADR）

本目录记录 ourfruit 演进过程中不可轻易逆转的架构、技术栈与仓库边界决策。

## 状态约定

- `提议中`：待讨论或待验证的方案。
- `已采纳`：已确认并正在代码库中执行的决策。
- `已废弃`：因前提变化而不再适用的历史决策。
- `已替代`：已被更新编号的 ADR 取代（需注明替代 ADR 链接）。

## 已有记录

- [ADR 0001：仓库裁剪、构件隔离与 paper 领域收口](0001-repository-simplification-and-paper-domain.md) — `已采纳`
- [ADR 0002：极限瘦身与核心能力边界](0002-aggressive-slimming-and-core-boundaries.md) — `已采纳`

新建决策请从 [ADR 模板](template.md) 开始，完成后运行 `make docs-index`。
