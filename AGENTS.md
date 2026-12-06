# mysshw — Project Analysis & AI Agent Guide

## 1. Project Overview

**mysshw** 是一个免费、开源的 SSH 命令行客户端工具，使用 Go 语言编写（Go 1.27+）。它是原 `sshw` 项目的现代化重写，将 YAML 配置升级为 TOML 格式，并引入了更清晰的包架构和更丰富的功能。

- **作者**: DenysGeng (cnphp@hotmail.com)
- **许可证**: MIT
- **仓库**: https://github.com/cnphpbb/mysshw
- **支持平台**: Linux, macOS, Windows

---

## 2. Tech Stack

| 类别 | 技术 | 用途 |
|------|------|------|
| 语言 | Go 1.27+ | 主开发语言 |
| 构建 | Mage (`github.com/magefile/mage`) | Go 风格的构建系统 |
| CLI框架 | Cobra (`github.com/spf13/cobra`) | 命令注册与参数解析 |
| 配置 | Viper (`github.com/spf13/viper`) + GuanceCloud TOML | 配置文件加载与解析 |
| TUI组件 | Charm Huh (`github.com/charmbracelet/huh`) | 交互式选择菜单 |
| 终端样式 | Lip Gloss (`github.com/charmbracelet/lipgloss`) | 彩色终端输出 |
| SSH协议 | `golang.org/x/crypto/ssh` | SSH 2.0 客户端实现 |
| S3 | MinIO (`github.com/minio/minio-go/v7`) | S3 配置同步 |
| WebDAV | `github.com/studio-b12/gowebdav` | WebDAV 配置同步 |
| 测试 | Testify (`github.com/stretchr/testify`) | 单元测试断言 |

---

## 3. Project Structure

```
mysshw/
├── main.go                    # 入口：设置版本信息，调用 cobra
├── mage.go                    # Mage 构建入口
├── magefile.go                # 构建/打包/测试/清理 任务
├── go.mod / go.sum            # Go 模块依赖
├── AGENTS.md                  # AI 代理指南（本文件）
├── readme.md / readme.zh.md   # 中英文文档
├── TODO.md                    # 项目待办列表
├── LICENSE                    # MIT 许可证
├── docker-compose.yml         # Docker 编译环境
├── .gitignore                 # Git 忽略规则
│
├── cmd/                       # CLI 命令层（Cobra）
│   ├── cobra_cmd.go           # 根命令：flag注册、子命令注册
│   ├── runssh_cmd.go          # 主交互循环：读取配置 → 选择节点 → SSH登录
│   ├── sync_cobra.go          # sync 命令：SCP/WebDAV/S3 上传下载
│   ├── sync_crypto.go         # sync 端到端加密：口令解析 + 加解密助手
│   ├── sync_backend.go        # SyncBackend 统一接口 (WebDAV/S3 字节级传输)
│   ├── version_cobra.go       # version 命令：打印版本信息
│   ├── yml_cmd.go             # yml 命令：sshw YAML → mysshw TOML 迁移
│   ├── init_cmd.go            # init 命令：首次运行向导
│   ├── list_cmd.go            # list 子命令：AI 友好的节点列表
│   ├── exec_cmd.go            # exec 子命令：非交互 SSH 命令执行
│   ├── copy_cmd.go            # copy 子命令：SCP 文件传输
│   ├── tunnel_cmd.go          # tunnel 子命令：本地/反向/SOCKS5 端口转发
│   ├── hostkey_cmd.go         # hostkey 子命令：known_hosts 管理
│   ├── completions_cmd.go     # completions 子命令：动态输出 CLI Schema (JSON)
│   ├── ping_cmd.go            # ping 子命令：TCP 连通性检测
│   ├── info_cmd.go            # info 子命令：远程系统信息收集
│   ├── hash_cmd.go            # hash 子命令：密码哈希生成/验证/pepper 生成
│   ├── encrypt_cmd.go         # encrypt 子命令：配置文件加密/解密
│   ├── config_check_cmd.go    # config check 子命令：关键配置项体检
│   ├── mcp_cmd.go             # mcp 子命令：MCP server (stdio)
│   ├── output.go              # -o plain|json 全局输出器
│   ├── errors.go              # BSD sysexits 退出码 + ExitError
│   ├── helpers.go             # 共享 helpers (duration 解析等)
│   └── messages.go            # 全局字符串常量
│
├── config/                    # 配置管理层
│   ├── config.go              # LoadViperConfig / LoadConfig 主入口
│   ├── config_check.go        # 关键配置项体检 (CheckConfigItems 等)
│   ├── env.go                 # ${VAR} / ${VAR:-default} 引用解析
│   ├── model_config.go        # 数据结构定义 + 默认TOML配置模板
│   ├── utils.go               # 路径解析（家目录、跨平台兼容）
│   ├── validated_config.go    # 配置校验（同步配置、节点、SSH参数）
│   ├── backup_config.go       # 配置文件自动备份与恢复
│   └── config_test.go         # 配置路径测试
│
├── ssh/                       # SSH 客户端层
│   ├── client.go              # SSH连接、Terminal会话、窗口自适应、KeepAlive
│   ├── cmd.go                 # 交互式节点选择（Huh TUI）
│   ├── messages.go            # SSH 相关字符串常量
│   └── client_test.go         # 路径展开测试
│
├── auth/                      # 认证方式层
│   └── auth.go                # 密码/密钥/密钥+口令/SSH Agent 认证
│
├── scp/                       # SCP 文件传输协议
│   ├── scp.go                 # 客户端工厂函数
│   ├── client.go              # 核心传输逻辑（上传/下载/超时）
│   ├── configured.go          # Builder 模式配置器
│   ├── protocol.go            # SCP 协议响应解析（OK/Warning/Error）
│   └── utils.go               # CopyN 辅助函数
│
├── s3/                        # S3 配置同步
│   └── client.go              # MinIO 客户端：上传/下载/列出/删除
│
├── webdav/                    # WebDAV 配置同步
│   └── client.go              # WebDAV 客户端：上传/下载/列出/删除
│
├── example/
│   └── mysshw.toml            # 示例配置文件
│
└── dist/                      # 构建输出目录（gitignored）
```

---

## 4. Architecture & Data Flow

### 4.1 主流程

```mermaid
flowchart TD
    A[main.go] -->|SetVersion| B[cmd.ExecuteCobra]
    B --> C{用户输入}
    C -->|无参数| D[RunSSH 交互模式]
    C -->|sync| E[Sync 同步命令]
    C -->|yml| F[YAML迁移命令]
    C -->|version| G[打印版本]
    
    D -->|1. 加载配置| H[config.LoadViperConfig]
    H -->|2. 校验配置| I[ValidateConfig]
    I -->|3. 选择节点组| J[ssh.Choose - Huh TUI]
    J -->|4. 选择SSH节点| K[ssh.Choose - Huh TUI]
    K -->|5. SSH登录| L[client.Login]
    L -->|6. 终端会话| M[Shell + stdin/stdout + Resize + KeepAlive]
    M -->|会话结束| N[回调返回主界面]
    N --> D
```

### 4.2 同步功能流程

```mermaid
flowchart TD
    A[sync命令] --> B{类型选择}
    B -->|scp| C[SCP客户端]
    B -->|webdav| D[WebDAV客户端]
    B -->|s3| E[S3客户端]
    
    C --> F{upload/down}
    D --> F
    E --> F
    F -->|upload| G[本地→远程]
    F -->|down| H[远程→本地]
```

### 4.3 配置加载流程

```mermaid
flowchart TD
    A[LoadViperConfig] --> B[解析路径 getConfigPath]
    B --> C[检查文件名有效性]
    C --> D[viper.ReadInConfig]
    D -->|成功| E[unmarshalAndValidateConfig]
    E --> F[viper.Unmarshal → Configs]
    F --> G[ValidateConfig]
    D -->|失败| H[backupConfigFile 备份旧配置]
    H --> I[writeConfigFile 生成默认配置]
```

---

## 5. 核心数据结构

| 结构体 | 文件 | 说明 |
|--------|------|------|
| `Configs` | `model_config.go` | 顶层配置：`cfg_dir` + `SyncInfo` + `[]Nodes` |
| `SyncInfo` | `model_config.go` | 同步配置：`type`, `remote_uri`, `remote_path`, 各协议子配置 |
| `SCPConfig` / `S3Config` / `WebDAVConfig` | `model_config.go` | 各协议的认证参数 |
| `Nodes` | `model_config.go` | 节点组：`groups` + `[]*SSHNode` |
| `SSHNode` | `model_config.go` | SSH节点：`name`, `alias`, `host`, `user`, `port`, `password`, `keypath`, `passphrase` |

**包间依赖关系**：

```
main → cmd → config, ssh
         cmd → config, ssh, scp, s3, webdav, auth
         ssh → config (huh, lipgloss)
         scp → auth (crypto/ssh)
         s3 → config (minio)
         webdav → config (gowebdav)
```

---

## 6. 关键路径分析

### 6.1 SSH 连接 (`ssh/client.go`)
- **认证顺序**: 密钥优先 → 密码 → 交互式键盘认证
- **密码为空时**: 提示用户手动输入
- **连接失败回退**: 若"无支持的认证方式"，提示输入密码重试
- **终端特性**: Raw模式、窗口大小自适应（每秒检测）、KeepAlive（10秒间隔）
- **会话退出**: 会话结束后回调 → 返回主界面（无限循环）

### 6.2 交互式选择 (`ssh/cmd.go`)
- 使用 `charmbracelet/huh` 实现两级菜单（组 → 节点）
- 支持返回上级（"返回上级"虚拟节点）
- Lip Gloss 着色：别名黄色、主机蓝色、父节点灰色

### 6.3 配置同步 (`cmd/sync_cobra.go` / `cmd/sync_backend.go` / `cmd/sync_crypto.go`)
- 三协议统一接口：`upload` / `down` 操作
- SCP 通过 SSH 通道传输
- WebDAV/S3 通过 `SyncBackend` 字节级接口 (`UploadBytes` / `DownloadBytes`)
- **端到端加密（默认开启）**：上传前 Argon2id + AES-256-GCM 加密，远程只存密文；
  下载后本地解密落盘（0600）。口令来源：env（默认 `MYSSHW_SYNC_PASSPHRASE`）> `[sync].passphrase`（`${VAR}`）> 交互输入
- 开关：`--encrypt=false`（关闭上传加密）、`--keep-encrypted`（下载后本地也保留密文）
- 本地配置本来就是密文 → 下载后保持密文（`--keep-encrypted=false` 可强制解密落盘）
- 解密失败不覆盖本地已有配置（SCP 先落临时文件，解密成功才替换）

### 6.4 YAML 迁移 (`cmd/yml_cmd.go`)
- 解析 `sshw` 的 YAML 格式
- 转换为 TOML 追加到当前配置文件
- 支持字段：name, alias, host, user, port, password, keypath, passphrase

### 6.5 跨平台兼容
- 路径处理统一将 `\` 替换为 `/`
- `~` 和 `$HOME` 路径展开
- Windows 终端 Raw 模式特殊处理（stdout fd 替代 stdin fd）
- Windows 退出不支持 Ctrl+D，改用 Ctrl+C

---

## 7. 构建与发布

### 7.1 Mage 任务

| 命令 | 说明 |
|------|------|
| `mage build` | 当前平台开发构建 |
| `mage pack` | 全平台交叉编译 + tar.gz/zip 打包 + checksum |
| `mage test` | 运行测试 + 覆盖率报告 |
| `mage clean` | 清理 dist/ |
| `mage version` | 打印版本信息 |
| `mage help` | 帮助信息 |

### 7.2 版本号
- 自动生成：`v{YY.MM.DD}` 格式（如 `v25.06.12`）
- 通过 `-ldflags` 注入：`Version`, `Build`(branch+commit), `BuildTime`
- 交叉编译目标：darwin/amd64, darwin/arm64, freebsd/amd64, freebsd/arm64, linux/amd64, linux/arm64, windows/amd64, windows/arm64

### 7.3 Docker 构建
```bash
docker compose -p base -f ./docker-compose.yml up -d
docker exec -it build_go bash
cd /app
mage build
```

### 7.4 GitHub Actions 发布流水线

`.github/workflows/release.yml`：tag 推送 → 交叉编译 8 平台 → 创建 GitHub Release。

| 触发方式 | 说明 |
|----------|------|
| `push` tag `v*` | 发版主路径（需先在 `main` 上提交 `changelog.${tag}.md`） |
| `push` 分支 `release/<tag>` | 为已存在、但发布时 workflow 尚未入库的 tag 补发 release |
| `workflow_dispatch` | Actions 页面手动触发，填入已有 tag 名 |

关键行为：

- **只打包发布，不跑测试**：测试由本地 `mage test` / `go test ./...` 负责（e2e 需 `-tags=e2e`）；流水线不拦截 PR
- **幂等**：release 已存在则整体跳过，不覆盖已发布产物
- **双 checkout**：tag 源码 → `src/`（编译用），`main` → `meta/`（取 changelog + 构建脚本）
- **构建**：`MYSISHW_VERSION=${tag} go run github.com/magefile/mage pack`（用 go.mod 里 pin 的 mage 版本，避免污染 module graph）
- **产物校验**：构建后断言归档数为 8（darwin/freebsd/linux × amd64/arm64 + windows × 2），不足即 fail
- **发布**：`gh release create ${tag} --verify-tag`，body = `changelog.${tag}.md`（去首行 H1）+ 运行时 sha1 checksum 段
- **权限 / 并发**：`contents: write`；同一 tag 串行执行，`cancel-in-progress: false`

> 手工发布备选方案（与流水线互为备份，同样幂等）：
> `MYSISHW_VERSION=${tag} mage pack && python3 scripts/publish_release.py ${tag}`

---

## 8. TODO / 未完成功能

| 优先级 | 功能 | 涉及包 |
|--------|------|--------|
| 低 | 主界面支持主题 | ssh/cmd.go |

## 8.1 已完成 ✅ MCP Server (Phase 1+2+3)

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `mcp` 子命令: stdio transport, 启动 MCP server | `cmd/mcp_cmd.go` |
| ✅ | `ssh_list_nodes` tool: 列出节点 (走 mysshw list -o json) | `cmd/mcp_cmd.go` |
| ✅ | `ssh_exec` tool: 执行命令 (走 mysshw exec -o json, 支持 alias 匹配) | `cmd/mcp_cmd.go` |
| ✅ | `ssh_copy` tool: SCP 传输 (走 mysshw copy -o json) | `cmd/mcp_cmd.go` |
| ✅ | `ssh_hostkey_list/show/remove/update/audit` tool: known_hosts 管理 | `cmd/mcp_cmd.go` |
| ✅ | `ssh_completions` tool: 动态 CLI schema 查询 | `cmd/mcp_cmd.go` |
| ✅ | 工具 schema 静态注册, 不暴露 password/passphrase/env 变量名 | `cmd/mcp_cmd.go` |
| ✅ | ExitError → MCP isError + 退出码透传 | `cmd/mcp_cmd.go::runSubcommandCaptured` |
| ✅ | 30+ 个单元测试 (tool schema + handler + alias/dry-run/error/state 隔离) | `cmd/mcp_cmd_test.go` |
| ✅ | 集成验证: JSON-RPC over stdio 端到端 (initialize / tools/list / tools/call) | 手工测试 |

## 8.2 已完成 ✅ ping 子命令

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `ping` 子命令: TCP 端口连通性检测 (不需 ICMP/root) | `cmd/ping_cmd.go` |
| ✅ | 单节点 / 批量 / 直接 host 三种入口 | `cmd/ping_cmd.go` |
| ✅ | JSON 输出: reachable/latency_ms/attempts/error | `cmd/ping_cmd.go` |
| ✅ | --node/--alias/--host 互斥 (MarkFlagsMutuallyExclusive) | `cmd/ping_cmd.go` |
| ✅ | 单元测试: 本地连接/超时/无效域名/count/JSON shape | `cmd/ping_cmd_test.go` |

## 8.3 已完成 ✅ info 子命令

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `info` 子命令: 远程节点系统信息收集 | `cmd/info_cmd.go` |
| ✅ | 字段: hostname/os/kernel/arch/cpu/memory/disk/uptime | `cmd/info_cmd.go` |
| ✅ | 跨平台: Linux (/proc) + macOS (sysctl) | `cmd/info_cmd.go` |
| ✅ | 并发采集 (10 条命令并行, semaphore 控制) | `cmd/info_cmd.go` |
| ✅ | 单元测试: humanDuration/humanBytes/parseBootTimeEpoch/JSON shape | `cmd/info_cmd_test.go` |

## 8.4 已完成 ✅ 加密功能 (Phase B + C)

### Phase B.1: bcrypt-pepper (字段级)
| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `encryption_algorithm` / `secret_key` schema 字段 (forward-compat) | `config/model_config.go` |
| ✅ | `config.HashPasswordWithPepper` / `VerifyPasswordWithPepper` | `config/password.go` |
| ✅ | `ssh/client.go::resolvePasswordForSSH` bcrypt-pepper 验证分支 | `ssh/client.go` |
| ✅ | `list -o json` 输出 `auth="bcrypt-pepper"` | `cmd/list_cmd.go` |
| ✅ | e2e 测试 (3 cases) | `ssh/e2e_test.go` |

### Phase B.3: mysshw hash 工具
| ✅ | `mysshw hash gen/verify/pepper` | `cmd/hash_cmd.go` |
| ✅ | `--algo` 支持 (bcrypt / bcrypt-pepper / argon2id 占位 / pbkdf2-sha256 占位) | `cmd/hash_cmd.go` |
| ✅ | 20 单元测试 | `cmd/hash_cmd_test.go` |

### Phase C: 文件级加密
| ✅ | `EncryptConfig` / `DecryptConfig` (Argon2id + AES-256-GCM) | `config/encrypt.go` |
| ✅ | `MSEC` magic 头自动检测 | `config/encrypt.go` |
| ✅ | `LoadViperConfig` 自动检测加密文件并 prompt passphrase | `config/config.go` |
| ✅ | `mysshw encrypt` / `mysshw encrypt decrypt` 子命令 | `cmd/encrypt_cmd.go` |
| ✅ | 34 单元 + 集成测试 (config 18 + cmd 12 + load 4) | `config/encrypt*_test.go`, `cmd/encrypt_cmd_test.go` |
| ✅ | example/mysshw.toml 增加文件级加密章节 | `example/mysshw.toml` |

## 8.5 已完成 ✅ config 子命令 (CRUD)

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `config` 父命令: list/get/add/remove/update/diff 6 子命令注册 | `cmd/config_cmd.go` |
| ✅ | `config list`: 列出节点 (--group 过滤, --format plain\|json) | `cmd/config_cmd.go` |
| ✅ | `config get <name|alias>`: 节点详情 (密码脱敏, 显示认证类别) | `cmd/config_cmd.go` |
| ✅ | `config add`: 新增节点 (全部字段, 唯一性校验, dry-run 默认) | `cmd/config_cmd.go` |
| ✅ | `config remove <name>`: 删除节点 (自动清空组, dry-run 默认) | `cmd/config_cmd.go` |
| ✅ | `config update <name>`: 增量修改 (只改指定 flag, 支持跨组迁移) | `cmd/config_cmd.go` |
| ✅ | `config diff <name> <name>`: 节点字段对比 (JSON 输出) | `cmd/config_cmd.go` |
| ✅ | 安全设计: dry-run 默认, atomic rewrite + backup, 密码不暴露 JSON | `cmd/config_cmd.go` |
| ✅ | 18+ 集成测试 (list/get/add/remove/update/diff + 完整 lifecycle) | `cmd/config_cmd_test.go` |

## 8.6 已完成 ✅ exec --follow/--stream (流式输出)

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `--follow`/`-f` flag 注册 + `runExecStream()` JSON 事件流 | `cmd/exec_cmd.go` |
| ✅ | `Executor.RunStream()` 单节点逐行 callback | `ssh/exec.go` |
| ✅ | `BatchExecutor.RunStream()` 多节点并发流 (StreamEvent handler) | `ssh/exec.go` |
| ✅ | StreamEvent 结构 (event/node/line/exit_code/duration/timestamp) | `ssh/exec.go` |
| ✅ | e2e 测试: 单节点流 + 多节点批量流 | `ssh/e2e_test.go` |
| ✅ | 事件 schema: start/stdout/stderr/exit/error 逐行 JSON, AI agent 可逐行 parse | `cmd/exec_cmd.go` |

## 8.7 已完成 ✅ export/import (配置可移植性)

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `export` 子命令: 导出节点到 JSON/TOML 可移植文件 | `cmd/export_cmd.go` |
| ✅ | `--group`/`--name` 筛选, `--format json|toml`, `--output` 文件输出 | `cmd/export_cmd.go` |
| ✅ | 密码字段自动替换为 `${IMPORTED}` 占位符 (防泄露) | `cmd/export_cmd.go` |
| ✅ | `import` 子命令: 从 JSON/TOML 文件批量导入节点 | `cmd/import_cmd.go` |
| ✅ | 格式自动检测 (.json 解析JSON, .toml 解析 TOML, 其他同时尝试) | `cmd/import_cmd.go` |
| ✅ | 支持 `[[nodes]]` 标准 TOML 格式 + 顶层数组格式 | `cmd/import_cmd.go` |
| ✅ | 安全: dry-run 默认, --confirm 才写, 重复检测 (skip/overwrite), 原子写+备份 | `cmd/import_cmd.go` |
| ✅ | `--group` 覆盖导入组, `--overwrite` 覆盖已有节点 | `cmd/import_cmd.go` |
| ✅ | 20+ 集成测试 (export JSON/TOML/筛选/文件, import dry-run/confirm/skip/overwrite/TOML/生命期) | `cmd/import_export_test.go` |

---

## 8.8 已完成 ✅ sync 端到端加密 (防远程被入侵后备份被拖走)

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | 上传默认加密 (Argon2id + AES-256-GCM), 远程只存密文 | `cmd/sync_crypto.go` |
| ✅ | 下载本地解密落盘 (0600), `--keep-encrypted` 可保留密文 | `cmd/sync_crypto.go` |
| ✅ | 口令解析: env (默认 `MYSSHW_SYNC_PASSPHRASE`) > `[sync].passphrase` (`${VAR}`) > 交互输入 | `cmd/sync_crypto.go::resolveSyncPassphrase` |
| ✅ | 上传时口令二次确认 (防打错), 口令不落盘/不进日志/不进命令行参数 | `cmd/sync_crypto.go` |
| ✅ | 幂等: 本地已是密文 (MSEC magic) 不做双重加密 | `cmd/sync_crypto.go::encryptForSync` |
| ✅ | 兼容旧版明文备份 (原样落地 + 告警) | `cmd/sync_crypto.go::decryptDownloaded` |
| ✅ | 解密失败不覆盖本地已有配置 (SCP 走临时文件) | `cmd/sync_cobra.go::downloadConfig` |
| ✅ | `SyncBackend` 字节级统一接口 (WebDAV/S3) | `cmd/sync_backend.go`、`webdav/client.go`、`s3/client.go` |
| ✅ | 配置字段: `[sync].encrypt` (bool) + `[sync].passphrase` (string) | `config/model_config.go` |
| ✅ | 30+ 单元测试 (口令优先级/幂等/往返/错误口令/选项优先级) | `cmd/sync_crypto_test.go`、`cmd/sync_backend_test.go` |
| ✅ | 文档: readme.md / readme.zh.md / example/mysshw.toml / TODO.md | — |

---

## 8.9 已完成 ✅ 配置关键项体检 (config check)

| 状态 | 任务 | 涉及文件 |
|------|------|---------|
| ✅ | `config check` 子命令: 关键配置项体检 (error/warn/info 三级) | `cmd/config_check_cmd.go` |
| ✅ | 启动自动检查: 每次加载配置后自动体检, 只报 warn/error, 写 stderr 不污染 stdout | `config/config.go::ReportConfigIssues` |
| ✅ | 节点项检查: 凭据缺失 / 明文密码 / name+alias 重复 / proxy 引用不存在 / strict_host_key_checking=false / 端口非法 / 密钥文件不存在 | `config/config_check.go::checkSSHNodeItems` |
| ✅ | sync 项检查: 协议类型合法性 + 各类型必填项 + **加密参数** (encrypt / passphrase) | `config/config_check.go::checkSyncItems` |
| ✅ | 加密字段检查: encryption_algorithm / secret_key↔bcrypt-pepper 配对 / cipher | `config/config_check.go::checkEncryptionItems` |
| ✅ | 文件权限检查 (建议 0600) | `config/config_check.go::CheckConfigFilePerm` |
| ✅ | sync 上传前 fail-fast 预检: 加密开启但无口令且非 TTY → 直接报错 (不挂起等输入) | `cmd/sync_crypto.go::checkSyncEncryptionConfigured` |
| ✅ | `${VAR}` / `${VAR:-default}` 引用解析下沉到 config 包 (config 不反向依赖 ssh) | `config/env.go` |
| ✅ | 单元测试 (config 43 + cmd 13) | `config/config_check_test.go`, `cmd/config_check_cmd_test.go`, `cmd/sync_check_test.go` |

**关键设计决策**:
- 启动检查只报 warn/error (info 级别如 "user 未配置用默认 root" 过于刷屏); 完整视图用 `mysshw config check`
- 体检报告走 stderr → `list -o json` / `mcp` (stdout 是 JSON-RPC) 不受影响
- 检查是**软检查**, 不阻断启动; 硬校验仍由 `config.ValidateConfig` 负责 (不通过直接 error)
- 缺凭据用 warn 而非 error: SSH Agent 也可能提供认证
- `config check` 用只读解析 (`config.ReadConfigOrEmpty`) 而非 `LoadViperConfig`, 避免检查时修改用户配置
- 口令来源检测: env (`MYSSHW_SYNC_PASSPHRASE`) > `[sync].passphrase`; 常量 `config.DefaultSyncPassphraseEnv` 定义在 config 包 (检查需感知 env)

> 安全默认值：上传加密默认开启（`--encrypt=false` 或 `encrypt = false` 可关闭）。
> 威胁模型：远程备份服务器被入侵 → 攻击者只能拿到密文 → 无口令无法离线破解。

---

## 9. 开发指南（AI 代理注意事项）

### 9.1 添加新命令
1. 在 `cmd/` 下创建文件，使用 `cobra.Command`
2. 在 `cmd/cobra_cmd.go` 的 `init()` 中用 `rootCmd.AddCommand()` 注册
3. 如需新配置字段，更新 `config/model_config.go` 的结构体

### 9.2 添加新的同步协议
1. 在根目录创建新包（如 `webdav/`, `s3/`）
2. 实现基于 `config.SyncInfo` 的客户端
3. 在 `config/validated_config.go` 添加类型校验
4. 在 `cmd/sync_cobra.go` 添加 case 分支

### 9.3 AI Agent 集成

mysshw 提供 **2 种 AI Agent 集成模式**，详见 `examples/`：

| 文档 | 模式 | 推荐度 |
|------|------|--------|
| `examples/mcp-integration.md` | MCP (stdio transport), 9 个工具 | **首选** |
| `examples/ai-agent.md` | CLI subprocess + `-o json` | 备选 |

**修改 AI 集成文档时**:
- MCP 工具定义变更 → 同步更新 `cmd/mcp_cmd.go` 描述 + `examples/mcp-integration.md`
- 子命令新增/改名 → 同时更新 `ai-agent.md` 中的 Python SDK 示例
- 退出码语义变更 → 同时更新 `mcp-integration.md` § 3.2 和 `ai-agent.md` § 2.1

### 9.4 配置变更
- 所有配置结构体在 `config/model_config.go`
- 默认配置模板也在同一文件 `DefaultTomlConfig` 常量
- 校验逻辑在 `config/validated_config.go`

### 9.4 跨平台注意事项
- 使用 `runtime.GOOS` 判断平台
- 统一路径分隔符为正斜杠 `/`
- 使用 `filepath.Join` 处理最终路径拼接
- Windows 终端特殊处理：stdout fd 用于 `term.GetSize`

### 9.5 测试
- 使用 `testify/assert` 写测试
- 测试文件与被测文件同包
- 命令：`mage test` 或 `go test -v ./...`

### 9.6 代码风格
- 注释：中文注释为主（因为作者是中文母语者）
- 错误处理：`fmt.Errorf("mysshw:: %v", err)` 格式
- 导出函数有英文注释，内部函数有中英文混合注释

### 9.7 Git Commit 规范

#### 提交频率
- AI 代理应当在完成一个**独立、可工作的功能点或修复**后进行提交，而非等待所有任务完成
- 避免堆积大量未提交的更改，每个提交应聚焦单一职责
- 不要擅自执行 `git commit`，除非用户明确要求

#### Commit Message 格式
- 使用中文编写（与项目注释语言保持一致）
- 建议使用如下类别前缀：

| 前缀 | 说明 | 示例 |
|------|------|------|
| `feat:` | 新功能 | `feat: 添加 WebDAV 配置同步支持` |
| `fix:` | 修复 Bug | `fix: 修复 Windows 平台路径解析错误` |
| `refactor:` | 代码重构 | `refactor: 重构 SSH 认证逻辑` |
| `docs:` | 文档变更 | `docs: 更新 README 使用说明` |
| `style:` | 代码格式/样式 | `style: 调整 import 顺序` |
| `test:` | 测试相关 | `test: 添加路径展开单元测试` |
| `chore:` | 构建/工具/依赖 | `chore: 升级 minio-go 依赖版本` |

#### 示例
```
feat: 新增 S3 配置文件同步功能

- 支持 MinIO / RustFS / 云平台 S3
- 实现上传、下载、列出、删除操作
- 配置校验支持 S3 类型参数检查
```

#### 禁止行为
- 禁止提交未完成的、会导致编译失败的代码
- 禁止提交包含敏感信息（密码、密钥、token 等）的文件
- 禁止提交 IDE/编辑器配置文件（`.idea/`, `*.swp`, `.vscode/` 等）
- 禁止提交大型二进制文件到仓库中

#### 分支工作流（重要）

本项目采用 **双分支** 模型，AI 代理与开发者必须遵守：

| 分支 | 用途 | 规则 |
|------|------|------|
| `gh-dev` | **开发分支**（日常开发都在这里进行） | 日常新功能/修复/重构全部提交到这里 |
| `main` | **发布分支**（只放已验证可发布的代码） | 只接受从 `gh-dev` 合入的变更；`main` 上的 `v*` tag 才是正式版本发布 |

**日常开发流程**：
```bash
git checkout gh-dev
git pull --no-rebase origin gh-dev     # 不要用 --rebase, 原因见下方说明
# ... 修改代码, 按 §9.7 规范提交 ...
git push origin gh-dev
```

**发布到 `main`**（需要正式发版时）：
```bash
git checkout main && git pull origin main
git merge gh-dev          # 或 --no-ff 保留 merge 记录
git push origin main
# 然后按 §9.7「Tag 与 Changelog 流程」打 tag + 写 changelog
```

**反向同步**（`main` 有新提交需要进 `gh-dev` 时）：
```bash
git checkout gh-dev
git merge main --no-ff -m "Merge branch 'main' into gh-dev"
git push origin gh-dev
```

**禁止行为**：
- ❌ 在 `main` 分支上直接开发/提交功能（`main` 只接收从 `gh-dev` 合入的变更）
- ❌ 在 `gh-dev` 上打 `vX.Y.Z` 格式的 tag（`v` 格式是 `main` 专用，见「分支与 Tag 分类」）
- ❌ 未合入 `gh-dev` 就直接推送 `main`

**注意**：`main` 与 `gh-dev` 存在双向合并时可能产生冲突，常见冲突点是 `ssh/client_test.go` 与 `webdav/client*.go`（两边都有改动）。解决冲突后必须跑 `go build ./... && go test ./...` 验证。

**不要用 `git pull --rebase`**：`gh-dev` 的历史里包含 merge commit（如 `Merge branch 'main' into gh-dev`），`--rebase` 会尝试把 merge 历史线性化并重放已合并过的提交，从而产生**虚假冲突**（实测：明明已是最新，却报 `ssh/client_test.go` 冲突并进入 detached HEAD）。一律用 `git pull --no-rebase`（或直接 `git pull`）。

#### Tag 与 Changelog 流程

每次发布新 tag 时 **必须** 生成对应的 `changelog.${tag}.md` 文档并提交：

1. **生成时机**：`git tag -a ${tag}` 之后立即生成，**先 commit changelog 再 push tag**
2. **文件名**：严格使用 `changelog.${tag}.md` 格式（如 `changelog.v26.06.13.2.md`）
3. **内容来源**：`git log ${prev_tag}..${new_tag} --oneline` 列出所有提交
4. **格式建议**：
   ```markdown
   # Changelog ${tag} (YYYY-MM-DD)

   > 简述本次发布的核心变化（1-2 句）

   ## ✨ 新功能
   - feat: ... (#PR)

   ## 🐛 修复
   - fix: ...

   ## 🔧 重构 / 🧪 测试 / 📝 文档 / 🏠 构建
   - ...

   ## 📊 统计
   - N 个 commit, +X / -Y 行
   - 新增 N 个测试用例
   ```
5. **commit 规范**：
   ```
   docs: 添加 ${tag} changelog
   ```
6. **推送顺序**：先 `git push origin gh-dev`，再 `git push origin ${tag}`
7. **changelog 文件永久入库**，作为发布历史档案（不放入 `.gitignore`）
8. **push tag 后自动发版**：`v*` tag 推送会触发 §7.4 的 GitHub Actions 发布流水线（交叉编译 8 平台 + 创建 GitHub Release）。
   前提是 `changelog.${tag}.md` 已经存在于 `main` — 流水线从 `main` 读取 changelog，缺失会直接失败。
   流水线幂等：release 已存在则跳过；需要重发时先删掉已有 release，或用 `scripts/publish_release.py` 手工补传。

反面例子：直接 `git tag && git push --tags`，不写 changelog — **禁止**。

#### 分支与 Tag 分类

**只有 `main` 分支上的 tag 才是「版本发布」**。其他分支的 tag 允许但**不是**版本发布。

| 分支 | 允许打 tag? | 视为版本发布? | 必须 changelog? | 格式要求 |
|------|:-----------:|:--------------:|:---------------:|---------|
| `main` | ✅ | ✅ 是 | ✅ 必须 | 语义化版本 (e.g. `v26.06.13.2`) |
| `gh-dev` / 其他 | ✅ | ❌ 否 | ❌ 不需要 | 自由 (e.g. `snapshot-2026-06-13`, `rc-1`, `feature-x-v0.1`) |

**非 main 分支 tag 的用途示例**：
- 标记开发进度：`gh-dev` 上 `git tag snapshot-2026-06-13` 用于回溯
- 预发布：`feature-x` 上 `git tag rc-1` 给测试团队用
- 内部里程碑：`git tag milestone-M3` 标记阶段完成

**禁止**：
- ❌ 在 `gh-dev` 等非主分支打 `vX.Y.Z` 格式的 tag — 会误导用户以为是正式发布
- ❌ 把非主分支 tag 推到公开远端并写 changelog — 浪费审计精力
- ❌ 删除 main 分支的 tag 后重新打（应使用新版本号）

**反面例子**：
- `git checkout gh-dev && git tag v26.07.0 && git push --tags` — 错误，v 格式是 main 专用
- 正确做法：合并到 main → 在 main 上打 `v26.07.0` → 写 changelog
