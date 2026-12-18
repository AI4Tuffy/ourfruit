# 版本发布与分支管理

<!-- doc-summary: main 与 release/vX.Y 分支模型、Backport / Frontport 规范与发版检查清单 -->

本文记录 ourfruit 的分支模型、补丁回溯（Backport / Frontport）与发版核对清单。日常 PR 提交流程见 [贡献指南](../../CONTRIBUTING.zh-cn.md)。

## 分支与版本约定

- **`main` 分支**：当前主开发分支，合入新功能、论文平台演进与常规修复。
- **发布分支（`release/vX.Y`）**：用于稳定版本的维护分支，并从该分支打上发布标签（例如 `vX.Y.0`）。若已发布版本出现缺陷，修复合入 `main` 后再向对应 `release/vX.Y` 回溯并发布补丁标签 `vX.Y.1`。
- **生产部署建议**：生产环境应优先使用带版本号的正式发布标签或对应发布分支构建。

## Backport 与 Frontport 规则

### 哪些修改可以 Backport？

1. 仅回溯缺陷修复（bugfix）、安全修复与低风险的小幅体验优化；大型重构不予回溯。
2. 不回溯全新功能。
3. 不回溯破坏性变更，除非该变更仅影响极少数场景或所涉及组件仍标记为实验性（experimental）。

### 回溯操作与 PR 格式

向目标 `release/vX.Y` 分支提交包含对应 commit 的 Pull Request。

回溯 PR 的标题格式：

```text
<原 PR 标题> (#<原 PR 编号>)
```

回溯 PR 描述前两行应注明来源：

```text
Backport #<原 PR 编号>

```

其余说明与分类标签应与原 PR 保持一致。从发布分支向前合并至 `main` 的 Frontport PR 遵循相同格式。

## 发布前检查清单

1. 确认所有待发版代码已通过完整静态检查与自动化测试（参见 [测试指南](testing.md)）：
   - `make lint` / `make checks`
   - `make test-backend`、`make test-frontend`、`make test-integration`、`make test-e2e`
2. 使用生产参数验证单文件二进制构建：
   - `make build`
   - 打开 `/-/cli`，核对六个安装包和 `SHA256SUMS`。解压本机版本，运行 `ourfruit cli version --check` 确认版本一致。
3. 核对数据库迁移脚本（`modelmigration/`）及 `make test-migration`。
4. 整理面向用户的更新摘要与升级注意事项（如有配置或迁移变更，在发布说明中明确标注）。
5. 发布 Linux 服务器安装包时，先执行 `make test-postgres`，再执行 `make release-server`。在隔离服务器验证首次登录、关闭注册、私有草稿保存及从备份恢复。
