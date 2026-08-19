---
name: react-new-page
description: |
  当用户要求"新建页面/新增页面/写页面"时触发（react 栈）。
  按 React Router v6 规范创建页面组件 + 路由配置。
  MUST 含懒加载 + Error Boundary。

triggers:
  - 新建页面
  - 新增页面
  - 写页面
  - new page
  - add page
  - React 页面

role: developer
phase: support
delegates-to: coding


allowed-tools: Bash, Read, Write, Edit

related-rules:
  - react-core
  - react-routing
  - common-core
  - common-project-stack-detection

reads-before-action:
  - wiki/react/developer.md
  - wiki/react/routing.md
  - wiki/_common/naming.md

stack-constraints:
  react:
    router: "React Router v6 (createBrowserRouter)"
    lazy-loading: "MUST React.lazy + Suspense"
    error-boundary: "MUST Error Boundary"
    forbidden:
      - "Class Component 页面"
      - "默认导出滥用"

produces:
  - "{X}Page.tsx"
  - 路由配置更新

requires:
  - skill: coding
    condition: 变更提案存在
    error: 无变更提案，MUST 先调用 requirement-analysis

mode: auto

category: coding
stack: react
priority: high
---

# react 新建页面

> 按 React Router v6 规范创建页面。**MUST 含懒加载 + Error Boundary + 路由配置**。

## 执行步骤

### 第 1 步：确认页面位置

```
src/
├── pages/{module}/
│   ├── {X}Page.tsx              # 页面组件
│   ├── components/              # 页面级子组件
│   └── hooks/                   # 页面级 hooks
├── api/{module}.ts              # API 定义
└── router/modules/{module}.tsx  # 路由配置
```

### 第 2 步：生成页面骨架

```tsx
import { FC, useEffect, useState } from 'react'
import { use{X} } from './hooks/use{X}'
import type { {X}Query, {X}VO } from './types'

/**
 * {X}Page - {页面标题}
 */
const {X}Page: FC = () => {
  const { data, loading, refresh } = use{X}()
  const [query, setQuery] = useState<{X}Query>({})

  useEffect(() => {
    refresh()
  }, [refresh])

  return (
    <div className="{x}-page p-4">
      <h1 className="text-xl font-bold mb-4">{页面标题}</h1>
      {/* 页面内容，MUST 用 Tailwind CSS */}
    </div>
  )
}

export default {X}Page
```

> 页面组件允许默认导出（用于 React.lazy 懒加载）。

### 第 3 步：配置路由（React Router v6）

`src/router/modules/{module}.tsx`：

```tsx
import { createBrowserRouter, lazy } from 'react-router-dom'
import { Suspense } from 'react'
import { ErrorBoundary } from '@/components/ErrorBoundary'

// MUST React.lazy 懒加载
const {X}Page = lazy(() => import('@/pages/{module}/{X}Page'))

export const {module}Routes = [
  {
    path: '/{module}',
    element: (
      // MUST Suspense + Error Boundary
      <Suspense fallback={<div>Loading...</div>}>
        <ErrorBoundary>
          <{X}Page />
        </ErrorBoundary>
      </Suspense>
    )
  }
]
```

### 第 4 步：懒加载配置（MUST React.lazy + Suspense）

```tsx
import { lazy, Suspense } from 'react'

// MUST React.lazy 动态导入
const {X}Page = lazy(() => import('@/pages/{module}/{X}Page'))

// MUST Suspense 包裹，提供 fallback
function App() {
  return (
    <Suspense fallback={<PageLoading />}>
      <{X}Page />
    </Suspense>
  )
}
```

### 第 5 步：Error Boundary（MUST）

```tsx
import { Component, ErrorInfo, ReactNode } from 'react'

interface Props {
  children: ReactNode
  fallback?: ReactNode
}

interface State {
  hasError: boolean
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false }

  static getDerivedStateFromError(): State {
    return { hasError: true }
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo) {
    console.error('Page Error:', error, errorInfo)
  }

  render() {
    if (this.state.hasError) {
      return this.props.fallback ?? <div>页面加载失败</div>
    }
    return this.props.children
  }
}
```

### 第 6 步：关键约束

| 约束 | 说明 |
|---|---|
| **路由** | MUST React Router v6 `createBrowserRouter` |
| **懒加载** | MUST `React.lazy` + `Suspense` |
| **错误边界** | MUST `ErrorBoundary` 包裹页面 |
| **页面导出** | 页面组件允许默认导出（用于 lazy） |
| **样式** | MUST Tailwind CSS / CSS Modules |
| **TS** | MUST `tsx` + TypeScript strict |

## 产出物

- {X}Page.tsx
- {module}.tsx（路由配置）

## 下一步

完成本技能后 MUST 按以下顺序继续：

1. **如还需配套组件** → 调用对应栈级 `new-*` 技能
2. **本层组件完成** → 调用 `testing` 写测试
3. **全部代码完成** → 调用 `expert-review` 评审
4. **评审通过** → 调用 `ci-gate` 提交
5. **多人协作** → 调用 `ci-pipeline` 提 PR

**推荐下一技能**：`testing`

## 关联

- 前置：`coding`
- 相关：`react-new-component` / `react-new-hook`
- Wiki：`wiki/react/developer.md` `wiki/react/routing.md`
