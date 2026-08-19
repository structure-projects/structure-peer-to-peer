---
name: tauri-new-command
description: |
  当用户要求"新建 Command / 新增 IPC 命令 / 写 invoke 接口"时触发（tauri 栈）。
  创建 Rust #[command] + 注册到 invoke_handler + 前端 invoke 封装。
  MUST async fn + serde 类型 + generate_handler 注册 + capabilities 权限。

triggers:
  - 新建 Command
  - 新增 IPC 命令
  - 写 invoke 接口
  - 新增后端命令
  - new command
  - create tauri command
  - Tauri 命令

role: developer
phase: support
delegates-to: coding


allowed-tools: Bash, Read, Write, Edit

related-rules:
  - tauri-developer
  - common-core
  - common-core

reads-before-action:
  - wiki/tauri/ipc-design.md
  - wiki/tauri/security.md
  - wiki/_common/coding-conventions.md

stack-constraints:
  tauri:
    rust-version: "Rust 1.75+"
    tauri-version: "Tauri 2.x"
    command-decorator: "#[command]（或 #[tauri::command]）"
    naming: "Rust snake_case（get_user），前端 invoke 字符串一致"
    types: "serde Serialize/Deserialize，TS interface 字段对齐"
    registration: "invoke_handler(generate_handler![...])"
    permission: "capabilities/*.json 显式启用 core 或 plugin permission"
    forbidden:
      - "阻塞线程（必须 async fn）"
      - "返回未实现 Serialize 的类型"
      - "遗漏 generate_handler 注册"
      - "前端直接 invoke 不走 API 层封装"

produces:
  - "{name}.rs（Rust Command 实现）"
  - "更新 lib.rs invoke_handler 追加命令"
  - "src/lib/api/{name}.ts（前端 invoke 封装）"
  - "Rust 单元测试（{name}.rs 内 mod tests）"

requires:
  - skill: none
    condition: 无前置依赖
    error: ""

human-in-the-loop:
  - Command 名称与参数 MUST 与用户确认
  - 是否需要 scope 限制 MUST 与用户确认

mode: auto

category: coding
stack: tauri
priority: high
---

# Tauri 新建 Command

> 创建 Rust `#[command]` + 注册 `invoke_handler` + 前端 `invoke` 封装。MUST `async fn` + `serde` 类型 + 权限配置。

## 执行步骤

### 第 1 步：确认 Command 形态

| 形态 | 适用 | 返回 |
|---|---|---|
| 查询 | 读取数据 | `Result<T, String>` |
| 创建 / 更新 | 写入数据 | `Result<T, String>` |
| 删除 | 删除数据 | `Result<(), String>` |
| 流式 | 进度 / 大数据 | `Channel<T>` 参数 |

### 第 2 步：定义类型

```rust
// src-tauri/src/commands/{name}.rs
use serde::{Deserialize, Serialize};

#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct {Entity} {
    pub id: String,
    pub name: String,
    pub email: String,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Create{Entity}Payload {
    pub name: String,
    pub email: String,
}
```

- **MUST** Rust struct 加 `#[serde(rename_all = "camelCase")]` 与前端 camelCase 对齐（或两端统一 snake_case）。
- **MUST** 输入 / 输出类型分离（`Create{Entity}Payload` vs `{Entity}`）。

### 第 3 步：实现 Command

```rust
use tauri::command;
use crate::state::AppState;

#[command]
pub async fn get_{name}(id: String, state: tauri::State<'_, AppState>) -> Result<{Entity}, String> {
    state.db.get_{name}(&id).await.map_err(|e| e.to_string())
}

#[command]
pub async fn create_{name}(payload: Create{Entity}Payload, state: tauri::State<'_, AppState>) -> Result<{Entity}, String> {
    state.db.create_{name}(payload).await.map_err(|e| e.to_string())
}

#[command]
pub async fn delete_{name}(id: String, state: tauri::State<'_, AppState>) -> Result<(), String> {
    state.db.delete_{name}(&id).await.map_err(|e| e.to_string())
}
```

- **MUST** `#[command]` + `async fn`，**禁止**阻塞线程。
- **MUST** 返回 `Result<T, String>`，错误序列化为字符串。
- **MUST** 访问全局状态用 `tauri::State<'_, AppState>`。
- **MUST** 命名 snake_case，参数名与前端 invoke key 一致。

### 第 4 步：注册到 invoke_handler

```rust
// src-tauri/src/lib.rs
mod commands::{name};

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .manage(AppState::new())
        .invoke_handler(tauri::generate_handler![
            commands::{name}::get_{name},
            commands::{name}::create_{name},
            commands::{name}::delete_{name},
        ])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
```

- **MUST** 新命令必须追加到 `generate_handler![...]`，否则前端调用报 `command not found`。

### 第 5 步：配置权限（如需插件）

```json
// src-tauri/capabilities/main.json
{
  "permissions": [
    "core:default",
    "core:event:default"
  ]
}
```

- 自定义 Command 通常只需 `core:default`（invoke 默认允许）。
- **MUST** 若 Command 调用插件能力（fs / dialog / shell），在 `capabilities` 显式启用对应 permission + scope。

### 第 6 步：前端 API 封装

```ts
// src/lib/api/{name}.ts
import { invoke } from '@tauri-apps/api/core';

export interface {Entity} {
  id: string;
  name: string;
  email: string;
}

export interface Create{Entity}Payload {
  name: string;
  email: string;
}

export const {name}Api = {
  get: (id: string) => invoke<{Entity}>(`get_{name}`, { id }),
  create: (payload: Create{Entity}Payload) => invoke<{Entity}>(`create_{name}`, { payload }),
  delete: (id: string) => invoke<void>(`delete_{name}`, { id }),
};
```

- **MUST** 前端封装 API 层，组件 / Hook 不直接 `invoke`。
- **MUST** invoke 字符串与 Rust 函数名完全一致（`get_{name}`）。
- **MUST** 参数对象 key 与 Rust 函数参数名一致。
- **MUST** TS interface 字段与 Rust struct 对齐（serde rename 后）。

### 第 7 步：Rust 单元测试

```rust
#[cfg(test)]
mod tests {
    use super::*;
    use mockall::mock;

    mock! {
        pub Db {}
        #[async_trait::async_trait]
        impl DbTrait for Db {
            async fn get_{name}(&self, id: &str) -> Result<{Entity}, RepoError>;
            async fn create_{name}(&self, payload: Create{Entity}Payload) -> Result<{Entity}, RepoError>;
        }
    }

    #[tokio::test]
    async fn get_{name}_returns_entity() {
        let mut db = MockDb::new();
        db.expect_get_{name}().return_once(|_| Ok({Entity} { id: "1".into(), name: "张三".into(), email: "z@test.com".into() }));
        let state = AppState { db };
        let result = get_{name}("1".into(), tauri::State::from(&state)).await.unwrap();
        assert_eq!(result.name, "张三");
    }
}
```

### 第 8 步：关键约束

| 约束 | 说明 |
|---|---|
| **命名** | MUST Rust snake_case，invoke 字符串一致 |
| **类型** | MUST `serde` Serialize/Deserialize + TS interface 对齐 |
| **异步** | MUST `async fn`，禁止阻塞 |
| **错误** | MUST `Result<T, String>`（或自定义 Serialize Error） |
| **状态** | MUST `tauri::State<'_, T>` 访问全局 |
| **注册** | MUST `generate_handler![...]` 追加 |
| **前端封装** | MUST API 层封装，禁止组件直接 invoke |
| **权限** | MUST 插件能力在 capabilities 显式启用 |

## 产出物

- `src-tauri/src/commands/{name}.rs`
- 更新 `src-tauri/src/lib.rs`（invoke_handler）
- `src/lib/api/{name}.ts`
- Rust 单元测试

## 下一步

完成本技能后 MUST 按以下顺序继续：

1. **配套数据层** → 实现 Rust Repository / Service
2. **本层组件完成** → 调用 `testing` 写前端测试
3. **全部代码完成** → 调用 `expert-review` 评审
4. **评审通过** → 调用 `ci-gate` 提交（`cargo test` + `cargo clippy` + `vitest`）

**推荐下一技能**：`testing`

## 关联

- 相关：前端组件创建（参考 `wiki/tauri/components.md`）
- Wiki：`wiki/tauri/ipc-design.md`、`wiki/tauri/security.md`
