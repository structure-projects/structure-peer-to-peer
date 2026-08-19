# 评审报告：2026-08-18-p2p-client-core-cli-docker

> ⚠️ **AI 自检**，不等于专家评审。本项目涉及安全（root 权限执行、私钥与
> pre-auth key、容器 capability），按 `expert-review` 的 L0 规则，**人类评审不可跳过**。
> 下面的结论只表示"AI 自检未发现未解决的 MUST fix"，不表示可免除人工复核。

| 字段 | 值 |
|---|---|
| 评审日期 | 2026-08-19 |
| 评审人 | AI 自检（两轮独立 review agent + 人工逐条核对源码） |
| 范围 | Phase 1 全量（首次提交，无 base commit 可 diff） |
| 结论 | ⚠️ 有条件通过 —— MUST fix 已全部修复；放行条件见文末 |

## 评审维度结论

| 维度 | 结论 | 依据 |
|---|---|---|
| 符合性 | ✅ | proposal 的 11 项任务全部落地；`provisioner: backend` 按设计仅在 `Fetch` 处失败 |
| 规范性 | ✅ | `cmd/` 只做装配；接口与实现分文件；viper/zap/testify；`golangci-lint v2.6.2` 0 issues |
| 测试覆盖 | ✅ | 总覆盖 88%+，各包 ≥86%；`provision`、`p2papi` 100% |
| 安全性 | ⚠️→✅ | 见下方已修复的 4 项安全问题；仍有 2 项待实机验证 |
| 性能 | ✅ | 无热路径；轮询间隔 200ms、上限可配 |
| 可读性 | ✅ | 注释只解释"为什么"，非 restate 代码 |

## MUST fix（必须修复）—— 全部已修复

- [x] **失败的 start 会遗留无人监管的 tailscaled**（`internal/daemon/supervisor_unix.go`）。
  原顺序为 `runner.Start → writePID → waitReady`，后两步任一失败（含 `waitReady` 期间
  Ctrl-C）都直接 return，刚拉起的 daemon 仍在运行并占用 socket，使下一次 start 必须先
  `kill-all`。
  **修复**：新增 `rollback(pid, cause)`，best-effort `terminate` + `cleanup` 后返回原始错误。
  之所以能安全地杀进程，是因为函数开头 `if current.Ready() { return }` 的提前返回保证这条路径
  只可能持有"自己刚启动的"pid，绝不会误杀既有健康 daemon。rollback 用
  `context.WithoutCancel` 脱离原 ctx——否则被取消的 ctx 会让 `waitExit` 立刻放弃、跳过
  SIGTERM 宽限期直接 SIGKILL。
  **测试**：socket 永不出现、ctx 取消、pid 文件不可写、进程已死 4 条路径。

- [x] **root 下会执行工作目录里的 `./tailscaled`**（`internal/binary/alongside.go`）。
  变更类命令要求 root，而解析顺序把 CWD 排在 `$PATH` 之前，因此
  `cd /tmp && sudo stp2p start` 会以 root 执行任何人都能写入的 `/tmp/tailscaled`。
  **修复**：`euid == 0` 时不再搜索 CWD 及 `CWD/bin`；错误信息说明这一点，避免变成"找不到但
  不知道为什么"。文档化的 `sudo bin/stp2p start` 不受影响——可执行文件所在目录仍是首选。

- [x] **`EnsureLegacySymlink` 会删掉别人的 socket**（`internal/daemon/supervisor_unix.go`）。
  原实现对 `/var/run/tailscaled.socket` 无条件 `os.Remove`。该路径正是系统安装版
  tailscaled 的**活动 socket**，以 root 删除它会切断那个 daemon 与其客户端的连接。
  **修复**：`os.Lstat` 后仅在"不存在"或"是符号链接"时才改写；其他类型直接报错拒绝。
  原先"替换普通文件"的测试改为断言拒绝。

- [x] **密钥扫描器漏掉本项目真实的 key 形态**（`scripts/check-no-secrets.sh`）。
  这是用户明确要求的安全控制项，但原有 4 条 pattern 只认 `tskey-` 前缀，而参考实现里
  Headscale 签发的是**48 位无前缀 hex**（已在 `/Users/chuck/vpn_macos_m1` 上核实长度与前缀，
  未打印明文）。写进 `configs/config.yaml` 的 `authKey:` 或 `configs/node.json` 的
  `"authKey"` 都不会被拦下。
  **修复**：改为按**字段名**匹配（`auth[-_]?key` + `:`/`=` + ≥24 位不透明值），并补 JWT、
  WireGuard base64 私钥两类形态；`tskey-` 阈值从 16 位降到 6 位，使 allowlist 真正发挥作用
  （原先大部分 allowlist 条目是死代码）。
  **验证**：yaml / json / env / JWT 四种形态的合成 key 全部被拦下；232 个受跟踪文件零误报。

## SHOULD fix（建议修复）—— 全部已修复

- [x] `Controller.Stop` 静默丢弃 `c.tailscale()` 的错误：二进制缺失时跳过 `Down`，节点仍
  注册在控制平面上却无任何提示。现改为 warn 日志，并有 observer 测试断言。
- [x] `tsclient` 的 socket 不变量只靠"调用方一定会传"维持：`withSocket("")` 会静默省略
  `--socket`，正是最难排查的那类 bug。现改为 `Client.check()` 直接拒绝空 socket，
  `withSocket` 无条件拼接。
- [x] legacy symlink 指向别处时 `debug` 不报问题：这正是"裸 `tailscale status` 与
  `stp2p status` 结论不一致"的原因。现加入 Problems 并给出 `fix-symlink` 指引。
- [x] `KillAll` / `FixSymlink` 不在 `pkg/p2papi.Service` 上：Phase 2 的 GUI 同样需要"活着但
  没有 socket"的恢复路径，等到那时再加就是破坏性契约变更。现已提升进接口。
- [x] compose 同时给了 `privileged: true` 和三个 capability，前者使后者形同虚设。已移除
  `privileged`，仅保留 `NET_ADMIN`/`SYS_MODULE`/`NET_RAW` + `/dev/net/tun`。
- [x] `backend_contract.md` 只写了"发送 `state`"却没写"必须校验"。已补 6 条 client 侧规范性
  要求（state 必须比对、verifier 一次性、listener 先绑定后开浏览器且只接一次、只绑
  127.0.0.1、code/token 不得进日志、id_token 必须验签）。
- [x] 单测把 `LegacySymlink` 指向真实 `/var/run/tailscaled.socket`，`Diagnose` 会读开发机的
  真实状态——装了 Tailscale 的机器上结果不同。已改为 `t.TempDir()`。

## 明确不修复（附理由）

- **`platformize` 在 darwin/linux 上返回 `error` 属于冗余**（review agent 提出）。
  不改：该签名必须与 `paths_unsupported.go` 保持一致，那里 Windows 分支正是靠返回 error 来
  "响亮地失败"。为省一个 `nil` 而让三个平台文件签名分叉，代价更大。
- **`cli.Up` 失败时也应回滚 daemon**（review agent 提出）。
  不改：`Up` 失败时 daemon 通常是健康的，而 `Start` 对"已在运行"是幂等的——此时 daemon 可能
  是别的会话起的。无条件回滚会杀掉一个健康 daemon，比留下一个未认证节点更糟。
  `stp2p debug` 会把 `NeedsLogin` 明确报出来，这是正确的收敛方式。
- **pid 文件权限 0o644 应收紧为 0o600**（review agent 提出）。
  不改：pid 不是机密，`/var/run/*.pid` 世界可读是惯例，而非 root 用户能读到 pid 恰好让
  `stp2p status`（不要求 root）能工作。收紧它只会让只读命令退化。

## NIT

- [ ] `waitReady` 的 10s 默认值沿用自参考脚本；冷启动的慢速 VM 可能不够。已通过
  `StartOptions.ReadyTimeout` 可注入，但尚未提到配置文件层。等出现实际 flake 再提升。
- [ ] `docker/README.md` 的 IP 转发说明只覆盖 systemd 系发行版的 `sysctl.d` 路径。

## 评审意见

代码与 proposal/design 的偏差集中在两处，且都是刻意的、已在文档中记录：`TAILSCALE_SOCKET`
环境变量改为 `--socket` flag（原设计照搬参考脚本，实测 tailscale 1.92.3 根本不读该变量），
以及 compose 去掉 `privileged`。两处都比原设计更正确。

四个 MUST fix 有一个共同特征：**都发生在"以 root 执行"这个边界上**——遗留 root 进程、执行
可写目录下的二进制、删除其他 daemon 的 socket、漏检真实形态的密钥。这与 Phase 2 的核心风险
（GUI 不能是 root，必须有特权 helper）是同一条线，建议在 Phase 2 的 proposal 里把"特权边界"
单列一节评审。

**建议合并，但放行需满足以下条件**（均需人类在真机执行，AI 无法代替）：

1. `sudo bin/stp2p start` → `status` → `stop` 在 macOS arm64 上跑通，并与
   `sudo /Users/chuck/vpn_macos_m1/tailscale-vpn.sh status` 在 daemon 状态、socket 路径、
   分配 IP 三项上一致。
2. `sudo STP2P_VERIFY_LIVE=1 TAILSCALE_AUTHKEY=... ./scripts/verify-phase1.sh` 通过
   （当前 2 项 skip 中的 live 一项）。
3. Linux 主机上 `docker compose up -d` 验证去掉 `privileged` 后 client 与 gateway 仍能建立
   TUN 设备并通告路由（当前开发机无 docker，compose 文件仅做静态校验）。
4. 人类评审本报告及 `internal/daemon/supervisor_unix.go`、`internal/binary/alongside.go`
   两个安全相关改动。

未满足 1–3 前，`changes/changelog/v0.1.0.md` 的 "Known limitations" 必须保留"与参考脚本的
实机交叉验证尚未执行"这一条。

## 质量门禁记录

| 检查 | 结果 |
|---|---|
| `gofmt -l .` | 无输出 |
| `go vet ./...` | 通过 |
| `make lint`（golangci-lint v2.6.2） | 0 issues |
| `make test`（`-race`） | 全部通过；总覆盖 88%+，最低包 86.7% |
| `./scripts/check-no-secrets.sh` | 232 个受跟踪文件零命中；4 种真实 key 形态负向测试全部拦下 |
| `make verify` | all checks passed（2 skipped：docker 缺失、live e2e 需 root+真 key） |
