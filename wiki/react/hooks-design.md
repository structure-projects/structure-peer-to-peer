# Hooks 设计规范

> 💡 **通用编码约定**见 [`_common/coding-conventions.md`](../../../_common/wiki/coding-conventions.md)。
> 本文只保留 **React Hooks 栈特有** 的约束。

## 硬约束

- **MUST** 自定义 Hook 命名 `useXxx`（`useUsers`、`useUserForm`）
- **MUST** Hook 必须在组件顶层调用（**禁止** 条件 / 循环 / 嵌套函数内调用）
- **MUST** `useEffect` 依赖数组完整
- **MUST** 副作用清理 cleanup

## Hook 命名

| 类型 | 命名 | 示例 |
|---|---|---|
| 数据获取 | `useXxx` + 资源 | `useUsers`、`useUser(id)` |
| 表单 | `useXxxForm` | `useUserForm` |
| 状态封装 | `useXxxState` | `useToggleState` |
| 副作用 | `useXxxEffect` | `useDebounceEffect` |
| 工具 | `useXxx` | `useLocalStorage` |

- **MUST** 文件名与 Hook 同名 camelCase：`useUsers.ts`
- **MUST** 单文件单 Hook 导出（紧密相关可同文件）

## Hook 返回值规范

```ts
// 推荐：对象返回（可扩展、字段顺序无关）
export function useUsers(params: UserQuery) {
  const { data, isLoading, error } = useQuery({ ... })
  return { users: data?.list ?? [], total: data?.total ?? 0, isLoading, error }
}

// 简单 Hook 可用元组（语义明确时）
export function useToggle(initial = false) {
  const [open, setOpen] = useState(initial)
  const toggle = useCallback(() => setOpen((v) => !v), [])
  return [open, toggle] as const
}
```

- **MUST** 返回值显式类型化（**禁止** `any`）
- **MUST** 元组返回用 `as const` 标注
- **SHOULD** 多字段返回用对象，便于扩展
- **MUST** 返回稳定引用的函数用 `useCallback`

## 依赖数组

```tsx
// 推荐 - 依赖完整
useEffect(() => {
  fetchUser(id)
}, [id])

// 禁止 - 依赖不完整（遗漏 id）
useEffect(() => {
  fetchUser(id)
}, [])

// 推荐 - 用 useCallback 稳定函数引用
const handleSearch = useCallback((keyword: string) => {
  search(keyword)
}, [search])

useEffect(() => {
  handleSearch(keyword)
}, [keyword, handleSearch])
```

- **MUST** `useEffect` / `useMemo` / `useCallback` 依赖数组完整
- **MUST** ESLint `react-hooks/exhaustive-deps` 规则开启为 `error`
- **MUST** 依赖函数用 `useCallback` 包裹，避免每次渲染重建
- **MUST** 依赖对象用 `useMemo` 包裹

## 清理函数

```tsx
// 定时器清理
useEffect(() => {
  const timer = setInterval(tick, 1000)
  return () => clearInterval(timer)
}, [])

// 事件监听清理
useEffect(() => {
  const handler = (e: KeyboardEvent) => { /* ... */ }
  window.addEventListener('keydown', handler)
  return () => window.removeEventListener('keydown', handler)
}, [])

// AbortController 取消请求
useEffect(() => {
  const controller = new AbortController()
  fetchData(id, { signal: controller.signal })
  return () => controller.abort()
}, [id])
```

- **MUST** `setInterval` / `setTimeout` / 事件监听 / 订阅必须有 cleanup
- **MUST** 异步请求用 `AbortController` 取消
- **MUST** 组件卸载后 **禁止** 调用 `setState`（用 `isMounted` flag 或 AbortController）

## Hook 组合

```ts
// hooks/useUserForm.ts
export function useUserForm(userId?: number) {
  const { data: user } = useUser(userId)              // 组合其他 Hook
  const { mutateAsync: save, isPending } = useSaveUser()
  const form = useForm<UserFormDTO>({ defaultValues: user })

  const submit = async () => {
    const values = await form.validate()
    await save(values)
  }

  return { form, submit, isPending }
}
```

- **MUST** Hook 内可调用其他 Hook（组合优于继承）
- **MUST** 组合 Hook 仍遵守顶层调用规则
- **SHOULD** 单一职责，一个 Hook 只做一件事

## 禁止条件调用 Hook

```tsx
// 禁止 - 条件调用 Hook
function Component({ enabled }) {
  if (enabled) {
    const data = useUsers() // ❌
  }
}

// 推荐 - Hook 内部条件
function Component({ enabled }) {
  const { data } = useUsers(enabled ? { page: 1 } : skipToken)
}

// 推荐 - 提前 return 放 Hook 之后
function Component({ id }) {
  const { data } = useUser(id)
  if (!id) return <Empty />
  return <Detail user={data} />
}
```

- **MUST** 所有 Hook 在组件函数体最顶层调用
- **禁止** 在 `if` / `for` / `&&` / 回调内调用 Hook
- **MUST** 条件查询用 TanStack Query 的 `enabled` 或 `skipToken`

## Hook 测试

```ts
// hooks/__tests__/useUsers.test.ts
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useUsers } from '../useUsers'

test('useUsers 返回用户列表', async () => {
  const wrapper = ({ children }) => (
    <QueryClientProvider client={new QueryClient()}>
      {children}
    </QueryClientProvider>
  )

  const { result } = renderHook(() => useUsers({ page: 1 }), { wrapper })

  await waitFor(() => expect(result.current.users).toHaveLength(10))
  expect(result.current.isLoading).toBe(false)
})
```

- **MUST** Hook 测试用 `@testing-library/react` 的 `renderHook`
- **MUST** 依赖 Provider 的 Hook 用 `wrapper` 注入
- **MUST** 异步 Hook 用 `waitFor` / `act`
- **SHOULD** 覆盖：正常 / loading / error / 重新渲染 四种场景

## 常用 Hook 模式

| 场景 | 模式 |
|---|---|
| 表单 | `react-hook-form` 的 `useForm` |
| 防抖 | `useDebounce(value, 300)` |
| 节流 | `useThrottle(callback, 100)` |
| 本地存储 | `useLocalStorage(key, initial)` |
| 媒体查询 | `useMediaQuery('(min-width: 768px)')` |
| 上一次值 | `usePrevious(value)` |

- **MUST** 优先复用 `@vueuse/react` 等成熟库，**禁止** 重复造轮子
- **MUST** 自定义 Hook 复用三次以上才抽离
