# 路由设计规范

> 💡 **通用编码约定**见 [`_common/coding-conventions.md`](../../../_common/wiki/coding-conventions.md)。
> 本文只保留 **React Router v6 栈特有** 的约束。

## 硬约束

- **MUST** 使用 React Router v6（`createBrowserRouter`）
- **MUST** 路由级组件懒加载（`React.lazy` + `Suspense`）
- **MUST** Error Boundary 包裹路由
- **MUST** 嵌套路由用 `Outlet`

## 路由结构

```tsx
// router/index.tsx
import { createBrowserRouter, type RouteObject } from 'react-router-dom'
import { lazy, Suspense } from 'react'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { RouteLoading } from '@/components/ui/RouteLoading'
import { MainLayout } from '@/layouts/MainLayout'

const DashboardPage = lazy(() => import('@/pages/DashboardPage'))
const UserListPage = lazy(() => import('@/pages/users/UserListPage'))
const UserDetailPage = lazy(() => import('@/pages/users/UserDetailPage'))
const LoginPage = lazy(() => import('@/pages/auth/LoginPage'))
const NotFoundPage = lazy(() => import('@/pages/NotFoundPage'))

const withSuspense = (element: React.ReactNode) => (
  <ErrorBoundary>
    <Suspense fallback={<RouteLoading />}>{element}</Suspense>
  </ErrorBoundary>
)

const routes: RouteObject[] = [
  {
    path: '/login',
    element: withSuspense(<LoginPage />),
  },
  {
    path: '/',
    element: <MainLayout />,
    errorElement: <ErrorBoundary />,
    children: [
      { index: true, element: withSuspense(<DashboardPage />) },
      {
        path: 'users',
        children: [
          { index: true, element: withSuspense(<UserListPage />) },
          { path: ':id', element: withSuspense(<UserDetailPage />) },
        ],
      },
    ],
  },
  {
    path: '*',
    element: withSuspense(<NotFoundPage />),
  },
]

export const router = createBrowserRouter(routes)
```

## 懒加载

```tsx
const UserListPage = lazy(() => import('@/pages/users/UserListPage'))

// 使用
<Suspense fallback={<RouteLoading />}>
  <UserListPage />
</Suspense>
```

- **MUST** 所有页面级组件用 `React.lazy` 动态导入
- **MUST** `lazy` 组件必须包在 `<Suspense>` 内
- **MUST** Suspense fallback 提供加载骨架屏
- **SHOULD** 同模块路由分组打包

## Error Boundary

```tsx
// components/ErrorBoundary.tsx
import { Component, type ReactNode, type ErrorInfo } from 'react'

interface Props { children: ReactNode }
interface State { hasError: boolean; error?: Error }

export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Route error:', error, info)
    // 上报到监控
  }

  render() {
    if (this.state.hasError) {
      return <ErrorFallback error={this.state.error} onReset={() => this.setState({ hasError: false })} />
    }
    return this.props.children
  }
}
```

- **MUST** 每个路由用 Error Boundary 包裹（捕获渲染异常）
- **MUST** Error Boundary 是唯一允许的 Class Component
- **MUST** 路由级 `errorElement` 兜底
- **MUST** 错误上报到监控（Sentry / 自建）

## 嵌套路由与 Outlet

```tsx
// layouts/MainLayout.tsx
import { Outlet } from 'react-router-dom'

export const MainLayout = () => {
  return (
    <div className="flex h-screen">
      <Sidebar />
      <main className="flex-1 overflow-auto">
        <Outlet />  {/* 子路由渲染位置 */}
      </main>
    </div>
  )
}
```

- **MUST** 布局组件用 `<Outlet />` 标记子路由位置
- **MUST** 嵌套子路由 path 相对父级（`path: 'users'` 非 `/users`）
- **MUST** 索引路由用 `index: true`

## 路由守卫

```tsx
// components/RequireAuth.tsx
import { Navigate, useLocation } from 'react-router-dom'
import { useAuthStore } from '@/stores/authStore'

export const RequireAuth = ({ children }: { children: ReactNode }) => {
  const token = useAuthStore((s) => s.token)
  const location = useLocation()

  if (!token) {
    return <Navigate to="/login" state={{ from: location }} replace />
  }
  return <>{children}</>
}

// 路由配置
{
  path: '/',
  element: <RequireAuth><MainLayout /></RequireAuth>,
  children: [/* ... */],
}
```

- **MUST** 鉴权用包装组件（`RequireAuth`）替代旧版 `<Route render>` 守卫
- **MUST** 未登录跳转登录页携带 `state.from`
- **MUST** 登录成功后回跳 `location.state.from`

## 权限路由

```tsx
// components/RequirePermission.tsx
import { usePermissionStore } from '@/stores/permissionStore'

export const RequirePermission = ({
  permissions,
  children,
}: {
  permissions: string[]
  children: ReactNode
}) => {
  const hasPermission = usePermissionStore((s) =>
    permissions.some((p) => s.permissions.includes(p))
  )

  if (!hasPermission) {
    return <Navigate to="/403" replace />
  }
  return <>{children}</>
}

// 路由配置
{
  path: 'system/user',
  element: (
    <RequirePermission permissions={['user:view']}>
      <UserListPage />
    </RequirePermission>
  ),
}
```

- **MUST** 权限校验用包装组件，**禁止** 在页面内 `if` 跳转
- **MUST** 权限码格式 `资源:操作`（`user:view`）
- **MUST** 无权限统一跳 `/403`

## 404 处理

```tsx
{
  path: '*',
  element: withSuspense(<NotFoundPage />),
}
```

- **MUST** 路由表末尾配置 `path: '*'` 兜底 404
- **MUST** 404 页面提供返回首页入口
- **SHOULD** 404 页面可配置文案

## 编程式导航

```tsx
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'

const UserListPage = () => {
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const handleView = (id: string) => navigate(`/users/${id}`)
  const handlePageChange = (page: number) => {
    setSearchParams({ page: String(page) })
  }
}
```

- **MUST** 导航用 `useNavigate()`，**禁止** `window.location.href`
- **MUST** 路径参数用 `useParams()`，查询参数用 `useSearchParams()`
- **MUST** `navigate` 路径以 `/` 开头（绝对路径）或 `./`（相对）

## 禁止事项

| 禁止 | 应当 |
|---|---|
| `<Route render>` 守卫 | 包装组件 `RequireAuth` |
| `window.location` 跳转 | `useNavigate()` |
| v5 `<Switch>` | v6 `<Routes>` / `createBrowserRouter` |
| 路由级组件未懒加载 | `React.lazy` + `Suspense` |
| 路由无 Error Boundary | `errorElement` 或包装 ErrorBoundary |
