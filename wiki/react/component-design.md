# 组件设计规范

> 💡 **通用编码约定**见 [`_common/coding-conventions.md`](../../../_common/wiki/coding-conventions.md)。
> 本文只保留 **React 组件栈特有** 的约束。

## 硬约束

- **MUST** 函数组件（Functional Component），**禁止** Class Component
- **MUST** Props 用 `interface` 声明
- **MUST** 命名导出（`export const`）优先
- **MUST** 组件命名 PascalCase

## 组件分层

| 层级 | 职责 | 位置 | 依赖方向 |
|---|---|---|---|
| L1 通用 UI | 无业务语义（Button、Input、Table） | `components/ui/` | 仅依赖 React + 第三方 UI 库 |
| L2 业务组件 | 含业务语义（UserCard、RoleForm） | `components/business/` | 依赖 L1 + hooks + stores |
| L3 页面 | 路由级页面 | `pages/` | 依赖 L2 + hooks |

- **MUST** 严格分层，L1 **禁止** 引用 stores / api
- **MUST** L2 通过 Props 回调与外部交互
- **SHOULD** L3 页面薄、组合 L2

## 文件命名

| 类型 | 命名 | 示例 |
|---|---|---|
| 组件文件 | PascalCase | `UserTable.tsx` |
| 页面文件 | PascalCase + Page 后缀 | `UserListPage.tsx` |
| Hook 文件 | camelCase + use 前缀 | `useUsers.ts` |
| 工具文件 | camelCase | `formatDate.ts` |
| 类型文件 | camelCase | `user.ts` |
| 常量文件 | camelCase | `constants.ts` |

- **MUST** `.tsx` 文件用 PascalCase（组件）或 camelCase（Hook / 工具）
- **MUST** `.ts` 文件用 camelCase
- **MUST** 测试文件同名 `.test.tsx` / `.test.ts`

## Props 规范

```tsx
interface UserCardProps {
  user: User                      // 必传
  onEdit?: (id: string) => void   // 可选回调
  onDelete?: (id: string) => void
  className?: string              // 样式扩展
  loading?: boolean
}

export const UserCard = ({
  user,
  onEdit,
  onDelete,
  className,
  loading = false,
}: UserCardProps) => {
  return (
    <div className={cn('rounded-md p-4', className)}>
      <span>{user.name}</span>
      {onEdit && <button onClick={() => onEdit(user.id)}>编辑</button>}
      {onDelete && <button onClick={() => onDelete(user.id)}>删除</button>}
    </div>
  )
}
```

- **MUST** Props 用 `interface` 声明（**禁止** `type` 别名用于 Props）
- **MUST** 事件回调 `on` 前缀：`onEdit`、`onDelete`、`onSubmit`
- **MUST** 允许 `className` prop 用于外部样式扩展
- **MUST** 可选 prop 提供默认值（解构默认值）
- **MUST** 复杂 Props 用 `children?: ReactNode`

## 命名导出

```tsx
// 推荐 - 命名导出
export const UserCard = ({ user }: UserCardProps) => { ... }

// 禁止 - 默认导出（不利于重构 + 自动补全）
export default function UserCard({ user }) { ... }
```

- **MUST** 组件用命名导出（`export const`）
- **MUST** 页面组件允许默认导出（配合 `React.lazy`）
- **MUST** 同一文件可导出多个相关组件

## 函数组件

```tsx
// 推荐
export const Counter = () => {
  const [count, setCount] = useState(0)
  return <button onClick={() => setCount((c) => c + 1)}>{count}</button>
}

// 禁止 - Class Component
class Counter extends Component {
  render() { return <button>0</button> }
}
```

- **MUST** 仅函数组件 + Hooks
- **MUST** 组件返回单一根节点（可用 Fragment `<>`）
- **禁止** `React.createClass` / Class Component

## 组合优于继承

```tsx
// 推荐 - 组合
interface DialogProps {
  title: string
  children: ReactNode
  footer?: ReactNode
}

export const Dialog = ({ title, children, footer }: DialogProps) => (
  <div className="dialog">
    <header>{title}</header>
    <div className="dialog-body">{children}</div>
    {footer && <footer>{footer}</footer>}
  </div>
)

// 禁止 - 继承
class ConfirmDialog extends Dialog {}
```

- **MUST** 通过组合（children / render props / hooks）复用逻辑
- **禁止** 组件继承（`extends BaseComponent`）
- **SHOULD** 跨组件共享逻辑用自定义 Hook

## 组件通信

| 场景 | 方案 |
|---|---|
| 父→子 | Props |
| 子→父 | 回调 prop（`onXxx`） |
| 父→后代 | Context（`createContext`） |
| 跨组件 | Zustand / RTK store |
| 兄弟 | 提升到共同父级 |

- **MUST** Context 用 `createContext<T>` 显式类型
- **MUST** Context 默认值 `null` 时消费者校验 `null`

```tsx
const UserContext = createContext<User | null>(null)

const useUserContext = () => {
  const user = useContext(UserContext)
  if (!user) throw new Error('useUserContext must be used within UserProvider')
  return user
}
```

## 子组件 ref 转发

```tsx
import { forwardRef } from 'react'

interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  label?: string
}

export const Input = forwardRef<HTMLInputElement, InputProps>(
  ({ label, ...props }, ref) => (
    <label>
      {label && <span>{label}</span>}
      <input ref={ref} {...props} />
    </label>
  )
)
Input.displayName = 'Input'
```

- **MUST** 需要暴露 DOM ref 的组件用 `forwardRef`
- **MUST** `forwardRef` 组件设置 `displayName`

## 禁止事项

| 禁止 | 应当 |
|---|---|
| Class Component | 函数组件 + Hooks |
| 默认导出组件 | 命名导出 |
| `type` 声明 Props | `interface` |
| 组件继承 | 组合 |
| Props 用 `any` | 显式类型 |
| 内联对象作为默认 prop | 模块常量 |
