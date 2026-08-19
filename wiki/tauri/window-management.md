# Tauri 窗口管理规范

> 💡 通用约定见 `wiki/_common/coding-conventions.md`，本文档只保留栈特有约束。
> 角色：structure-developer（Tauri）。覆盖 WebviewWindow、多窗口、事件、托盘、菜单。

## 窗口创建方式

| 方式 | 适用 | 声明位置 |
|---|---|---|
| 配置文件预声明 | 主窗口 / 启动即开 | `tauri.conf.json` `app.windows` |
| 运行时创建 | 多窗口 / 弹出窗口 | Rust `WebviewWindowBuilder` / JS `WebviewWindow` |
| 已存在窗口获取 | 跨窗口通信 | `get_webview_window(label)` |

- **MUST** 主窗口在 `tauri.conf.json` 预声明，运行时动态创建仅用于辅助窗口。
- **MUST** 每个窗口有唯一 `label`（如 `main` / `settings` / `about`），用于跨窗口引用。
- **MUST** 弹出窗口（设置 / 关于）运行时创建，关闭后销毁。

## tauri.conf.json 配置

```json
{
  "app": {
    "windows": [
      {
        "label": "main",
        "title": "My App",
        "width": 1280,
        "height": 800,
        "minWidth": 800,
        "minHeight": 600,
        "resizable": true,
        "fullscreen": false,
        "center": true,
        "decorations": true
      }
    ]
  }
}
```

- **MUST** 主窗口 `label: "main"`，标题、尺寸、最小尺寸显式配置。
- **MUST** 生产构建 `devtools: false`（默认），开发环境通过 `features` 开启。
- **MUST** `transparent: true` 仅在自定义形状窗口时启用，默认 `false`。

## Rust 端窗口操作

```rust
use tauri::{Manager, WebviewWindowBuilder, WebviewUrl};

#[tauri::command]
pub async fn open_settings(app: tauri::AppHandle) -> Result<(), String> {
    if let Some(window) = app.get_webview_window("settings") {
        window.set_focus().map_err(|e| e.to_string())?;
        return Ok(());
    }
    WebviewWindowBuilder::new(
        &app,
        "settings",
        WebviewUrl::App("settings.html".into()),
    )
    .title("设置")
    .inner_size(600.0, 480.0)
    .resizable(true)
    .center()
    .build()
    .map_err(|e| e.to_string())?;
    Ok(())
}
```

- **MUST** 创建前检查 `get_webview_window(label)` 是否已存在，避免重复窗口。
- **MUST** `WebviewUrl::App("path")` 指向前端构建产物路径。
- **MUST** 窗口创建失败返回 `Result<_, String>` 给前端明确错误。

## JS 端窗口操作

```ts
import { getCurrentWebviewWindow, WebviewWindow } from '@tauri-apps/api/webviewWindow';
import { emit } from '@tauri-apps/api/event';

// 当前窗口
const win = getCurrentWebviewWindow();
await win.setTitle('新标题');
await win.minimize();

// 创建新窗口（前端发起）
const settings = new WebviewWindow('settings', {
  url: 'settings.html',
  title: '设置',
  width: 600,
  height: 480,
  center: true,
});

settings.once('tauri://created', () => console.log('窗口已创建'));
settings.once('tauri://error', (e) => console.error('创建失败', e));

// 跨窗口通信
await emit('settings-updated', { theme: 'dark' });
```

- **MUST** 当前窗口用 `getCurrentWebviewWindow()`，**禁止** `getCurrentWindow()`（已弃用）。
- **MUST** 创建窗口监听 `tauri://created` / `tauri://error` 事件处理结果。
- **MUST** 跨窗口通信用 `emit` 广播事件，目标窗口 `listen` 订阅。
- **MUST NOT** 在前端直接操作非当前窗口的 DOM（跨 webview 隔离）。

## 窗口事件监听

```ts
const win = getCurrentWebviewWindow();

const unlisten = await win.onCloseRequested((event) => {
  const confirmed = confirm('确认关闭？');
  if (!confirmed) event.preventDefault();
});

const unlistenFocus = await win.onFocusChanged(({ payload: focused }) => {
  if (focused) refreshData();
});

// 组件卸载时清理
unlisten();
unlistenFocus();
```

- **MUST** 拦截关闭用 `onCloseRequested` + `event.preventDefault()`，避免数据丢失。
- **MUST** 焦点 / 大小变化监听器卸载时 `unlisten()`，避免内存泄漏。
- **SHOULD** 多窗口应用在主窗口关闭时同步关闭辅助窗口。

## 系统托盘（Tray）

```rust
use tauri::{
    tray::{TrayIconBuilder, MouseButton, MouseButtonState, TrayIconEvent},
    menu::{Menu, MenuItem},
};

let quit = MenuItem::with_id(app, "quit", "退出", true, None::<&str>)?;
let show = MenuItem::with_id(app, "show", "显示主窗口", true, None::<&str>)?;
let menu = Menu::with_items(app, &[&show, &quit])?;

TrayIconBuilder::new()
    .icon(app.default_window_icon().unwrap().clone())
    .menu(&menu)
    .tooltip("My App")
    .on_menu_event(|app, event| match event.id.as_ref() {
        "quit" => app.exit(0),
        "show" => {
            if let Some(w) = app.get_webview_window("main") {
                let _ = w.show();
                let _ = w.set_focus();
            }
        }
        _ => {}
    })
    .on_tray_icon_event(|tray, event| {
        if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = event {
            let app = tray.app_handle();
            if let Some(w) = app.get_webview_window("main") {
                let _ = w.show();
                let _ = w.set_focus();
            }
        }
    })
    .build(app)?;
```

- **MUST** 托盘用 `TrayIconBuilder`（Tauri 2.0+），**禁止** `SystemTray`（1.x 已弃用）。
- **MUST** 托盘菜单项用 `MenuItem::with_id` + `on_menu_event` 匹配 id。
- **MUST** 关闭主窗口时默认隐藏到托盘（而非退出），需提供"退出"菜单项。
- **MUST** 单击托盘图标恢复主窗口（show + set_focus）。
- **MUST** 托盘权限在 `capabilities/*.json` 启用 `core:tray:default`。

## 应用菜单（Menu）

```rust
use tauri::menu::{Menu, MenuItem, Submenu};

let new_file = MenuItem::with_id(app, "new_file", "新建文件", true, Some("CmdOrCtrl+N"))?;
let open = MenuItem::with_id(app, "open", "打开...", true, Some("CmdOrCtrl+O"))?;
let file_menu = Submenu::with_items(app, "文件", true, &[&new_file, &open])?;
let menu = Menu::with_submenus(app, &[&file_menu])?;
app.set_menu(menu)?;
```

- **MUST** macOS 必须配置应用菜单（否则原生菜单栏空白）。
- **MUST** 菜单快捷键用 `CmdOrCtrl` 跨平台兼容。
- **MUST** 菜单事件通过 `on_menu_event` 集中处理，触发对应 Command 或事件。

## 关联

- IPC 设计：[`ipc-design.md`](ipc-design.md)
- 安全约束：[`security.md`](security.md)
- 测试策略：[`testing-strategies.md`](testing-strategies.md)
