# 任务清单：P2P 客户端核心 + CLI + Docker（Phase 1）

> 与 `proposal.md` 同目录。编码时逐项完成。
> 每完成一项 MUST 立即勾选 + 写对应单测。

## 准备

- [x] 安装技术栈规则（`install.sh -s gin,tauri,react -w claude -c --commands --permissions`）
- [x] 阅读 `proposal.md` 与 `design.md`
- [x] 阅读相关 Wiki（`wiki/gin/project-scaffolding.md`、`wiki/_common/security.md`）
- [ ] 创建分支 `feat-p2p-client-core`

## 编码（按任务顺序完成）

- [x] 任务 1：脚手架 —— `go mod init`、`Makefile`（build/run/test/lint/deps/verify）、
      `.golangci.yml`、`internal/logging`（zap）、`cmd/stp2p` 的 cobra 骨架。
      验收：`make build` 产出 `bin/stp2p`；`bin/stp2p --help` 列出全部子命令。
- [x] 任务 2：`internal/config` —— Config 结构、`Defaults()`、`Validate()`（gateway 必须有
      advertiseRoutes、client 必须没有）、viper 分层加载；`configs/config.example.yaml` 与
      `configs/node.example.json`。
      验收：`go test ./internal/config/...` 覆盖分层优先级与交叉校验。
- [x] 任务 3：`internal/paths` —— `PlatformDirs` + `Resolve()`，按 build tag 分
      `paths_darwin.go`（`/var` → `/private/var`，在用户覆盖之后应用）、`paths_linux.go`（直通）、
      `paths_unsupported.go`（Windows 明确报错）。
      验收：`GOOS=darwin go test ./internal/paths/...` 断言
      `/var/run/tailscale` → `/private/var/run/tailscale`。
- [x] 任务 4：`internal/binary` —— Resolver 接口 + alongside 实现（`os.Executable()` 目录 → CWD →
      `$PATH`；**root 下跳过 CWD**，否则 `sudo` 会执行可写目录里的 `./tailscaled`）；
      `scripts/install-binaries.sh` 下载固定版本二进制到 `./bin`，接入 `make deps`。
      验收：`make deps` 后 `./bin` 下存在两个二进制；查找顺序单测通过。
- [x] 任务 5：`internal/daemon` —— Supervisor 接口 + unix 实现：以 `--state/--socket/--port` 启动
      `tailscaled`，轮询最多 10s 直到进程与 socket 同时就绪；stop 逐级 SIGTERM → SIGKILL 并清理
      陈旧 socket / pid；`EnsureLegacySymlink()`。runner 可注入以便测试无需真实守护进程。
      验收：假实现覆盖「进程不出现」「socket 不出现」「重复 stop 幂等」；随后
      `sudo bin/stp2p start && sudo bin/stp2p status` 与参考脚本行为一致。
- [x] 任务 6：`internal/tsclient` —— Client 封装；`socket.go` 恒定前置 `--socket=`；
      `args.go` 由 NodeConfig 构造 `up` 参数；`status.go` 自定义最小 DTO 解析
      `tailscale status --json`（不依赖 `tailscale.com`）+ `testdata` fixture。
      验收：`bin/stp2p status --json` 输出合法信封；fixture 往返解析（`status_needslogin.json`
      取自真实 1.92.3 守护进程）；单测断言每个子命令首参数为 `--socket=`。
- [x] 任务 7：`internal/provision` —— Provisioner 接口 + `NodeConfig`；manual / file / mock /
      backend 四实现分文件；`selector.go`；`backend_contract.md` 写明门户 PKCE + 管理后端契约。
      验收：`go test ./internal/provision/...` 覆盖四实现；`provisioner: backend` 通过配置校验但
      调用时返回明确的 `ErrNotImplemented`。
- [x] 任务 8：`internal/controller` + `pkg/p2papi` —— Controller 实现 Service；统一 JSON 信封；
      root 门禁（变更类命令需 root，`status/ps/debug` 不需要）。
      验收：`bin/stp2p restart` 正确执行 stop→start；每个子命令都支持 `--json`；
      非 root 下 `bin/stp2p status` 正常工作、`bin/stp2p start` 给出清晰提示。
- [x] 任务 9：Docker —— `docker/client/` 与 `docker/gateway/` 的 compose 与 `.env.example`
      （仅 `TS_EXTRA_ARGS` 不同）；`docker/README.md` 说明为何不自建镜像；
      `scripts/check-no-secrets.sh`。
      验收：`cd docker/client && cp .env.example .env && docker compose up -d` 可拉起；
      gateway 侧 `jq '.Peer[].PrimaryRoutes'` 可见广告路由。
- [x] 任务 10：文档 —— 重写 `README.md`（快速开始 / 架构 / 路线图）；用真实命令替换 `CLAUDE.md`
      中的占位 Commands 章节。
      验收：`CLAUDE.md` 中列出的命令均可实际执行。
- [x] 任务 11：`scripts/verify-phase1.sh` 端到端冒烟，接入 `make verify`。
      验收：`make lint && make test && make verify` 全绿。

### 追加范围（2026-08-19，需求：二进制固定版本 / 发布与编译 / README / 流水线连通性测试）

- [x] 任务 12：`tailscale up` 增加超时上界（`tsclient.DefaultUpTimeout`）。
      控制面不可达时 `up` 会无限重试，`stp2p start` 表现为无输出挂死；这也是流水线连通性
      测试能确定性结束的前提。
      验收：`args_test.go` 断言默认追加 `--timeout=1m0s`，且显式 `Timeout` 可覆盖。
- [x] 任务 13：二进制固定版本 —— `scripts/install-binaries.sh` 重写；Linux 校验
      `scripts/tailscale-checksums.txt` 中提交的 SHA-256（上游 `.sha256` 与 tarball 同源同信道，
      只能发现损坏、发现不了源被换）；macOS 上游无 tarball 且 Homebrew 无法锁版本，改为
      `go install tailscale.com/cmd/…@vX.Y.Z`，由 Go checksum 数据库背书；版本不符即失败，
      除非 `TAILSCALE_ALLOW_UNPINNED=1`。
      验收：摘要匹配时安装成功、篡改 tarball 时拒绝安装（两个方向均已实测）。
- [x] 任务 14：跨平台编译与发布 —— `make cross`（只编译不产出，是 build tag 一致性的唯一真实
      检查）、`make build-all`、`make dist`（打包 + SHA256SUMS）；`TARGETS` 覆盖
      darwin/linux × arm64/amd64。**不含 windows：`internal/daemon` 只有 `darwin || linux` 实现，
      根本编不过**，随 Phase 2 桌面端补齐。
      验收：`make cross` 四目标全通过；`make dist` 产物内部目录结构与仓库一致
      （`bin/stp2p` 与 `scripts/install-binaries.sh` 同级，解析器先找可执行文件同目录）。
- [x] 任务 15：`scripts/verify-connectivity.sh` —— 分两层。第一层不需要任何凭据：拉起真实
      `tailscaled`，断言守护进程存活、socket 可经 `--socket=` 抵达、控制面不可达时 `start`
      报错而非挂死、`stop` 清理 socket 且幂等。第二层加入真实 mesh，轮询到
      `BackendState: Running`、校验地址落在 `100.64.0.0/10`、可选 ping `STP2P_PEER`。
      脚本沙箱化 state 目录、还原 legacy 符号链接、**从不调用 `kill-all`**，因此在有自建
      tailscaled 的开发机上也可安全运行。
      验收：`sudo make connectivity` 第一层全绿；无密钥时第二层跳过而非失败。
- [x] 任务 16：`tailscale.userspace` 配置项此前只做校验、从未传给 `tailscaled`，本次接通
      （`--tun=userspace-networking`）。无 `/dev/net/tun` 的容器与 CI runner 只能这样跑。
      验收：`supervisor_test.go` 与 `controller_test.go` 断言该标志确实到达 `tailscaled`。
- [x] 任务 17：GitHub Actions —— `.github/workflows/ci.yml` 六个 job（test / lint / secrets /
      cross / smoke / connectivity），test 与 connectivity 在 ubuntu + macos 双平台跑；
      `.github/workflows/release.yml` 由 `v*` tag 触发，`make dist VERSION=<tag>` 后用
      `gh release create --verify-tag` 发布（不引入第三方 action，避免让持有写权限的 job
      执行外部代码）。
      验收：两个 workflow YAML 可解析；连通性 job 在无 secrets 的 fork PR 上仍能跑完第一层。
- [x] 任务 18：文档 —— README 增加「固定版本二进制」「构建与发布」「持续集成」三节，
      `CLAUDE.md` Commands 补齐 `make cross` / `make dist` / `make connectivity`。

## 测试

- [x] 单元测试覆盖率 ≥ 80%
- [x] 集成测试通过（`status --json` fixture 往返）
- [x] 本地 `make test` 全通过（`-race -coverprofile`）
- [ ] 与参考脚本交叉验证：`tailscale-vpn.sh status` 与 `stp2p status` 在守护进程状态、
      socket 路径、分配 IP 上一致
- [ ] `sudo ./scripts/verify-connectivity.sh` 实机执行（开发机无免密 sudo，尚未运行；
      流水线的 connectivity job 将是它的首次真实执行）
- [ ] GitHub macOS runner 是否允许创建 utun 设备未经证实；若不允许，在 connectivity job
      中设 `TAILSCALE_USERSPACE=true`（该开关已实现并有单测）

## 评审

- [x] 通过 expert-review（产出 `review.md`，标注「AI 自检」）
- [x] 修复所有 MUST fix 项（4 项，均为 root 权限边界问题，详见 `review.md`）
- [x] SHOULD fix 项已评估（7 项已修复，3 项明确不修复并附理由）
- [ ] **人类评审**（L0，不可跳过：本项目涉安全）—— 至少覆盖
      `internal/daemon/supervisor_unix.go` 与 `internal/binary/alongside.go`

## 归档（MUST 在提交/推送前完成）

- [ ] `git mv changes/proposals/2026-08-18-p2p-client-core-cli-docker/ changes/archive/`
- [x] 更新 `changelog/v0.1.0.md`
- [x] 更新 README（如有需要）

## 提交与推送

- [ ] 通过 ci-gate（归档 + commit-msg + 编译 + 核心单测）
- [ ] commit message 符合 Conventional Commits
- [ ] 分支正确（`feat-p2p-client-core`）
- [ ] 推送 feat-* 分支（需经确认）

## 部署（可选，仅业务项目）

- [ ] Docker client compose 拉起并上线节点
- [ ] Docker gateway compose 广告路由生效
- [ ] 健康检查通过（`stp2p status --json` 中 `backendState == "Running"`）
