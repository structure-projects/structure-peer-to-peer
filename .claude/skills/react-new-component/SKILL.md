---
name: react-new-component
description: |
  当用户要求"新建组件/新增组件/写 React 组件"时触发（react 栈）。
  按 React 规范创建函数式组件 + TypeScript。
  MUST 用函数式组件 + Hooks。

triggers:
  - 新建组件
  - 新增组件
  - 写组件
  - new component
  - add component
  - React 组件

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
  - wiki/react/components.md
  - wiki/_common/naming.md

stack-constraints:
  react:
    component-type: "Functional Component (FC)"
    script-style: "tsx + TypeScript strict"
    import-style: "命名导出优先"
    ui-library: "Tailwind CSS / CSS Modules"
    forbidden:
      - "Class Component"
      - "Options API 概念"
      - "默认导出（除非页面组件）"
      - "内联 style={{}}"

produces:
  - "{X}Component.tsx"
  - 对应类型定义（如需要）

requires:
  - skill: coding
    condition: 变更提案存在
    error: 无变更提案，MUST 先调用 requirement-analysis

mode: auto

category: coding
stack: react
priority: high
---

# react 新建组件

> 按 React + TypeScript + 函数式组件规范创建组件。**MUST 用 FC + Hooks，MUST 用 Tailwind CSS / CSS Modules**。

## 执行步骤

### 第 1 步：确认组件位置

- 通用组件：`src/components/{X}Component.tsx`
- 业务组件：`src/pages/{module}/components/{X}Component.tsx`

### 第 2 步：生成组件骨架

```tsx
import { FC, useState } from 'react'
import type { {X}Props } from './types'

/**
 * {X}Component - 一句话说明
 */
export const {X}Component: FC<{X}Props> = (props) => {
  const { title, value, onChange } = props
  const [internalValue, setInternalValue] = useState(value)

  const handleChange = (val: string) => {
    setInternalValue(val)
    onChange?.(val)
  }

  return (
    <div className="{x}-component flex flex-col gap-2">
      <span className="text-sm font-medium">{title}</span>
      {/* 组件内容，MUST 用 Tailwind CSS 类名 */}
      <input
        className="px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
        value={internalValue}
        onChange={(e) => handleChange(e.target.value)}
      />
    </div>
  )
}
```

### 第 3 步：关键约束

| 约束 | 说明 |
|---|---|
| **组件类型** | MUST 函数式组件（FC），禁止 Class Component |
| **Props** | MUST 用 `interface` 定义，完整 TS 类型 |
| **导出** | MUST 命名导出（`export const`）；仅页面组件可默认导出 |
| **样式** | MUST Tailwind CSS / CSS Modules；禁止内联 `style={{}}` |
| **TS** | MUST `tsx` + TypeScript strict 模式 |
| **Hooks** | MUST 在组件顶层调用，禁止条件 / 循环中调用 |

### 第 4 步：类型定义（如复杂）

新建 `types.ts`：

```typescript
export interface {X}Props {
  title?: string
  value?: string
  onChange?: (value: string) => void
  // ...
}
```

## 产出物

- {X}Component.tsx
- types.ts（可选）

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
- 相关：`react-new-hook` / `react-new-page`
- Wiki：`wiki/react/components.md`
