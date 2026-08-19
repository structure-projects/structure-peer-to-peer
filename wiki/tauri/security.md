# Tauri 安全规范

> 💡 通用约定见 `wiki/_common/coding-conventions.md`，本文档只保留栈特有约束。
> 角色：structure-developer / structure-reviewer（Tauri）。覆盖 allowlist、CSP、scope、权限模型。

## 安全基线（Tauri 2.0）

| 配置项 | 推荐值 | 说明 |
|---|---|---|
| `app.security.csp` | 严格 CSP | 限制资源加载来源 |
| `app.security.devCsp` | 宽松 CSP（仅开发） | 允许 source map / HMR |
| `app.withGlobalTauri` | `false` | 禁止全局 `window.__TAURI__` |
| `capabilities/*.json` | 最小权限 | 仅启用必要 permission |
| `nodeIntegration` | N/A（非 Electron） | Tauri 无 Node 集成 |

- **MUST** 生产构建 `withGlobalTauri: false`，避免前端直接访问 `window.__TAURI__` 暴露 API。
- **MUST** 所有原生能力通过 `capabilities` 显式授权，**禁止** `allow-all`。
- **MUST** CSP 严格限制 `default-src 'self'`，禁止 `unsafe-inline` / `unsafe-eval`（生产）。
- **MUST** Rust 端禁用 `fs::read_to_string` 接受任意路径，必须校验白名单。

## 权限模型（Capabilities）

```json
// src-tauri/capabilities/main.json
{
  "identifier": "main",
  "description": "主窗口权限",
  "windows": ["main"],
  "permissions": [
    "core:default",
    "core:window:default",
    "core:webview:default",
    "core:event:default",
    "dialog:allow-open",
    "dialog:allow-save",
    "fs:allow-read-text-file",
    {
      "identifier": "fs:allow-read-text-file",
      "allow": [{ "path": "$APPDATA/*" }]
    },
    "shell:allow-open"
  ]
}
```

- **MUST** 每个 capability 文件通过 `windows` 绑定到具体窗口 label，**禁止**所有窗口共享同一权限集。
- **MUST** 使用 `core:default` 启用核心基础权限，按需追加具体 `plugin:permission`。
- **MUST** 文件系统 / Shell 权限必须配置 `allow` scope 限制路径 / 命令白名单。
- **MUST** 危险权限（`fs:allow-write-file` / `shell:allow-execute`）单独评估，记录审计。
- **MUST NOT** 在 capability 中使用 `"permissions": ["*"]` 或 `allow-all`。

## Scope 路径限制

```json
{
  "identifier": "fs:allow-write-file",
  "allow": [
    { "path": "$APPDATA/cache/*" },
    { "path": "$APPDATA/config/*" }
  ]
}
```

| 变量 | 含义 |
|---|---|
| `$APPDATA` | 用户应用数据目录 |
| `$APPCONFIG` | 应用配置目录 |
| `$DOCUMENT` | 用户文档目录 |
| `$DOWNLOAD` | 下载目录 |
| `$RESOURCE` | 打包资源目录 |

- **MUST** 文件操作权限用 `$VAR/*` 限定目录，**禁止** `$HOME/*` 或绝对路径通配。
- **MUST** 用户选择文件用 `dialog:allow-open` 返回路径，配合 `fs:allow-read-file` scope 验证。
- **MUST** 写入路径仅限 `$APPDATA` / `$APPCONFIG`，**禁止**写入系统目录。

## Shell 命令白名单

```json
{
  "identifier": "shell:allow-execute",
  "allow": [
    {
      "name": "run-tool",
      "command": "my-tool",
      "args": ["--input", "$RESOURCE/input.txt"],
      "sidecar": false
    }
  ]
}
```

- **MUST** 执行外部进程用 `shell:allow-execute` + 命令白名单（`name` + `command` + `args`）。
- **MUST** 用户输入不直接拼入 `args`，用 `args` 模板占位符（`$1`）+ 校验。
- **MUST** 优先用 sidecar（打包的可执行文件）而非系统 PATH 命令，避免环境依赖。
- **MUST NOT** 启用 `shell:allow-execute` 不带白名单（任意命令执行 = RCE）。

## CSP 配置

```json
{
  "app": {
    "security": {
      "csp": "default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' https://api.example.com; font-src 'self' data:",
      "devCsp": "default-src 'self' 'unsafe-inline' 'unsafe-eval' data:; connect-src 'self' https: ws:"
    }
  }
}
```

- **MUST** 生产 `script-src 'self'`，**禁止** `'unsafe-inline'` / `'unsafe-eval'`。
- **MUST** `connect-src` 明确列出后端 API 域名，**禁止** `*`。
- **MUST** `img-src` 限制图片来源，必要时允许 `data:` 与 `https:`。
- **MUST** 开发环境 `devCsp` 可放宽（HMR / source map），但仅 `cfg!(debug_assertions)` 生效。
- **SHOULD** 用 `nonce` 或 `hash` 替代 `'unsafe-inline'`（如必须内联脚本）。

## Rust 端输入校验

```rust
use std::path::PathBuf;

#[command]
pub async fn read_config(path: String, state: tauri::State<'_, AppState>) -> Result<String, String> {
    let path = PathBuf::from(&path);
    let canonical = path.canonicalize().map_err(|e| e.to_string())?;
    let allowed = state.app_data_dir.join("config");

    if !canonical.starts_with(&allowed) {
        return Err(format!("路径越权: {:?}", canonical));
    }
    std::fs::read_to_string(canonical).map_err(|e| e.to_string())
}
```

- **MUST** Rust Command 接受路径参数时 `canonicalize` 后校验是否在允许目录内。
- **MUST** 用户输入字符串作为命令参数时校验白名单（正则 / 枚举）。
- **MUST** SQL 查询用参数绑定，**禁止**字符串拼接（防注入）。
- **MUST** 错误信息不泄露内部路径 / 系统信息，返回用户友好消息。

## 更新安全

- **MUST** 自动更新用 `tauri-plugin-updater`，签名密钥私钥保管在 CI / 密钥管理服务。
- **MUST** 更新包必须签名校验通过才安装，**禁止**跳过签名验证。
- **MUST** 更新源 URL 走 HTTPS，公钥内置在 `tauri.conf.json`。

## 关联

- IPC 设计：[`ipc-design.md`](ipc-design.md)
- 窗口管理：[`window-management.md`](window-management.md)
- 测试策略：[`testing-strategies.md`](testing-strategies.md)
- 通用安全基线：`wiki/_common/security.md`
