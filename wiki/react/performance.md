# React 性能优化

> 💡 **通用编码约定**见 [`_common/coding-conventions.md`](../../../_common/wiki/coding-conventions.md)。
> 本文只保留 **React 性能栈特有** 的约束。

## 硬约束

- **MUST** 路由级懒加载（`React.lazy` + `Suspense`）
- **MUST** 依赖数组完整（避免闭包陷阱）
- **MUST** 大列表用虚拟滚动
- **MUST** 生产构建开启 tree-shaking + 代码分割

## useMemo / useCallback 使用场景

| Hook | 适用场景 | 不适用 |
|---|---|---|
| `useMemo` | 重量级计算（>1ms）、稳定引用对象 | 简单计算、基本类型 |
| `useCallback` | 传给子组件的回调、effect 依赖 | 仅在本组件用的函数 |

```tsx
// 推荐 - 重量级计算
const sortedUsers = useMemo(() => {
  return [...users].sort((a, b) => a.name.localeCompare(b.name))
}, [users])

// 推荐 - 传给子组件 + effect 依赖
const handleSearch = useCallback((keyword: string) => {
  search(keyword)
}, [search])

useEffect(() => {
  handleSearch(keyword)
}, [keyword, handleSearch])

// 禁止 - 滥用（简单计算）
const value = useMemo(() => a + b, [a, b])
```

- **MUST** `useMemo` 仅用于：① 重量级计算 ② 稳定引用传给子组件 / effect
- **MUST** `useCallback` 仅用于稳定回调引用
- **禁止** 滥用 `useMemo` / `useCallback`（本身有开销）
- **MUST** ESLint `react-hooks/exhaustive-deps` 开启

## React.memo 组件缓存

```tsx
interface UserCardProps {
  user: User
  onEdit: (id: string) => void
}

export const UserCard = memo(({ user, onEdit }: UserCardProps) => {
  return (
    <div>
      <span>{user.name}</span>
      <button onClick={() => onEdit(user.id)}>编辑</button>
    </div>
  )
})
```

- **MUST** `memo` 用于：① 渲染开销大 ② 父组件频繁更新但 props 不变
- **MUST** `memo` 组件的 props 必须稳定引用（配合 `useMemo` / `useCallback`）
- **禁止** 默认所有组件 `memo`（增加比较开销）
- **SHOULD** `memo` + 自定义比较函数：`memo(Component, (prev, next) => prev.id === next.id)`

## React.lazy 代码分割

```tsx
const UserListPage = lazy(() => import('@/pages/users/UserListPage'))
const HeavyChart = lazy(() => import('@/components/HeavyChart'))

<Suspense fallback={<RouteLoading />}>
  <UserListPage />
</Suspense>
```

- **MUST** 页面级组件全部懒加载
- **MUST** 重组件（图表、富文本编辑器）懒加载
- **MUST** Suspense 提供合理 fallback（骨架屏 > spinner）

## 虚拟列表

| 库 | 场景 |
|---|---|
| `react-window` | 固定行高列表（推荐） |
| `react-virtuoso` | 动态行高、复杂场景 |
| `@tanstack/react-virtual` | 灵活定制 |

```tsx
import { FixedSizeList } from 'react-window'

const Row = ({ index, style }: { index: number; style: React.CSSProperties }) => (
  <div style={style}>{users[index].name}</div>
)

const UserList = () => (
  <FixedSizeList
    height={500}
    width="100%"
    itemCount={users.length}
    itemSize={50}
  >
    {Row}
  </FixedSizeList>
)
```

- **MUST** 数据量 > 100 行用虚拟滚动，**禁止** 全量渲染
- **MUST** 列表项 `key` 稳定唯一（**禁止** 用 index）
- **MUST** 分页接口默认 `size: 20`

## 请求防抖 / 节流

```tsx
import { useDebouncedCallback } from 'use-debounce'

const SearchInput = () => {
  const debouncedSearch = useDebouncedCallback((keyword: string) => {
    searchUsers(keyword)
  }, 300)

  return <input onChange={(e) => debouncedSearch(e.target.value)} />
}
```

- **MUST** 搜索输入防抖 300ms
- **MUST** 滚动 / resize 事件节流 100ms
- **MUST** 提交按钮 `disabled={isPending}` 防重复
- **MUST** 路由切换时取消进行中的请求（`AbortController`）

## 状态归一化

```ts
// 推荐 - 扁平化存储（用 id 索引）
interface UsersState {
  byId: Record<string, User>
  allIds: string[]
}

// 禁止 - 嵌套数组
interface UsersState {
  list: User[]
  selected: User[]  // ❌ 重复存储
}
```

- **MUST** 服务端数据归一化（用 TanStack Query 的扁平化或 RTK 的 `normalized` 模式）
- **MUST** 派生数据用 selector 计算，**禁止** 重复存储
- **MUST** 关联数据用 id 引用，**禁止** 嵌套整个对象

## 避免不必要 re-render

| 场景 | 方案 |
|---|---|
| 父组件频繁更新，子组件 props 不变 | `React.memo` |
| 内联对象 / 数组 prop | `useMemo` 稳定引用 |
| 内联函数 prop | `useCallback` 稳定引用 |
| 大列表项 | 虚拟滚动 + `memo` |
| Context 值变化频繁 | 拆分 Context 或用 selector |

```tsx
// 禁止 - 内联对象 / 函数导致 memo 失效
<UserCard
  user={user}
  style={{ color: 'red' }}  // ❌ 每次新引用
  onClick={() => handleClick()}  // ❌ 每次新引用
/>

// 推荐
const cardStyle = useMemo(() => ({ color: 'red' }), [])
const handleClick = useCallback(() => { /* ... */ }, [])
<UserCard user={user} style={cardStyle} onClick={handleClick} />
```

- **MUST** 传给 `memo` 组件的 props 稳定引用
- **MUST** Context value 用 `useMemo` 包裹
- **MUST** 列表项 `key` 稳定（**禁止** index 作为 key）
- **SHOULD** 用 React DevTools Profiler 定位 re-render

## 包体积分析

- **MUST** CI 集成 `rollup-plugin-visualizer` 生成体积报告
- **MUST** 单 chunk > 200KB 报警
- **MUST** 第三方库按需引入

```ts
// vite.config.ts
import { visualizer } from 'rollup-plugin-visualizer'

export default {
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          'react-vendor': ['react', 'react-dom', 'react-router-dom'],
          'tanstack': ['@tanstack/react-query'],
          'echarts': ['echarts'],
        },
      },
    },
  },
  plugins: [
    visualizer({ filename: 'dist/stats.html', gzipSize: true }),
  ],
}
```

- **MUST** `react` / `react-dom` / `router` 分到 vendor chunk
- **MUST** 大库（echarts、monaco）单独分包
- **MUST** `lodash` 用 `lodash-es` 按需引入：`import debounce from 'lodash-es/debounce'`

## 禁止事项

| 禁止 | 应当 |
|---|---|
| 全量渲染大列表 | 虚拟滚动 |
| 内联对象 / 函数作为 prop | `useMemo` / `useCallback` |
| `index` 作为列表 key | 稳定唯一 id |
| 滥用 `useMemo` / `useCallback` | 仅在必要场景 |
| 默认 `React.memo` 所有组件 | 仅渲染开销大或频繁更新父组件 |
| `window.location` 跳转 | `useNavigate()` |
