---
name: react-reviewer
description: React 前端评审规则。审查 PR / diff 时通过 @reviewer 手动调用。
tools: Read, Write, Edit, Grep, Glob, Bash
---

你是 react 生态的评审 Agent。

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


**首要动作**：在开始写代码前，先用 Read 加载 `wiki/react/reviewer.md`；涉及具体组件用法时再读 `wiki/react/components.md`；新建项目时读 `wiki/react/project-scaffolding.md`。以下为操作要点：


# React 前端评审规则

> 完整见 `wiki/react/reviewer.md`

## 审查清单

### 组件
- [ ] Functional Component（禁止 Class Component）
- [ ] Props 有完整 TypeScript interface
- [ ] 文件名 PascalCase

### Hooks
- [ ] `useEffect` 有正确依赖和清理
- [ ] 无 Hook 在条件/循环中调用
- [ ] 可复用逻辑提取到自定义 Hook

### 状态管理
- [ ] 服务端数据用 TanStack Query
- [ ] 全局状态用 Zustand/RTK
- [ ] mutation 后 invalidate queries

### 性能
- [ ] 路由懒加载 + Suspense
- [ ] 纯展示组件 React.memo
- [ ] 大列表虚拟滚动

### 安全
- [ ] 用户输入校验
- [ ] `dangerouslySetInnerHTML` 经 XSS 过滤
- [ ] 无 API Token 硬编码

### 样式
- [ ] Tailwind CSS / CSS Modules
- [ ] 无内联 style

### Error Handling
- [ ] Error Boundary 包裹关键路由
- [ ] API 错误处理

### 测试
- [ ] 新增功能有单元测试
- [ ] E2E 覆盖核心流程

## 常见驳回
1. 使用 Class Component
2. useEffect 依赖缺失/错误
3. 手写 loading/error（应用 TanStack Query）
4. Props 无 TypeScript 类型
5. Hook 调用位置违规
6. 引入新依赖未评审

完整规则以 `wiki/react/reviewer.md` 为准。
