---
name: react-new-hook
description: |
  当用户要求"新建 Hook/新增 Hook/写自定义 Hook"时触发（react 栈）。
  按 React 规范创建自定义 Hook（useXxx 命名 + TypeScript 类型）。

triggers:
  - 新建 Hook
  - 新增 Hook
  - 写 Hook
  - 自定义 Hook
  - new hook
  - add hook

role: developer
phase: support
delegates-to: coding


allowed-tools: Bash, Read, Write, Edit

related-rules:
  - react-core
  - common-core
  - common-project-stack-detection

reads-before-action:
  - wiki/react/developer.md
  - wiki/_common/naming.md

stack-constraints:
  react:
    naming: "useXxx"
    return-type: "MUST typed return value"
    deps-array: "MUST 完整依赖数组"
    cleanup: "MUST 处理 cleanup（如 useEffect）"
    forbidden:
      - "在条件中调用 Hook"
      - "在循环中调用 Hook"
      - "嵌套 Hook"

produces:
  - "use{X}.ts"

requires:
  - skill: coding
    condition: 变更提案存在
    error: 无变更提案，MUST 先调用 requirement-analysis

mode: auto

category: coding
stack: react
priority: high
---

# react 新建 Hook

> 按 React 规范创建自定义 Hook。**MUST `useXxx` 命名，MUST 完整 TS 类型，MUST 完整依赖数组**。

## 执行步骤

### 第 1 步：确认 Hook 位置

- 全局 Hook：`src/hooks/use{X}.ts`
- 模块 Hook：`src/pages/{module}/hooks/use{X}.ts`

### 第 2 步：生成 Hook 骨架

```typescript
import { useState, useEffect, useCallback, useRef } from 'react'

/**
 * use{X} - 一句话说明
 *
 * @example
 * const { data, loading, refresh } = use{X}()
 */
export function use{X}(options?: {X}Options) {
  const [data, setData] = useState<{X}Data | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<Error | null>(null)
  const isMounted = useRef(true)

  const refresh = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      // 逻辑
    } catch (e) {
      setError(e as Error)
    } finally {
      if (isMounted.current) {
        setLoading(false)
      }
    }
  }, [])

  useEffect(() => {
    isMounted.current = true
    refresh()
    return () => {
      // MUST 处理 cleanup
      isMounted.current = false
    }
  }, [refresh])

  // MUST typed return value
  return { data, loading, error, refresh }
}

// 类型定义
export interface {X}Options {
  // ...
}

export interface {X}Data {
  // ...
}
```

### 第 3 步：关键约束

| 约束 | 说明 |
|---|---|
| **命名** | MUST `useXxx`（PascalCase 后缀） |
| **返回值** | MUST 明确 TS 类型，推荐返回对象 |
| **依赖数组** | MUST 完整依赖数组（启用 eslint-plugin-react-hooks） |
| **cleanup** | MUST 处理副作用清理（如 useEffect return） |
| **调用位置** | MUST 在组件 / Hook 顶层调用，禁止条件 / 循环 / 嵌套 |
| **TS** | MUST `.ts` + TypeScript strict |

### 第 4 步：使用示例

```tsx
import { use{X} } from '@/hooks/use{X}'

const MyComponent = () => {
  const { data, loading, error, refresh } = use{X}()

  if (loading) return <div>Loading...</div>
  if (error) return <div>Error: {error.message}</div>

  return (
    <div>
      <button onClick={refresh}>刷新</button>
      <pre>{JSON.stringify(data, null, 2)}</pre>
    </div>
  )
}
```

## 产出物

- use{X}.ts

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
- 相关：`react-new-component` / `react-new-page`
- Wiki：`wiki/react/developer.md`
