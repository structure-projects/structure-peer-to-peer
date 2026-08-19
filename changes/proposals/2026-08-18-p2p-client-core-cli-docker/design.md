# 设计文档：P2P 客户端核心 + CLI + Docker（Phase 1）

| 字段 | 值 |
|---|---|
| 关联提案 | `changes/proposals/2026-08-18-p2p-client-core-cli-docker/proposal.md` |
| 创建日期 | 2026-08-18 |
| 作者 | chuck |

## 背景

需要一套跨平台的私有 P2P 组网客户端。Tailscale 作为底层驱动，控制面是自建 Headscale。
参考实现 `/Users/chuck/vpn_macos_m1/tailscale-vpn.sh` 已在 macOS arm64 跑通，但是 bash 脚本：
无类型、无测试、无法被桌面 GUI 复用、平台路径处理靠 `sed` 易错。本设计把它变成可测试、可被多端
复用的 Go 核心。

## 设计目标

1. 一份核心逻辑，四种分发形态（CLI / Docker / 桌面 / 移动）复用。
2. 保留参考脚本中沉淀的全部平台细节，且用单测锁定。
3. 后端不存在的前提下，配置获取路径可留口、可演进、不阻塞本期交付。
4. 客户端与网关是同一条代码路径。

## 方案对比

### 决策一：Tailscale 集成方式

| 方案 | 优点 | 缺点 | 选择 |
|---|---|---|---|
| A. 打包并托管官方 `tailscale`/`tailscaled` 二进制 | 参考脚本已验证；全平台可用；整机路由/DNS 能力完整；升级只换二进制 | 需分发约 50MB 二进制；start/stop 需 root | ✅ |
| B. 以 Go 库嵌入（`tsnet` / `wgengine`） | 单一二进制；可定制品牌；无外部进程 | `tsnet` 是应用级用户态组网，**无法接管整机流量**；自建 TUN + 系统 DNS 等于重写 tailscaled；紧跟上游 API 变动 | ❌ |
| C. 从上游源码自行编译定制版 | 真正的私有构建 | 需维护 5+ 目标平台的交叉编译流水线与长期 rebase 成本 | ❌ |

选 A。本项目的价值在配置层与多端体验，不在重写数据面。

### 决策二：状态读取方式

| 方案 | 优点 | 缺点 | 选择 |
|---|---|---|---|
| A. `grep "Active"`（参考脚本现状） | 零依赖 | 非结构化；无法区分 `NeedsLogin` / `Starting` / `Stopped` | ❌ |
| B. `tailscale status --json` + 自定义最小 DTO | 结构化状态机；新增上游字段被忽略而非编译失败 | 字段名随版本可能变化 | ✅ |
| C. `tailscale status --json` + import `tailscale.com/ipn/ipnstate` | 类型由上游保证 | 拖入 Tailscale 大半个 module graph，是本项目最大的依赖体积决策 | ❌ |

选 B。实际只需要 `BackendState`、`Self.TailscaleIPs`，外加 peer 列表用于诊断。

### 决策三：二进制分发策略

| 方案 | 优点 | 缺点 | 选择 |
|---|---|---|---|
| A. 同目录查找（alongside）+ `make deps` 下载 | 与参考脚本一致；发布包不膨胀；Phase 2 Tauri 的 `externalBin` 只是换首个搜索路径 | 干净 clone 需先跑 `make deps` | ✅ |
| B. `go:embed` 内嵌 | 单文件分发 | 约 50MB 使发布体积翻数倍，收益为零 | ❌ |
| C. 首次运行时下载 | 免预置 | 在提权操作前突然发起网络下载，体验与安全都不佳 | ❌ |

选 A。查找顺序：`os.Executable()` 所在目录 → CWD → `$PATH`。Docker 侧无需任何策略，官方镜像自带。

### 决策四：Docker 交付物

| 方案 | 优点 | 缺点 | 选择 |
|---|---|---|---|
| A. 只提供参数化 compose，复用官方镜像 | 官方镜像已把 `tailscaled` 作为 PID 1 并识别 `TS_*` 环境变量，无需我们做任何事 | 受上游 tag 漂移影响（用 digest 固定即可） | ✅ |
| B. 自建镜像 | 可定制入口 | 需重写官方 entrypoint，并承担基础镜像 CVE 维护 | ❌ |

选 A。`docker/client/` 与 `docker/gateway/` 只在 `.env.example` 的 `TS_EXTRA_ARGS` 上不同。

### 决策五：特权模型

| 方案 | 优点 | 缺点 | 选择 |
|---|---|---|---|
| A. 变更类命令要求 root（同参考脚本） | 与现状一致；本期零额外成本 | GUI 无法直接调用 | ✅ 本期 |
| B. CLI 自行 `sudo` 重入 | 用户少敲一次 sudo | macOS 上交互式提权破坏自动化；Windows 不可行；对 GUI 无帮助 | ❌ |
| C. 特权 helper 守护进程 + unix socket | 非特权 GUI 可驱动；Phase 2 的正确答案 | 需 launchd plist / systemd unit / Windows Service + 签名，是独立工程 | ⏭ Phase 2 |

本期选 A，但把特权操作全部收在 `daemon.Supervisor` 窄接口后，且 `pkg/p2papi.Service` 现在就按
「将来 `stp2p serve` = Controller + socket server」来设计，使 Phase 2 只需新增传输层。

### 决策六：机器可读接口

| 方案 | 优点 | 缺点 | 选择 |
|---|---|---|---|
| A. 每个子命令支持 `--json`，统一信封 | 本期零新增基础设施；Tauri 直接 `Command::new` 调用即可 | 托盘应用需轮询才能拿到实时状态 | ✅ 本期 |
| B. 常驻 `serve` + 事件流 | 实时状态推送，无轮询 | 本期无消费者，属过早设计 | ⏭ Phase 2 |

## 详细设计

### 数据模型

无数据库。两个核心 DTO：

```go
// internal/provision — 一次配置获取的结果
type NodeConfig struct {
    LoginServer     string
    AuthKey         string
    Hostname        string
    AcceptRoutes    bool
    AcceptDNS       bool
    AdvertiseRoutes []string
    Tags            []string   // 预留：Headscale ACL tag
    Expiry          time.Time  // 预留：key 过期，便于给出明确错误
}

// internal/tsclient — tailscale status --json 的最小投影
type Status struct {
    BackendState string          // Running / NeedsLogin / Stopped / Starting
    Self         Peer
    Peers        map[string]Peer `json:"Peer"`
}
```

平台路径集中在一个结构，避免各处手拼：

```go
// internal/paths
type PlatformDirs struct {
    StateDir, RunDir, Socket, LegacySymlink, PidFile, LogFile string
}
func Resolve(stateOverride, runOverride, logOverride string) (PlatformDirs, error)
```

### 接口设计

对外契约（`pkg/p2papi`，Tauri / 移动端唯一可 import）：

```go
const APIVersion = "v1alpha1"

type Service interface {
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
    Restart(ctx context.Context) error
    Status(ctx context.Context) (*Status, error)
    Diagnose(ctx context.Context) (*Diagnostics, error)
}

// 所有 CLI 子命令的统一输出信封
type Response struct {
    APIVersion string      `json:"apiVersion"`
    OK         bool        `json:"ok"`
    Data       any         `json:"data,omitempty"`
    Error      *ErrorBody  `json:"error,omitempty"`
}
```

配置留口（`internal/provision`）：

```go
type Provisioner interface { Fetch(context.Context) (*NodeConfig, error) }
```

实现分文件（org 规则：接口与实现禁止同文件）：`manual.go`（flag → env → 配置文件）、
`file.go`（预置 JSON）、`mock.go`（测试）、`backend.go`（返回 `ErrNotImplemented`）。

`backend_contract.md` 写明未来流程，供服务端团队对齐：门户
`structure-portal-center/structure-oauth` 的 `/oauth2/authorize`、`/oauth2/token`、`/oauth2/jwks`，
采用 **Authorization Code + PKCE + loopback 重定向（RFC 8252）**——该门户支持 PKCE 与 public
client，但**不支持** Device Authorization Grant，所以桌面端不能走设备码流程。拿到 JWT 后请求管理
后端换取 `NodeConfig`。

### 流程设计

`stp2p start` 主流程（移植自参考脚本）：

```
校验 root
  → config.Load()（分层）→ Validate()
  → paths.Resolve()（macOS 改写 /var → /private/var）
  → binary.Resolve() 定位 tailscaled / tailscale
  → 创建目录、清理陈旧 socket
  → EnsureLegacySymlink(/var/run/tailscaled.socket → <run>/tailscaled.sock)
  → daemon.Start: tailscaled --state=<dir>/tailscaled.state --socket=<sock> --port=41641
  → 轮询最多 10s，直到「进程存在」且「socket 存在」两个条件同时满足
  → provisioner.Fetch() 得到 NodeConfig
  → tsclient.Up: tailscale up --login-server --authkey --hostname --accept-routes --accept-dns=false
  → tsclient.Status() 回显
```

`stop` 为逐级升级：SIGTERM → 等待 → SIGKILL，随后清理 socket 与 pid 文件（陈旧 socket 会阻塞下次
启动，这是参考脚本用 `kill-all` 单独兜底的原因）。

### 关键决策

- **守护进程 socket 必须显式用 `--socket` 传递**（编码期修正，见下）。参考脚本每次调用都
  `export TAILSCALE_SOCKET`，但实测 tailscale 1.92.3 的 CLI **不读该环境变量**——其唯一的 socket
  入口是全局 flag `--socket`（默认 `/var/run/tailscaled.socket`）。参考脚本能工作，真正靠的是它同时
  维护了 `/var/run/tailscaled.socket` 这个 legacy 符号链接。依赖符号链接意味着链接陈旧或缺失时命令会
  静默连到宿主机上另一个 tailscaled，是最难排查的一类故障。因此本设计在 `tsclient/socket.go` 中把
  `--socket=` 前置到**每一次**调用，并用单测断言；符号链接只为第三方直接执行 `tailscale` 的场景保留。
- **macOS 路径改写发生在用户覆盖之后**，而不是之前。顺序颠倒会让用户显式指定的 `/private/var/...`
  被二次改写。
- **`mode: client|gateway` + `advertiseRoutes` 的交叉校验**（gateway 必须非空、client 必须为空）
  是"单一代码路径"这一约束的落地点，写在 `config.Validate()` 里。
- **`provisioner: backend` 必须能通过配置校验**，仅在实际调用时报 `ErrNotImplemented`。这样服务端
  就绪前就可以先把配置写好。
- **`NodeConfig` 放 `internal/` 不放 `pkg/`**：后端契约未定，留出无痛改型的空间。

## 影响分析

- **对现有代码的影响**：无，全新仓库。
- **对现有数据的影响**：无。`tailscaled.state` 格式由官方二进制拥有，本项目只传路径。
- **对性能的影响**：`stp2p` 仅在命令执行期存活，非常驻；数据面性能完全由 `tailscaled` 决定，
  与参考脚本一致。
- **对安全的影响**：
  - 变更类命令需 root，攻击面等同参考脚本。
  - authkey 属敏感凭据：不落日志、不进仓库；仅提供 `.example` 占位；`check-no-secrets.sh` 拦截。
  - 参考仓库的 `.env` 与脚本中含明文有效 key，本仓不复制其值。

## 测试策略

- **单测（主体）**：`config` 分层优先级；`paths` 的 macOS 改写（表驱动，`GOOS=darwin` 下运行）；
  `binary` 查找顺序；`tsclient` 参数构造与 `--socket` 断言；`provision` 四种实现与选择器；
  `daemon` 用可注入的 runner 假实现覆盖「进程不出现」「socket 不出现」「重复 stop 幂等」。
- **集成测试**：`tsclient/testdata/status_running.json` fixture 往返解析，不需要真实 tailscale。
- **端到端（手工，本机 macOS arm64）**：与参考脚本交叉验证——
  `sudo /Users/chuck/vpn_macos_m1/tailscale-vpn.sh status` 与 `sudo bin/stp2p status`
  在守护进程状态、socket 路径、分配到的 IP 上必须一致。
- **Docker（Linux 宿主）**：client 与 gateway 两个 compose 均能拉起，
  `tailscale status --json | jq '.Peer[].PrimaryRoutes'` 验证网关路由已广告。

## 部署与迁移

- 无迁移。新项目、无存量节点需要改造。
- 部署即分发二进制 + `bin/` 下的官方二进制；Docker 侧为两份 compose。
- 配置变更：新增 `configs/config.example.yaml`；分层优先级为
  默认值 → 配置文件 → `/etc/tailscale/env.conf` → `./.tailscale.env` → `TAILSCALE_*` → CLI flag
  （前四层沿用参考脚本，最后一层为新增）。

## 开放问题

- Go module path 取 `github.com/structure-projects/structure-peer-to-peer` 为推测值，无 git remote
  可证实，需确认。
- Headscale 0.25 的 pre-auth key 语义（可复用 / 单次 / 过期 / ACL tag）未在服务端 config 中固定，
  `NodeConfig` 已预留 `Tags` 与 `Expiry` 字段承接。
- 管理后端的 `NodeConfig` 响应体最终形态未定，取决于 `structure-peer-to-peer-server` 的设计。
- Headscale 自带 OIDC 与门户 OAuth 是**两个不同的身份来源**，服务端仓库的 `CLAUDE.md` 已将其标为
  未决架构问题；Phase 2 接入前必须先定。
