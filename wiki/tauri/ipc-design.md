# Tauri IPC 设计规范

> 💡 通用约定见 `wiki/_common/coding-conventions.md`，本文档只保留栈特有约束。
> 角色：structure-developer（Tauri）。覆盖 Rust 命令、事件、`invoke()` 与前后端通信。

## IPC 通道概览

| 通道 | 方向 | 用途 | 调用方式 |
|---|---|---|---|
| Command | JS → Rust | 请求-响应（同步 / 异步） | `invoke('cmd_name', args)` |
| Event | Rust → JS / JS → Rust | 广播通知 | `emit` / `listen` |
| Channel | Rust → JS（流式） | 大量分片数据 | `Channel<T>` 参数 |

- **MUST** 请求-响应场景用 Command，**禁止**用 Event 模拟请求-响应。
- **MUST** 广播通知用 Event（多端订阅），**禁止** Command 轮询。
- **MUST** 流式数据（进度 / 日志 / 大数据分片）用 `Channel<T>`（Tauri 2.0+）。

## Rust Command 定义

```rust
use serde::{Deserialize, Serialize};
use tauri::command;

#[derive(Debug, Serialize, Deserialize)]
pub struct User {
    pub id: String,
    pub name: String,
    pub email: String,
}

#[command]
pub async fn get_user(id: String, state: tauri::State<'_, AppState>) -> Result<User, String> {
    state.db.get_user(&id).await.map_err(|e| e.to_string())
}

#[command]
pub async fn create_user(payload: CreateUserPayload) -> Result<User, String> {
    // ...
}
```

- **MUST** Command 函数用 `#[command]` 宏标注，命名 snake_case（`get_user`）。
- **MUST** 参数与返回值实现 `Serialize` / `Deserialize`（`serde`）。
- **MUST** 错误返回 `Result<T, E>`，`E` 实现 `Serialize`（推荐 `String` 或自定义 `Error` enum）。
- **MUST** 异步操作用 `async fn`，**禁止**在命令内阻塞线程（改用 `tokio::spawn`）。
- **MUST** 访问全局状态用 `tauri::State<'_, T>`，状态在 `setup` 中 `manage()`。

## 注册 Command

```rust
#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .manage(AppState::new())
        .invoke_handler(tauri::generate_handler![get_user, create_user, delete_user])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
```

- **MUST** 所有 Command 在 `invoke_handler` 中通过 `generate_handler!` 注册。
- **MUST** 全局状态在 `Builder::manage()` 注入，Command 通过 `State` 读取。
- **MUST NOT** 在 `generate_handler!` 遗漏新增命令（前端调用会报 `command not found`）。

## JS 端 invoke 调用

```ts
import { invoke } from '@tauri-apps/api/core';

// 调用命令
const user = await invoke<User>('get_user', { id: '123' });

// 创建
const newUser = await invoke<User>('create_user', {
  payload: { name: '张三', email: 'z@test.com' },
});
```

- **MUST** 使用 `@tauri-apps/api/core` 的 `invoke`（Tauri 2.0+），**禁止** `@tauri-apps/api/tauri`（1.x 已弃用）。
- **MUST** 参数对象 key 与 Rust 函数参数名一致（snake_case）。
- **MUST** 返回值显式标注 TypeScript 类型，与 Rust struct 字段对齐。
- **MUST** 调用处 `try/catch` 捕获 `invoke` 抛出的错误字符串。

## 类型封装

```ts
// src/lib/api/user.ts
import { invoke } from '@tauri-apps/api/core';

export interface User {
  id: string;
  name: string;
  email: string;
}

export const userApi = {
  get: (id: string) => invoke<User>('get_user', { id }),
  create: (payload: CreateUserPayload) => invoke<User>('create_user', { payload }),
  delete: (id: string) => invoke<void>('delete_user', { id }),
};
```

- **MUST** 前端封装 API 层（`src/lib/api/`），组件 / Hook 不直接 `invoke`。
- **MUST** TS interface 与 Rust struct 字段名一致（Rust `snake_case` → TS `snake_case` 或用 `#[serde(rename_all = "camelCase")]` 统一）。
- **SHOULD** 用 `ts-rs` crate 自动生成 TS 类型定义，避免手写漂移。

## 事件系统

```rust
use tauri::{Emitter, Manager};

#[command]
pub async fn start_processing(app: tauri::AppHandle) -> Result<(), String> {
    for i in 0..100 {
        app.emit("progress", i).map_err(|e| e.to_string())?;
        tokio::time::sleep(std::time::Duration::from_millis(50)).await;
    }
    Ok(())
}
```

```ts
import { listen } from '@tauri-apps/api/event';

const unlisten = await listen<number>('progress', (event) => {
  console.log(`进度: ${event.payload}%`);
});
// 组件卸载时
unlisten();
```

- **MUST** Rust 端用 `app.emit(event, payload)`（Tauri 2.0 `Emitter` trait）。
- **MUST** JS 端用 `listen<T>(event, callback)` 订阅，返回 `unlisten` 函数。
- **MUST** 监听器在组件卸载时调用 `unlisten()`，避免内存泄漏。
- **MUST** 事件名 kebab-case（`progress` / `download-complete`）。

## Channel（流式数据）

```rust
use tauri::ipc::Channel;

#[command]
pub async fn download(url: String, on_progress: Channel<DownloadProgress>) -> Result<(), String> {
    for chunk in fetch_chunks(&url).await {
        on_progress.send(DownloadProgress { bytes: chunk.len() }).map_err(|e| e.to_string())?;
    }
    Ok(())
}
```

```ts
import { invoke, Channel } from '@tauri-apps/api/core';

const onProgress = new Channel<DownloadProgress>();
onProgress.onmessage = (msg) => console.log('下载', msg.bytes);
await invoke('download', { url, onProgress });
```

- **MUST** 高频流式数据用 `Channel<T>`（Tauri 2.0+），**禁止**用 `emit` 高频广播（性能差）。
- **MUST** Channel 类型两端对齐（Rust struct ↔ TS interface）。

## 安全与权限

- **MUST** Command 在 `capabilities/*.json` 显式启用（Tauri 2.0 权限模型），**禁止**全局 `allow-all`。
- **MUST** 危险命令（文件写入 / 执行外部进程）校验参数白名单。
- 详见 [`security.md`](security.md)。

## 关联

- 窗口管理：[`window-management.md`](window-management.md)
- 安全约束：[`security.md`](security.md)
- 测试策略：[`testing-strategies.md`](testing-strategies.md)
