# 变更提案：P2P 客户端核心 + CLI + Docker（Phase 1）

| 字段 | 值 |
|---|---|
| 提案 ID | 2026-08-18-p2p-client-core-cli-docker |
| 级别 | major |
| 创建日期 | 2026-08-18 |
| 创建人 | chuck |
| 状态 | coding |
| 优先级 | high |
| 关联 Issue | — |

## 需求描述

`structure-peer-to-peer` 是私有化 P2P 组网的**客户端**侧项目，底层驱动采用 Tailscale，控制面为自建
Headscale（位于兄弟仓库 `structure-peer-to-peer-server`，镜像固定 `headscale/headscale:0.25`）。

最终需要覆盖：桌面端（Windows / macOS / Ubuntu）、移动端、CLI、Docker。两种不同的配置获取模型：

- 桌面端 / 移动端：用户登录 IAM，再从服务端后台拉取配置（登录服务器、认证 key、路由）。
- CLI / Docker：只需配置 key，不需要登录，不访问后台。

本仓库当前为空仓（仅 `.gitignore` / `LICENSE` / `README.md` / `CLAUDE.md`），需从零规划并实现。

探索阶段确认的三个关键事实，决定了本次变更的范围：

1. **管理后端尚不存在。** `structure-peer-to-peer-server` 同为空仓，只有 Headscale 部署。因此
   "登录 IAM → 后台拉配置" 无法端到端实现，必须以**接口留口**的方式设计。
2. **已有可运行的参考实现。** `/Users/chuck/vpn_macos_m1/tailscale-vpn.sh`（约 700 行 bash）在
   macOS arm64 上已完整跑通。Phase 1 主要是将其忠实移植为 Go，保留其中沉淀的平台细节。
3. **客户端与网关只差一个参数。** `netclient` / `netgateway` 的 compose 文件除 `TS_EXTRA_ARGS`
   中的 `--advertise-routes` 外完全一致，必须保持为同一条代码路径。

## 目标

- 产出单一 Go 二进制 `stp2p`，负责：加载分层配置、解析并托管 `tailscaled` 守护进程、通过
  `tailscale` CLI 建立连接、输出机器可读状态。
- 在 macOS arm64 与 Linux/Docker 上**当天可运行、可验证**。
- 核心能力以 `pkg/p2papi` 暴露，保证 Phase 2 的 Tauri 桌面端可直接驱动同一核心，无需重写。
- 配置获取以 `Provisioner` 接口留口，自动拉取与手动设置 key 两条路径都成立。

## 非目标

- **不实现管理后端 API**（属 `structure-peer-to-peer-server` 职责）。
- **不实现 IAM/OAuth 登录流程**（Phase 2；本期仅留口并写明契约）。
- **不实现桌面 GUI、移动端**（Phase 2 / Phase 3）。
- **不支持 Windows**（POSIX 信号与 `/var` 路径不适用；随 Phase 2 桌面端引入）。
- **不构建自有 Docker 镜像**（官方镜像已够用，理由见 `design.md`）。
- 不做特权 helper 守护进程（Phase 2 桌面端需要时再做）。

## 影响范围

- **模块**：全新仓库，无既有代码受影响。
- **数据表**：无（客户端无持久化数据库；状态由 `tailscaled.state` 持有）。
- **接口**：新增 CLI 子命令 `start/stop/restart/status/ps/kill-all/fix-symlink/debug/version`，
  每个均支持 `--json`；新增 Go 包契约 `pkg/p2papi.Service`。
- **依赖服务**：Headscale 控制面（`https://api.network.structured.cn`）；未来依赖门户
  `structure-portal-center/structure-oauth` 与管理后端。
- **前端页面**：无（Phase 2）。

## 技术方案

采用「**打包并托管官方二进制**」方案：不嵌入 tsnet、不 fork tailscale，本项目代码是
`tailscale` / `tailscaled` 之上的**进程管理器 + 配置层**。

分层：

```
cmd/stp2p          仅装配与分发（禁止业务逻辑）
  └─ internal/controller    门面：Start/Stop/Restart/Status/Diagnose/FetchNodeConfig
       ├─ internal/config      分层配置加载 + 校验
       ├─ internal/paths       平台路径（macOS /var → /private/var）
       ├─ internal/binary      定位 tailscale / tailscaled
       ├─ internal/daemon      守护进程生命周期托管
       ├─ internal/tsclient    tailscale CLI 封装 + status --json 解析
       └─ internal/provision   Provisioner 接口 + manual/file/mock/backend
  └─ pkg/p2papi      对外稳定契约（Tauri / 移动端唯一可 import 的包）
```

详细设计与方案对比见 `design.md`。

## 风险点

- **`tailscale status --json` 字段随版本漂移** → 固定下载版本；只依赖 `BackendState` 与
  `TailscaleIPs`，自定义最小 DTO 而不 import `tailscale.com/ipn/ipnstate`。
- **macOS `/var` → `/private/var` 改写遗漏** → 参考脚本中最易出错处；用表驱动单测覆盖，
  取代原 `sed` 实现。
- **socket 漏设导致连到错误守护进程** → 集中在 `tsclient/socket.go`，每次调用前置 `--socket=`，
  并用单测断言每个子命令的首个参数都是该 flag。（实测 1.92.3 的 CLI 不读 `TAILSCALE_SOCKET`，
  参考脚本的 export 无效，其实际生效路径是 legacy 符号链接。）
- **守护进程启动 10s 轮询在慢速 VM 上不足** → 沿用参考脚本值；若出现 flake 改为可配置。
- **官方镜像 `tailscale/tailscale:latest` 会漂移** → 非开发环境固定 digest，并在
  `.env.example` 中注明。
- **Go module path 为推测值**（无 git remote）→ `go mod init` 前确认，事后修改是全仓 import 重写。
- **后端 DTO 可能与未来真实服务端不一致** → `NodeConfig` 刻意放在 `internal/` 而非 `pkg/`，
  可在 Tauri 消费者出现前自由调整。
- **参考配置中含明文有效 authkey** → 本仓只提供 `.example` 占位文件；
  `scripts/check-no-secrets.sh` 扫描并在 `make verify` 中拦截。

## 回滚预案

- 本期为全新仓库、无存量用户与数据，代码回滚即 `git revert` 或废弃 `feat-p2p-client-core` 分支。
- 运行时回滚：`stp2p` 不修改 Tailscale 状态格式，`tailscaled.state` 与官方客户端兼容；
  出现问题可直接退回参考脚本 `/Users/chuck/vpn_macos_m1/tailscale-vpn.sh` 操作同一节点。
- Docker 侧仅为 compose 文件，`docker compose down` 即回滚。
- 无数据库变更，无数据迁移，无需数据回滚。

## 验收标准

- [ ] 功能按需求描述工作（`stp2p start/status/stop` 在 macOS arm64 与参考脚本行为一致）
- [ ] 单元测试覆盖率 ≥ 80%
- [ ] 集成测试通过（`status --json` 对 fixture 往返解析）
- [ ] 通过 expert-review 评审
- [ ] CI 全部通过（`make lint && make test && make verify`）
- [ ] 部署验证通过（Docker client 与 gateway compose 均可拉起并上线节点）

## 任务清单

详见 `tasks.md`。

## 变更日志

完成后在 `changelog/v0.1.0.md` 中补条目。
