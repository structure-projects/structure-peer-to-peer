# 状态管理规范

> 💡 **通用编码约定**见 [`_common/coding-conventions.md`](../../../_common/wiki/coding-conventions.md)。
> 本文只保留 **React 状态栈特有** 的约束。

## 硬约束

- **MUST** 状态分层：服务端 → TanStack Query；客户端全局 → Zustand / Redux Toolkit；局部 → useState / useReducer
- **MUST** 状态不可变（**禁止** 直接修改 state 对象）
- **MUST** 选择器精准订阅，避免无关 re-render

## 状态分层

| 层级 | 场景 | 方案 |
|---|---|---|
| 服务端状态 | API 数据、缓存、loading | TanStack Query |
| 客户端全局 | 认证、主题、用户偏好 | Zustand / RTK |
| 客户端共享 | 跨组件但不全局 | Context + useReducer |
| 局部状态 | 表单、UI 开关 | useState / useReducer |

- **MUST** 服务端数据走 TanStack Query，**禁止** 手动存 store + fetch
- **MUST** 跨页面共享的客户端状态走 Zustand / RTK
- **MUST** 仅组件内部用的状态用 `useState`

## Zustand 用法

```ts
// stores/authStore.ts
import { create } from 'zustand'
import { persist } from 'zustand/middleware'

interface AuthState {
  token: string | null
  user: User | null
  login: (token: string, user: User) => void
  logout: () => void
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      user: null,
      login: (token, user) => set({ token, user }),
      logout: () => set({ token: null, user: null }),
    }),
    {
      name: 'auth-storage',
      partialize: (state) => ({ token: state.token }), // 仅持久化 token
    }
  )
)
```

- **MUST** Store 类型用 `interface` 声明
- **MUST** 选择器精准订阅：`const token = useAuthStore((s) => s.token)`
- **禁止** 整体订阅：`const store = useAuthStore()`（导致无关更新 re-render）
- **MUST** 持久化用 `partialize` 显式声明字段，**禁止** 全量持久化

```tsx
// 精准订阅
const token = useAuthStore((s) => s.token)
const login = useAuthStore((s) => s.login)

// 多字段订阅用 shallow
import { useShallow } from 'zustand/react/shallow'
const { user, token } = useAuthStore(useShallow((s) => ({ user: s.user, token: s.token })))
```

## Redux Toolkit 用法

```ts
// stores/userSlice.ts
import { createSlice, type PayloadAction } from '@reduxjs/toolkit'
import type { User } from '@/types/user'

interface UserState {
  currentUser: User | null
  permissions: string[]
}

const initialState: UserState = {
  currentUser: null,
  permissions: [],
}

const userSlice = createSlice({
  name: 'user',
  initialState,
  reducers: {
    setUser(state, action: PayloadAction<User>) {
      state.currentUser = action.payload // Immer 不可变
    },
    setPermissions(state, action: PayloadAction<string[]>) {
      state.permissions = action.payload
    },
    clearUser(state) {
      state.currentUser = null
      state.permissions = []
    },
  },
})

export const { setUser, setPermissions, clearUser } = userSlice.actions
export default userSlice.reducer
```

```ts
// stores/store.ts
import { configureStore } from '@reduxjs/toolkit'
import userReducer from './userSlice'

export const store = configureStore({
  reducer: { user: userReducer },
  middleware: (getDefault) => getDefault(),
})

export type RootState = ReturnType<typeof store.getState>
export type AppDispatch = typeof store.dispatch
```

- **MUST** 用 RTK 的 `createSlice`（Immer 自动不可变）
- **MUST** `useAppSelector` 精准选择：`const user = useAppSelector((s) => s.user.currentUser)`
- **MUST** 派发用 typed `useAppDispatch`
- **禁止** 手动展开 `{ ...state }`（Immer 已处理）

## TanStack Query 用法

```ts
// hooks/useUsers.ts
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { fetchUsers, createUser } from '@/api/userApi'

export function useUsers(params: UserQuery) {
  return useQuery({
    queryKey: ['users', params],
    queryFn: () => fetchUsers(params),
    staleTime: 60_000,
  })
}

export function useCreateUser() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: createUser,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['users'] })
    },
  })
}
```

- **MUST** queryKey 含参数：`['users', params]`、`['user', id]`
- **MUST** 写操作 `onSuccess` 失效相关 query
- **MUST** Hook 命名 `useXxx`（`useUsers`、`useCreateUser`）
- **禁止** 在 query 函数内 `throw` 业务异常（交给拦截器）

## 缓存策略

| 数据特性 | staleTime | gcTime |
|---|---|---|
| 高频变化（列表） | 30s | 5min |
| 中频（详情） | 60s | 10min |
| 低频（字典） | Infinity | 30min |
| 实时（消息） | 0 | 5min |

- **MUST** 字典数据 `staleTime: Infinity` + 启动预取
- **MUST** 写后失效：`invalidateQueries({ queryKey: ['users'] })`
- **SHOULD** 乐观更新：`onMutate` 先更新缓存，`onError` 回滚

```ts
useMutation({
  mutationFn: updateUser,
  onMutate: async (newUser) => {
    await queryClient.cancelQueries({ queryKey: ['user', newUser.id] })
    const prev = queryClient.getQueryData(['user', newUser.id])
    queryClient.setQueryData(['user', newUser.id], newUser)
    return { prev }
  },
  onError: (_e, newUser, ctx) => {
    queryClient.setQueryData(['user', newUser.id], ctx?.prev)
  },
})
```

## 状态不可变性

- **MUST** `useState` 用新对象：`setList([...list, item])`，**禁止** `list.push(item)`
- **MUST** 深层更新用不可变方式或 Immer
- **MUST** 复杂状态用 `useReducer` 替代多个 `useState`
- **禁止** 直接修改 ref.current 影响渲染的值

## 选择器与性能

- **MUST** Zustand / RTK 选择器返回基本类型或稳定引用
- **MUST** 选择器返回新对象时用 `useShallow` / `createSelector`
- **禁止** 内联创建对象选择器导致每次渲染新引用

```tsx
// 禁止 - 每次渲染新对象
const { a, b } = useAuthStore((s) => ({ a: s.a, b: s.b }))

// 推荐
const a = useAuthStore((s) => s.a)
const b = useAuthStore((s) => s.b)
```
