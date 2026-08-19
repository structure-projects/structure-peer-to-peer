# Tauri 测试策略规范

> 💡 通用约定见 `wiki/_common/coding-conventions.md`，本文档只保留栈特有约束。
> 角色：structure-tester（Tauri）。覆盖前端 Vitest、Rust 后端测试、IPC Mock、E2E。

## 测试金字塔

| 层级 | 工具 | 覆盖范围 | 速度 | 命名 |
|---|---|---|---|---|
| Rust 单元 | `cargo test` | Command 逻辑 / 工具函数 | 快（ms） | `tests` 模块或 `tests/` 目录 |
| Rust 集成 | `cargo test` + `tauri::test` | 多 Command 协作 | 中 | `tests/*.rs` |
| 前端单元 | Vitest | 纯函数 / Hook / 组件 | 快 | `{name}.test.ts` |
| 前端组件 | Vitest + Testing Library | 组件渲染、交互 | 中 | `{name}.test.tsx` |
| E2E | WebDriver / Playwright | 完整用户流程 | 慢 | `{name}.spec.ts` |

- **MUST** Rust 业务逻辑（Command 内核心算法）单元覆盖率 ≥ 80%。
- **MUST** 前端纯函数 / Hook 单元测试覆盖。
- **MUST** 核心 IPC 流程（前端 invoke → Rust 处理 → 返回）至少 1 个集成测试。
- **MUST** 关键用户流程至少 1 个 E2E。
- **MUST NOT** 跳过 Rust 单元直接写 E2E。

## Rust 单元测试

```rust
// src-tauri/src/commands/user.rs
#[cfg(test)]
mod tests {
    use super::*;
    use mockall::mock;

    mock! {
        pub UserRepo {}
        impl UserRepoTrait for UserRepo {
            async fn get_user(&self, id: &str) -> Result<User, RepoError>;
        }
    }

    #[tokio::test]
    async fn get_user_returns_user() {
        let mut repo = MockUserRepo::new();
        repo.expect_get_user()
            .with(eq("u-1"))
            .return_once(|_| Ok(User { id: "u-1".into(), name: "张三".into(), email: "z@test.com".into() }));

        let state = AppState { db: repo };
        let result = get_user("u-1".into(), tauri::State::from(&state)).await.unwrap();
        assert_eq!(result.name, "张三");
    }

    #[tokio::test]
    async fn get_user_returns_err_on_not_found() {
        let mut repo = MockUserRepo::new();
        repo.expect_get_user().return_once(|_| Err(RepoError::NotFound));
        let state = AppState { db: repo };
        assert!(get_user("x".into(), tauri::State::from(&state)).await.is_err());
    }
}
```

- **MUST** Rust 测试与代码同文件 `#[cfg(test)] mod tests` 或 `tests/` 目录。
- **MUST** 异步测试用 `#[tokio::test]`，**禁止** `block_on` 阻塞。
- **MUST** Mock 用 `mockall` crate，trait + `mock!` 宏。
- **MUST** 测试命名 `method_condition_result` 风格（`get_user_returns_user`）。
- **MUST** `cargo test` + `cargo clippy -- -D warnings` 提交前全绿。

## Rust 集成测试（tauri::test）

```rust
// src-tauri/tests/ipc.rs
use tauri::test;

#[test]
fn test_invoke_handlers_registered() {
    test::mock_builder()
        .invoke_handler(tauri::generate_handler![get_user, create_user])
        .build_template()
        .expect("failed to build mock app");
}
```

- **MUST** 集成测试位于 `src-tauri/tests/`，独立编译。
- **MUST** 用 `tauri::test::mock_builder()` 构建测试 App，验证 Command 注册。
- **SHOULD** 跨 Command 流程（创建 → 查询 → 删除）写集成测试覆盖。

## 前端 Vitest 配置

```ts
// vitest.config.ts
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    globals: true,
    coverage: { provider: 'v8', reporter: ['text', 'html'], thresholds: { lines: 70 } },
  },
});
```

- **MUST** `environment: 'jsdom'`（前端组件测试）。
- **MUST** `setupFiles` 注入全局 Mock（`@tauri-apps/api`）。
- **MUST** 覆盖率阈值 `lines: 70`，核心模块 `85`。

## Mock invoke

```ts
// src/test/setup.ts
import { vi } from 'vitest';

const handlers: Record<string, (args: unknown) => unknown> = {};

export function mockInvoke(cmd: string, fn: (args: any) => any) {
  handlers[cmd] = fn;
}

vi.mock('@tauri-apps/api/core', () => ({
  invoke: vi.fn((cmd: string, args?: unknown) => {
    if (handlers[cmd]) return Promise.resolve(handlers[cmd](args));
    return Promise.reject(new Error(`未 mock 的命令: ${cmd}`));
  }),
}));

vi.mock('@tauri-apps/api/event', () => ({
  listen: vi.fn(() => Promise.resolve(() => {})),
  emit: vi.fn(() => Promise.resolve()),
}));
```

- **MUST** 全局 Mock `@tauri-apps/api/core` 的 `invoke`，按命令名分发到测试 stub。
- **MUST** 未 Mock 的命令抛错（避免静默通过）。
- **MUST** `listen` / `emit` 同样 Mock，避免真实事件系统。

## 前端组件测试

```tsx
import { render, screen } from '@testing-library/react';
import { describe, it, expect, beforeEach } from 'vitest';
import { mockInvoke } from '../test/setup';
import { UserCard } from './UserCard';

describe('UserCard', () => {
  beforeEach(() => {
    mockInvoke('get_user', () => ({ id: '1', name: '张三', email: 'z@test.com' }));
  });

  it('loads and displays user', async () => {
    render(<UserCard id="1" />);
    expect(await screen.findByText('张三')).toBeInTheDocument();
  });
});
```

- **MUST** 组件测试用 `@testing-library/react`，基于用户视角查询。
- **MUST** 异步数据用 `findBy*`（await），避免手动 `act` + `setTimeout`。
- **MUST** 每个测试前重置 Mock（`vi.clearAllMocks` + 重新注册）。

## IPC 集成测试

```ts
import { describe, it, expect } from 'vitest';
import { invoke } from '@tauri-apps/api/core';
import { mockInvoke } from '../test/setup';

describe('user API', () => {
  it('get_user returns typed user', async () => {
    mockInvoke('get_user', ({ id }) => ({ id, name: '张三', email: 'z@test.com' }));
    const user = await invoke<User>('get_user', { id: 'u-1' });
    expect(user.id).toBe('u-1');
    expect(user.name).toBe('张三');
  });

  it('create_user passes payload', async () => {
    let captured: any;
    mockInvoke('create_user', (args) => {
      captured = args;
      return { id: 'new', ...args.payload };
    });
    const result = await invoke('create_user', { payload: { name: '李四', email: 'l@test.com' } });
    expect(captured.payload.name).toBe('李四');
    expect(result.id).toBe('new');
  });
});
```

- **MUST** API 层封装测试覆盖参数传递与返回类型。
- **MUST** 验证 invoke 参数 key 与 Rust 函数参数名一致（snake_case）。

## E2E（WebDriver）

```ts
// tests/e2e/app.spec.ts
import { test, expect } from '@playwright/test';

test('app launches and shows main window', async () => {
  // 启动 Tauri 应用（CI 中通过脚本启动）
  const { electron } = require('playwright');
  const app = await electron.launch({ executablePath: './src-tauri/target/release/my-app' });
  const window = await app.firstWindow();

  await expect(window).toHaveTitle(/My App/);
  await window.fill('input[name="email"]', 'test@test.com');
  await window.click('button[type="submit"]');
  await expect(window.locator('.home')).toBeVisible();

  await app.close();
});
```

- **MUST** E2E 用 Playwright + Electron 或 WebDriver（Tauri webview）。
- **MUST** E2E 启动真实打包应用，验证 IPC 全链路。
- **MUST** E2E 不依赖真实后端，Mock API 或用 `tauri-plugin-mock`。
- **SHOULD** E2E 在 CI 夜间或发版前运行。

## CI 与门禁

- **MUST** 提交前 `cargo fmt --check` + `cargo clippy -- -D warnings` + `cargo test`。
- **MUST** 前端 `tsc --noEmit` + `eslint` + `vitest run` 全绿。
- **MUST** PR 流水线跑 Rust + 前端单元，E2E 夜间或发版前跑。
- **MUST** 覆盖率 ≥ 70%，核心模块 ≥ 85%。
- **MUST NOT** 测试 / clippy 失败仍提交。

## 关联

- IPC 设计：[`ipc-design.md`](ipc-design.md)
- 窗口管理：[`window-management.md`](window-management.md)
- 安全约束：[`security.md`](security.md)
- 通用测试原则：`wiki/_common/testing-strategies.md`
