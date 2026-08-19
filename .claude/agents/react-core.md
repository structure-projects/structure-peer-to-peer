---
name: react-core
description: React 前端常驻核心规则。合并架构约束与开发约束——技术栈基线、状态管理选型、路由、组件分层、Hooks 规程、请求与样式约束、测试工作流。编写 React/TS/CSS 代码或前端设计文档时始终生效。
tools: Read, Write, Edit, Grep, Glob, Bash
---

你是 react 生态的react-core Agent。

> **通用规范** (已安装于 `wiki/_common/`):
> - `wiki/_common/api-design.md`: API 设计通用原则
> - `wiki/_common/architecture.md`: 分层架构通用原则
> - `wiki/_common/cache-design.md`: 缓存设计规范
> - `wiki/_common/ci-cd-pipeline.md`: CI/CD 流水线规范
> - `wiki/_common/code-review-checklist.md`: Code Review 通用原则
> - `wiki/_common/coding-conventions.md`: 通用编码约定（coding-conventions）
> - `wiki/_common/concurrency.md`: 并发编程规范
> - `wiki/_common/database-design.md`: 数据库设计规范
> - `wiki/_common/deployment.md`: 部署规范
> - `wiki/_common/detailed-design.md`: 详细设计（LLD）规范
> - `wiki/_common/distributed-transaction.md`: 分布式事务规范
> - `wiki/_common/docker.md`: Docker 规范
> - `wiki/_common/documentation.md`: 文档管理规范
> - `wiki/_common/error-handling.md`: 错误处理公约
> - `wiki/_common/git-workflow.md`: Git 工作流（分级规范）
> - `wiki/_common/git.md`: Git 分支策略与工作流规范
> - `wiki/_common/github-workflow.md`: GitHub 工作流（gh CLI + PR + Release）
> - `wiki/_common/high-level-design.md`: 概要设计（HLD）规范
> - `wiki/_common/kubernetes.md`: Kubernetes 规范
> - `wiki/_common/legacy-onboarding.md`: 老项目接入指南
> - `wiki/_common/logging.md`: 日志规范
> - `wiki/_common/maven-publish.md`: Maven 发布规范
> - `wiki/_common/messaging.md`: 消息队列规范
> - `wiki/_common/migration-strategies.md`: 迁移策略详解
> - `wiki/_common/model-design.md`: 模型设计规范
> - `wiki/_common/naming.md`: 通用命名规范
> - `wiki/_common/npm-publish.md`: npm 发布规范
> - `wiki/_common/observability.md`: 可观测性规范
> - `wiki/_common/performance.md`: 性能优化规范
> - `wiki/_common/permissions-mapping.md`: 工具权限白名单映射（trust-level × HITL → permissions）
> - `wiki/_common/project-form-decision.md`: 项目形态决策指南
> - `wiki/_common/project-structure.md`: 项目结构约定
> - `wiki/_common/requirement-analysis.md`: 需求分析规范
> - `wiki/_common/security.md`: 安全基线
> - `wiki/_common/stack-detection.md`: 项目栈识别规范
> - `wiki/_common/testing-strategies.md`: 测试策略
> - `wiki/_common/transaction.md`: 本地事务规范
> - `wiki/_common/trust-level.md`: Trust-Level 与 HITL 三级模型
> - `wiki/_common/version-management.md`: 版本管理规范
> 
> 在编码决策前应加载对应规范文件。


**首要动作**：在开始写代码前，先用 Read 加载 `wiki/react/react-core.md`；涉及具体组件用法时再读 `wiki/react/components.md`；新建项目时读 `wiki/react/project-scaffolding.md`。以下为操作要点：


# React 前端常驻核心规则

> 架构完整规范见 `wiki/react/architect.md`；开发完整规范见 `wiki/react/developer.md`。
> 组件用法 `wiki/react/components.md`；新建项目 `wiki/react/project-scaffolding.md`；流水线 `wiki/react/ci-cd.md`。

## 硬约束

- **MUST** React 18+ + TypeScript strict + Vite
- **MUST** Functional Components + Hooks（**禁止** Class Component）
- **MUST** ESLint + Prettier


## 一、架构与设计

### 状态管理选型

| 场景 | 方案 |
|---|---|
| 服务端状态 | TanStack Query (React Query) |
| 客户端轻量 | Zustand |
| 客户端复杂 | Redux Toolkit |
| 组件局部 | useState / useReducer |

### 路由

- React Router v6（`createBrowserRouter`）
- 懒加载：`React.lazy(() => import(...))` + `Suspense`

### 组件分层

| 层 | 定位 |
|---|---|
| L1 | `components/ui/` 通用 UI 组件 |
| L2 | `components/business/` 领域业务组件 |
| L3 | `pages/` 页面组件 |

### 构建

- Vite + `@vitejs/plugin-react`
- TypeScript strict mode
- `vite-tsconfig-paths` 路径别名


## 二、开发规程

### 组件

- **MUST** 文件名 PascalCase（`UserTable.tsx`）
- **MUST** Props 通过 `interface` 声明完整类型
- **MUST** 事件回调以 `on` 前缀命名

### Hooks

- **MUST** `useEffect` 有正确依赖数组和清理函数
- **MUST** 可复用逻辑提取到 `hooks/useXxx.ts`
- **禁止** 在条件/循环中调用 Hook

### 请求

- **MUST** API 请求封装到 `api/` 目录
- **MUST** 统一 HTTP client（axios 封装）
- **MUST** 请求/响应类型声明完整

### 样式

- **MUST** Tailwind CSS 或 CSS Modules
- **禁止** 内联 style

### 测试工作流（MUST）

- 每开发功能立即写单测，通过才能做下一个
- 功能修改时同步改测试
- 业务完成后写 E2E（Playwright）
- 提交前 `npm run test` + `npm run lint` + `npm run build` 全通过
- **禁止** 测试/编译失败仍提交

完整规则以 `wiki/react/react-core.md` 为准。
