# 前端开发规范

<!-- doc-summary: Vue 3 / Tailwind / 原生 TypeScript 模块规范、数据请求封装、DOM 操作与图标 -->

本文说明 ourfruit 前端的框架选型、样式、TypeScript 及模板协作规范。常规协作流程见 [贡献指南](../../CONTRIBUTING.zh-cn.md)，构建与测试见 [日常开发工作流](workflow.md) 和 [测试指南](testing.md)。

## 技术栈与目录

前端采用 [Vue 3](https://vuejs.org/)、原生 TypeScript 与 [Tailwind CSS](https://tailwindcss.com/)，页面由 Go HTML 模板渲染（样式中保留少量历史 `.ui.*` 语义类）。主要源码目录：

- `web_src/css/`：CSS 样式文件
- `web_src/js/`：JavaScript 与 TypeScript 源码
- `web_src/js/components/`：Vue 组件
- `web_src/js/features/`：页面加载时挂载的功能模块
- `templates/`：Go HTML 模板

## 前端依赖管理

前端依赖通过 [pnpm](https://pnpm.io/) 管理。约束与 [后端依赖规范](backend.md#go-依赖管理) 一致，对应文件为 `package.json` 与 `pnpm-lock.yaml`，且只能引入已公开发布的版本。

## 框架使用原则

避免在同一个局部混用多种 UI 框架，推荐组合方式：

- 纯 Vue 3
- 原生 JavaScript / TypeScript
- Go HTML 模板 + Tailwind 工具类

简单展示型或需要 SEO 的页面优先使用 Go 模板，复杂高交互组件使用 Vue 3。ourfruit 使用不带 JSX 的 Vue 3 以保持 HTML 与逻辑分离。

> [!NOTE]
> 在新代码中优先使用语义化 HTML（例如 `<button>`、`<dialog>`），并注意键盘导航与屏幕阅读器体验。

## 页面与组件约定

- 按功能拆分到独立文件或目录。
- HTML `id` 和自定义 CSS 类名使用 kebab-case，并包含 2–3 个功能关键词。
- 自定义类应带业务前缀，防止与框架短类名冲突。
- 位于 `.field` 容器内的 `input` 与 `label` 会自动建立关联，无特殊需求不必手写 `id` / `for`。
- 需要覆盖框架样式时请定义新的类名，或在框架源码层统一修复，不要就地魔改框架原类名。
- 优先使用 `<button>` 等语义化标签，而不是给 `<div>` 绑定点击事件。
- 避免使用 `!important`；如因选择器优先级确实无法避免，必须注释说明原因。
- 自定义 DOM 事件名统一以 `ce-` 为前缀。

## CSS 规范

优先使用带 `tw-` 前缀的 Tailwind 工具类，以及 `flex-*` 布局辅助类（避免在子元素上逐个手写 `tw-ml-*` / `tw-mr-*`）。项目还内置了少量全局辅助类：`gt-`（通用辅助）与 `g-`（框架级辅助，见 `web_src/css/helpers.css`），仅在 Tailwind 无法覆盖时使用。

在模板中尽量把 `class` 属性写成直观的单行整体：

```html
<div class="flex-text-inline {{if .IsFoo}}tw-hidden{{end}}"></div>
```

## TypeScript 规范

- 纯类型导入必须使用 `import type`。
- 当明确某个值必然存在时，优先使用非空断言 `!`，而不是滥用 `?.` 或 `??` 掩盖状态。
- 仅在函数内部真正使用 `await` 或返回 `Promise` 时才声明为 `async`。尽量避免使用异步事件监听函数；如确需使用，必须在第一个 `await` 之前调用 `e.preventDefault()`。

## 数据请求

统一使用 [`web_src/js/modules/fetch.ts`](../../web_src/js/modules/fetch.ts) 提供的 `GET`、`POST`、`PUT`、`PATCH`、`DELETE` 封装。

表单提交、按钮异步动作等场景优先使用 [`web_src/js/modules/fetch-action.ts`](../../web_src/js/modules/fetch-action.ts) 框架，以获得统一的加载态与错误提示。

## DOM 属性访问

因 `node.dataset` 会自动做驼峰命名转换，新代码请统一使用 `node.getAttribute(...)`。禁止直接将用户可控数据直接绑定到 DOM 属性上。

## 显示与隐藏元素

- 在 Vue 中使用 `v-if` 或 `v-show`（当元素内部包含非 Vue 管理的 DOM 时请用 `v-show`，避免重建导致状态丢失）。
- 在 Go 模板与原生 JS 中，使用 `.tw-hidden` 类配合 [`web_src/js/utils/dom.ts`](../../web_src/js/utils/dom.ts) 中的 `showElem()`、`hideElem()` 和 `toggleElem()`。

## SVG 图标

图标由 `make svg` 生成到 `public/assets/img/svg/`。Octicons 只保留源码中引用到的图标：模板、TS 与 Go 中出现的 `octicon-<name>`，以及值等于图标名的字符串字面量（用于 `printf "octicon-%s"` 等动态拼接）。使用新图标后运行 `make svg` 并提交生成结果。
