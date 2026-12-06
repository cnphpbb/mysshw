# mysshw 运行时审计（内部核查 B 子集）

> 范围：交互菜单 vs 命令行、能力缺口、Windows 原生限制、构建与分发、TODO.md 相关条目。
> 工作目录：`D:\mydata\cnphpbb\6t7git\mysshw`（只读审计，未修改源码，未执行 git 提交/推送）。
> 审计时间：2026-12-05。审计对象：工作区当前代码（`go.mod` 声明 `go 1.27.0`）。
> 证据格式：`相对路径:行号`。外部依赖行为引用 Go module cache：`C:\Users\cnphp\go\pkg\mod\github.com\charmbracelet\huh@v1.0.0\...`（下称 `huh@1.0.0`）。

## 0. 方法与限制

| 项 | 说明 |
|---|---|
| 已做 | 逐文件阅读 `ssh/cmd.go`、`cmd/runssh_cmd.go`、`cmd/cobra_cmd.go`、`ssh/client.go`、`ssh/hostkey.go`、`ssh/exec.go`、`ssh/proxy.go`、`config/config.go`、`config/utils.go`、`config/model_config.go`、`cmd/copy_cmd.go`、`cmd/table.go`、`cmd/init_cmd.go`、`cmd/output.go`、`go.mod`、`readme.zh.md`、`TODO.md`、`scripts/publish_release.py`、`.gitignore`；全仓 `grep`（关键词见各条）；`huh@1.0.0` 源码核对；`glob` 目录盘点 |
| 未做 | **无法编译或运行验证**：`go` 在本沙箱不可执行（`Program 'go.exe' failed to run: Access to the path '\\.\pipe\LOCAL\dotnet_...' is denied`）。所有「实际观感/实际报错」类结论标为**推断** |
| 未做 | 未联网核对 GitHub Releases 实际产物、未核对原 sshw 仓库（属任务 A）。凡涉及「sshw 有而 mysshw 无」的对比一律标**推断/待任务 A 确认** |
| 假设 | 规划模型给出的三条假设（缺失判断以当前代码为准、无法证实写「未找到证据」、Windows 限制按运行时限制理解、输出中文 UTF-8）**均未被本次审计推翻**，按原假设执行 |

---

## 1. 交互菜单 vs 命令行

| # | 结论 | 证据（file:line） | 事实/推断 |
|---|---|---|---|
| 1.1 | 默认启动 = 两级 huh 菜单（先选主机组、再选主机），无参数即进入；会话结束自动回主菜单并无限循环 | `cmd/cobra_cmd.go:40-78`（根命令 `Run` → `RunSSH(cmd.Context())`，:77）；`cmd/runssh_cmd.go:18-59`（:21 `config.LoadViperConfig` 只加载一次；:42-59 `for { fmt.Print(GlobalScreenClearingStr); node := ssh.Choose(config.CFG); ... client.Login(cb) }`）；`ssh/cmd.go:31-118`（组选择 :45-55；节点选择 :95-105；虚拟「返回上级」项 :69、:114-116）；`cmd/messages.go:4` | 事实 |
| 1.2 | **没有「按节点名直接进交互 shell」的命令**：`Login`/`session.Shell()` 只有菜单路径可达；19 个已注册子命令中无 `connect`/`ssh` | `cmd/runssh_cmd.go:51-54`（唯一 `ssh.NewClient(node)` + `client.Login`）；`ssh/client.go:399`（唯一 `session.Shell()`）；`rootCmd.AddCommand` 全部 19 处：`cmd/cobra_cmd.go:169-171`、`cmd/config_cmd.go:130`、`cmd/copy_cmd.go:106`、`cmd/encrypt_cmd.go:82`、`cmd/exec_cmd.go:121`、`cmd/export_cmd.go:102`、`cmd/hash_cmd.go:95`、`cmd/hostkey_cmd.go:179`、`cmd/import_cmd.go:78`、`cmd/info_cmd.go:119`、`cmd/init_cmd.go:41`、`cmd/list_cmd.go:49`、`cmd/mcp_cmd.go:85`、`cmd/tunnel_cmd.go:117`、`cmd/ping_cmd.go:115`、`cmd/completions_cmd.go:70` | 事实 |
| 1.3 | 菜单固定两级，单组/单节点也无法跳过；节点列表首位插入「返回上级」虚拟节点（选中后递归重进组菜单） | `ssh/cmd.go:45-55`、`:69`（`&config.SSHNode{Name: NodeParentName, Alias: NodeParentAlias}`）、`:114-116`（`return Choose(trees)`）；`ssh/messages.go:8-9` | 事实 |
| 1.4 | 菜单搜索：huh `Select` 默认 `filtering: false`，但 `keymap.Filter`（`/`）默认启用，按 `/` 可进入过滤；匹配为**大小写不敏感子串**，非模糊 | `huh@1.0.0/field_select.go:66-83`（`filtering: false`）、`:402-404`（`case key.Matches(msg, s.keymap.Filter): s.setFiltering(true)`）、`:494-503`（`s.filterFunc(option.Key)`）、`:698-701`（`strings.Contains(strings.ToLower(option), strings.ToLower(s.filter.Value()))`）；`huh@1.0.0/keymap.go:147`（`Filter: key.NewBinding(key.WithKeys("/"))`） | 事实 |
| 1.5 | 过滤对象是 `option.Key`，而 mysshw 传入的 Key **含 lipgloss ANSI 颜色码**且被颜色分段 → 跨颜色段的连续串（如 `user@host`、`name(alias)`）匹配不到 | `ssh/cmd.go:77`（`parentStyle.Render`）、`:80`（`yellowStyle.Render("("+node.Alias+")")`）、`:85-87`（`blueStyle.Render(node.User+"@")` + `blueStyle.Render(node.Host)`）、`:91`（`huh.NewOption(name, i)`）；`huh@1.0.0/field_select.go:499` | 机制=事实；「实际搜不到」=推断（需实机验证） |
| 1.6 | 代码中**没有显式开启** `.Filtering(true)`，与 TODO 记录的「主界面支持搜索 ✅」存在偏差（实际依赖 huh 默认 `/` 键位） | 全仓 `grep -include *.go 'Filtering'` → mysshw 代码 0 命中（仅 huh 自身定义）；`TODO.md:81`（`✅ 主界面支持搜索 | ssh/cmd.go (huh Filter)`） | 事实 |
| 1.7 | 菜单**不设高度/分页**：未调用 `.Height()`；huh 在 `height<=0` 时把 viewport 高度设为全部选项行数 → 节点多时整表渲染 | `ssh/cmd.go:45-55`、`:95-105`（无 `Height`）；`huh@1.0.0/field_select.go:526-532`（`if s.height <= 0 { v,_,_ := s.optionsView(); s.viewport.Height = lipgloss.Height(v) }`） | 机制=事实；「超出终端高度/观感差」=推断 |
| 1.8 | 键盘：支持 `↑/k/ctrl+p`、`↓/j/ctrl+n`、`home/g`、`end/G`、`ctrl+u`/`ctrl+d` 半页；**退出只有 `ctrl+c`**（`esc` 仅在 filtering 时生效）；**不绑定 `q`/`Q`** | `huh@1.0.0/keymap.go:109`（`Quit: key.NewBinding(key.WithKeys("ctrl+c"))`）、`:143-153`、`:127-128`；`cmd/runssh_cmd.go` 与 `ssh/cmd.go` 全文无 `q`/`Q` 处理 | 事实 |
| 1.9 | 文档/TODO 承诺的 `q`/`Q` 退出**未实现**：`TODO.md:79` 标 ✅，`readme.zh.md:70` 还让 Windows 用户「输入 `q | Q`」 | `TODO.md:79`；`readme.zh.md:70`；代码侧 0 命中（见 1.8） | 事实（文档 vs 代码不一致） |
| 1.10 | 交互路径**不可管道化/不可脚本化**：表单用 bubbletea 默认 `os.Stdin`/`os.Stdout`，未设 `WithInput/WithOutput`，未用 `RunAccessible`（无障碍/纯文本模式） | `huh@1.0.0/form.go:672-673`（`cmp.Or[io.Writer](f.output, os.Stdout)`、`cmp.Or[io.Reader](f.input, os.Stdin)`）、`:689`（`tea.NewProgram(f, f.teaOptions...).Run()`）；`ssh/cmd.go:55`、`:105`（裸 `form.Run()`）；`cmd/init_cmd.go:118,130,165,185,206,246` | 事实 |
| 1.11 | 表单错误被静默吞掉：`ssh/messages.go:12` 的 `errFormRunError = "interrupted"` 与 huh v1 的 `ErrUserAborted = "user aborted"` 不匹配 → 取消/失败都返回 `nil`，主循环打印「Received termination signal...」后 `return`（**退出码 0**）；「Operation cancelled」成死代码 | `ssh/messages.go:12`；`huh@1.0.0/form.go:51`（`var ErrUserAborted = errors.New("user aborted")`）；`ssh/cmd.go:57-58`、`:107-108`（`if err.Error() == errFormRunError`）；`cmd/runssh_cmd.go:46-50`；`cmd/messages.go:10` | 事实（错误匹配失效）；「非 TTY 下静默退出 0」=推断 |
| 1.12 | 首次运行额外强制交互：仅当 `IsFirstRun() && isTerminalStdout()` 才显示 What's New + 4 步向导，且向导结束后**不进入菜单**，要求重启；向导内多处 `fmt.Scanln` 等待回车 | `cmd/cobra_cmd.go:60-74`；`cmd/init_cmd.go:48-99`（:61 `Overwrite? [y/N]`、:96-97 `Press Enter to exit`）、`:103-259`（4 步）、`:301-321`（`showWhatsNew` 硬编码 9 条更新文案，含「Docker 镜像 (~21 MB): 解决 Windows 兼容性问题」） | 事实 |
| 1.13 | 非交互子命令齐全且机器可读：`-o plain\|json` 全局输出器 + BSD sysexits 退出码；`exec`（`--node/--alias/--host/-u/-p`、`--timeout` 默认 30s、`--parallel` 默认 10、`--no-pty`、`--stop-on-error`、`--dry-run`、`-f/--follow` 流式 JSON）、`list`（`--group/--search`）、`copy`、`tunnel local/reverse/dynamic`、`ping`、`info`、`hostkey`、`config` CRUD、`export/import`、`hash`、`encrypt`、`mcp`、`completions` | `cmd/output.go:25-28`、`:53-74`；`cmd/errors.go`；`cmd/exec_cmd.go:43-122`、`:194-198`；`cmd/list_cmd.go:27-50`、`:56-66`（JSON 永不含 password）；`cmd/copy_cmd.go:33-107`；`cmd/tunnel_cmd.go:28-118`；`cmd/ping_cmd.go:115`；`cmd/info_cmd.go:119`；`cmd/hostkey_cmd.go:179`；`cmd/completions_cmd.go:70`；`cmd/mcp_cmd.go:85` | 事实 |
| 1.14 | plain 表格列宽按**字节**计算（`len(cell)` + `%-*s`）→ 中文/CJK 组名、别名会错位 | `cmd/table.go:47`（`len(cell)`）、`:56`（`fmt.Sprintf("%%-%ds", w)`）、`:58`（列间隔固定 2 空格） | 事实 |
| 1.15 | `--cfg` 目标文件名必须以 `mysshw.toml` 或 `mysshw` 结尾，否则直接报错 → `readme.zh.md:514` 的 `--cfg /path/to/custom/config.toml` 示例**会被拒绝**；旧 sshw 的 `~/.sshw.yml` 之类路径无法直接用 `--cfg` 指向 | `config/config.go:158-160`（`if !strings.HasSuffix(lower(file),"mysshw.toml") && !strings.HasSuffix(lower(file),"mysshw") { return fmt.Errorf("mysshw:: The configuration file must be named ...") }`）；`readme.zh.md:514`、`:1209` | 事实 |
| 1.16 | 每次进菜单前硬清屏（硬编码 ANSI `\033[H\033[2J`），会抹掉终端 scrollback；旧 Windows 控制台可能输出乱码 | `cmd/messages.go:5`；`cmd/runssh_cmd.go:43`、`:56` | 清屏=事实；乱码=推断 |
| 1.17 | Windows/Unix 退出提示字符串完全相同，Windows 特化文案是死代码 | `cmd/messages.go:6-7`；`cmd/runssh_cmd.go:75-81` | 事实 |

---

## 2. sshw 常见能力在 mysshw 中的缺失/变弱（逐项）

> 「缺失」一律按「在 X 范围内用 Y 关键词未找到实现」表述，不断言绝对缺失。

| # | 能力 | 结论 | 证据（file:line） | 事实/推断 |
|---|---|---|---|---|
| 2.1 | 跳板机 / ProxyJump | **支持**：`proxy` 字段指向同配置另一节点，多跳链 ≤6 节点（含 target）+ 环引用检测 + 失败清理；但 `model_config.go` 注释仍写「当前实现仅支持单跳」→ 注释过期。要求每跳 sshd `AllowTcpForwarding yes` | `config/model_config.go:266-270`（`Proxy string \`toml:"proxy,omitempty"\``，:269 过期注释）；`ssh/proxy.go:14-18`（`MaxProxyChainLen = 6`）、`:27-56`（`resolveProxyChain`，:36-38 超深报错、:46 环检测）、`:110-190`（`dialViaProxyChain`/`closeTransports`）；`readme.zh.md:758-813`（:791-803 `AllowTcpForwarding` 强约束） | 事实 |
| 2.2 | ProxyCommand / `~/.ssh/config` | **未找到实现**：全仓 `*.go` grep `ProxyCommand\|ssh_config\|\.ssh/config\|IdentityAgent` → 仅命中 `ssh/sync_auth.go:65-83`（`AgentAuthMethod`）与 `auth/auth.go:73`（`agent.NewClient`），无 ProxyCommand / ssh_config 读取 | 检索范围：全仓 `*.go`；关键词见左 | 事实（检索未找到） |
| 2.3 | 端口转发（本地/远程/动态） | **支持**：`tunnel local`（`-L`）、`tunnel reverse`（`-R`）、`tunnel dynamic`（SOCKS5/`-D`）；SOCKS5 **仅 NO AUTH**，不做密码/GSSAPI | `cmd/tunnel_cmd.go:28-118`；`ssh/tunnel.go`、`ssh/reverse.go`、`ssh/socks5.go`；`readme.zh.md:849-892`；`TODO.md:413`（`SOCKS5 密码 / GSSAPI 认证` 明确不做） | 事实 |
| 2.4 | 密钥认证 | **支持**：`keypath` + `passphrase`（含 `${VAR}`），`~` 展开，解析失败仅打 stderr 不中断 | `ssh/client.go:119-151`（:124 `expandHomeDir`、:140 `ResolveEnvRef(node.Passphrase)`、:142 `ParsePrivateKeyWithPassphrase`、:149 `ssh.PublicKeys(signer)`） | 事实 |
| 2.5 | ssh-agent | **登录路径不支持**：`genSSHConfig` 只追加 `PublicKeys` / `Password` / `KeyboardInteractive`，无 agent；agent 仅用于 `sync` 通道。但 `config check` 的告警文案却写「login fails unless an SSH agent provides the key」，readme 也把 SSH Agent 写进认证优先级 → **内部不一致，易误导** | `ssh/client.go:111-230`（:149、:170、:176 三个 authMethods 追加点，无 agent）；`cmd/sync_cobra.go:206`（`ssh.AgentAuthMethod()`）；`ssh/sync_auth.go:65-83`；`auth/auth.go:73`；`config/config_check.go:199`；`readme.zh.md:133`、`:544` | 事实（mysshw 侧）；「相对 sshw 是否倒退」=待任务 A |
| 2.6 | 密码与凭据存储 | **支持多格式**：明文 / `${VAR}` / bcrypt / bcrypt-pepper / 空=交互输入；文件级加密（Argon2id + AES-256-GCM，`MSEC` magic）；加载后强制 0600；**无系统钥匙串/Windows Credential Manager 集成** | `ssh/client.go:153-174`（:158 `ResolveEnvRef`、:164 `resolvePasswordForSSH`）；`config/password.go`；`config/encrypt.go`；`cmd/encrypt_cmd.go:82`；`cmd/hash_cmd.go:95`；`config/config.go:77-79`（`secureConfigFile`）；检索：全仓 `*.go` grep `keyring\|Keyring\|credential\|Credential\|wincred\|SecretService\|gnome-keyring` → 仅 `config/config_check.go:199-200`、`config/config_check_cmd.go:32`、`s3/client.go:15,50`（minio credentials），无钥匙串实现 | 事实 |
| 2.7 | scp / sftp | **scp 有、sftp 无**：`copy` 子命令 + `sync` 均走纯 Go SCP；`copy` **仅支持单文件**（目录直接报 usage 错），批量下载不支持（要求单节点）；全仓未找到 sftp/rsync 实现 | `cmd/copy_cmd.go:33-107`、`:156-160`（下载限单节点）、`:180-183`（`local path %s is a directory; this command only supports single files`）；`scp/`（`scp.go:20` `NewClient`）；`cmd/sync_cobra.go:245`（`scp.NewClient`）；检索：全仓 `*.go` grep `sftp\|SFTP\|rsync` → 仅 `ssh/e2e_test.go:7`、`cmd/hostkey_e2e_test.go:5`（build tag 注释）；`TODO.md:292`（「移除文档中过时的 `pkg/sftp` 引用」） | 事实 |
| 2.8 | 批量与并发执行 | **支持**：`BatchExecutor.RunFanOut`（semaphore 限流、ctx 取消）+ `RunStream`（默认并发 10）；`exec --parallel` 默认 10、`copy --parallel` 默认 5、`info` 10 并发 | `ssh/exec.go:413-428`（`BatchOptions.Parallel`、`:428 RunFanOut`、`:432 newSemaphore`）、`:515-522`（`RunStream`，`Parallel<=0 → 10`）、`:647-671`（semaphore）；`cmd/exec_cmd.go`（`--parallel`）；`cmd/copy_cmd.go:102-103`；`cmd/info_cmd.go` | 事实 |
| 2.9 | 远程命令执行 | **支持**：`exec` 默认开 PTY（**尺寸硬编码 xterm 40×200**，不随终端变化）、`--no-pty`、`--dry-run`、`--follow` 逐行 JSON 事件流；单节点透传远端退出码，批量任一失败→1 | `ssh/exec.go:58-60`（`execPTYType="xterm"`、`execPTYRows=40`、`execPTYCols=200`）、`:174-183`、`:254-320`；`cmd/exec_cmd.go:194-198` | 事实 |
| 2.10 | 分组与标签 | **只有单层 `groups` 字符串，无标签/多组归属/嵌套**；`list --group` 为精确匹配且**区分大小写** | `config/model_config.go`（`Nodes.Groups` 单字段；`SSHNode` 无 tag 字段）；`cmd/list_cmd.go:46`（`Filter by group name (exact match, case-sensitive)`）；检索：全仓 `*.go` grep `Tags\|tags\|标签` → 0 命中 | 事实 |
| 2.11 | 搜索 | CLI 侧 `list --search`（大小写不敏感子串）；菜单侧见 1.4-1.6（子串 + 颜色码干扰）。**两处都不是模糊匹配** | `cmd/list_cmd.go:84`、`:121`（`filterSummaries`）；`cmd/list_cmd_test.go:89-98`（大小写不敏感用例）；`huh@1.0.0/field_select.go:698-701` | 事实 |
| 2.12 | 超时 | 连接超时**硬编码 10s**，无 per-node 配置字段；`exec --timeout` 默认 30s、`copy --timeout` 默认 5m、`tunnel --idle-timeout` 可配 | `ssh/client.go:215-222`（`Timeout: time.Second * 10`）；`config/model_config.go`（`SSHNode` 无 timeout 字段）；`cmd/exec_cmd.go`（`--timeout`）；`cmd/copy_cmd.go:100-101` | 事实 |
| 2.13 | 重连 / 重试 | **未找到重连/退避实现**：仅 keepalive（每 10s 发 `keepalive@openssh.com`，`wantReply=false`）与一次密码重试提示；断线后回主菜单 | 检索：全仓 `*.go` grep `reconnect\|retry\|Retry\|backoff\|KeepAlive\|keepalive\|ServerAlive` → 仅 `ssh/client.go:302`（密码重试注释）、`:440-444`（keepalive）、`ssh/tunnel.go:114`（注释）；`cmd/runssh_cmd.go:42-59` | 事实（检索未找到） |
| 2.14 | 日志与输出 | **无日志文件**（`LOG_PATH` 已注释）；诊断统一写 stderr 以免污染 JSON/MCP stdout；`config check` 报告也走 stderr | `config/config.go:27`（`//LOG_PATH  = "mysshw.log"`）、`:86`（`configCheckOutput io.Writer = os.Stderr`）、`:122`；`ssh/client.go:126,135,160,173,185` | 事实 |
| 2.15 | 配置热重载 | **未找到实现**：主循环只在启动时加载一次配置，循环内直接读 `config.CFG`；`fsnotify` 仅为 viper 间接依赖，代码未使用 → 改配置必须重启进程 | `cmd/runssh_cmd.go:21`（唯一 `LoadViperConfig`）、`:44`、`:52`；`go.mod:42`（`fsnotify` indirect）；检索：全仓 `*.go` grep `fsnotify\|WatchConfig\|hot.?reload\|Reload\|reload` → **No matches found** | 事实 |
| 2.16 | 主机指纹 / known_hosts | **支持 TOFU**：默认共享 `~/.ssh/known_hosts`，TTY 下首次连接弹 `[y/N]` 确认，非 TTY 自动信任（accept-new）；`MYSSHW_SKIP_HOST_KEY_CHECK` / `MYSSHW_KNOWN_HOSTS` env；`--rotate-known-hosts`；`hostkey list/show/remove/update/audit` | `ssh/hostkey.go:85-126`（路径优先级）、`:158-176`、`:210-221`（`isTerminal(os.Stdin)` 分支 + auto-trust）、`:261-262`（策略优先级）、`:280-317`（`promptAndAddHost`，:289 TTY 判断、:309 非 TTY auto-trust）、`:319-346`、`:351-414`、`:449-451`；`ssh/messages.go:14-24`；`cmd/hostkey_cmd.go:179` | 事实 |
| 2.17 | 配置备份 / 同步 | 写 TOML 自动备份（`backup_keep` 默认 5）+ SCP/WebDAV/S3 同步（上传默认 Argon2id+AES-256-GCM 加密） | `config/backup_config.go`；`cmd/sync_cobra.go`、`cmd/sync_crypto.go`、`cmd/sync_backend.go`；`config/model_config.go`（`[sync].encrypt/passphrase`） | 事实 |

---

## 3. Windows 原生限制

| # | 结论 | 证据（file:line） | 事实/推断 |
|---|---|---|---|
| 3.1 | 官方文档**明确标注「Windows 原生（不推荐）」**，首页横幅直接推荐 Windows 用户用 Docker；理由：Ctrl+D 不支持、sync 需 `scp.exe`、Raw 模式行为不同 | `readme.zh.md:7`（`🐳 Windows 用户 — 官方 Docker 镜像…是 Windows 下运行 mysshw 的推荐方式`）、`:66-74` | 事实 |
| 3.2 | 上述「sync 需要 `scp.exe` 在 PATH / scp 二进制调用」**与当前代码不符**：非测试代码无任何 `os/exec` 调用，sync 走纯 Go SCP | `readme.zh.md:68`、`:71`；检索：全仓 `*.go` grep `exec\.Command\|exec\.LookPath\|os/exec` → 仅 `cmd/config_cmd_test.go:7,50,107`（测试）与 `cmd/mcp_cmd.go:720`（注释）；`cmd/sync_cobra.go:245`（`scp.NewClient(remoteURI, sshCfg)`） | 事实（文档过期） |
| 3.3 | Ctrl+D 在 Windows 失效（TODO 已记为已知缺陷）；代码里 `ctrl+d` 只是 huh 的「半页下翻」 | `TODO.md:78`（`✅ 支持 Ctrl+d 退出 (Windows 下失效)`）；`huh@1.0.0/keymap.go:151` | 事实 |
| 3.4 | 文档让 Windows 用户用 `q | Q` 退出，但代码未实现（见 1.9） | `readme.zh.md:70`；`TODO.md:79`；代码 0 命中 | 事实 |
| 3.5 | 终端/pty 依赖：登录用 `term.MakeRaw(int(os.Stdin.Fd()))`；窗口尺寸在 Windows 上改用 **stdout fd**；键盘交互与密码重试用 `term.ReadPassword(int(syscall.Stdin))`，而 `promptPassword` 在 Windows 用 **stdout fd** → 三处 fd 取法不一致 | `ssh/client.go:362-363`（`fd := int(os.Stdin.Fd())` / `term.MakeRaw(fd)`）、`:370-374`（`if runtime.GOOS == "windows" { fd = int(os.Stdout.Fd()) }` + `term.GetSize(fd)`）、`:417-423`（每秒轮询 resize）、`:196`、`:308`（`term.ReadPassword(int(syscall.Stdin))`）、`:565-570`（Windows 用 `os.Stdout.Fd()`） | fd 不一致=事实；「Windows 下从 stdout handle 读密码会失败/异常」=推断 |
| 3.6 | ANSI/颜色：清屏硬编码 ANSI；菜单项用 lipgloss 着色 → 未启用 VT 处理的旧 conhost 可能乱码/无色 | `cmd/messages.go:5`；`ssh/cmd.go:20-22`、`:77-87` | 机制=事实；实际乱码=推断 |
| 3.7 | 路径处理：`\`→`/` 统一；`~/`、`$HOME` 展开；Windows 绝对路径靠 `strings.Contains(dir, ":/")` 识别 → **未覆盖 `C:foo`（驱动器相对路径）与 UNC `\\server\share`** | `config/utils.go:14`、`:58`（`ReplaceAll(cfgPath, "\\", "/")`）、`:65-66`（`~/`）、`:70-72`（`strings.Contains(_cfgDir, ":/")`）、`:74-77`（相对路径）；`config/config.go:155`；`cmd/runssh_cmd.go:63-73`（`path.Join(usr.HomeDir, ".mysshw.toml")`） | 分支覆盖=事实；UNC/驱动器相对路径的实际后果=推断 |
| 3.8 | 权限模型：0600 收紧与配置文件权限体检在 Windows **直接跳过**；文档说明「Windows 由 NTFS ACL 控制」 | `config/config_check.go:476`（`return runtime.GOOS != "windows"`）；`config/config.go:77-79`；`readme.zh.md:171` | 事实 |
| 3.9 | 是否需要 WSL / 类 Unix 工具：文档建议用 PowerShell / Windows Terminal / **WSL** / Git Bash，并把 `C:\Windows\System32\OpenSSH` 与 Git 的 `usr/bin`、`mingw64/bin`、`usr/sbin`、`libexec/git-core` 等加入 PATH；但代码层面不调用外部 Unix 工具（见 3.2） | `readme.zh.md:76-87`；`readme.md:78`；`magefile.go:264`（构建期同样提示 WSL/Git Bash） | 事实（文档要求）；「实际是否必需」=推断 |
| 3.10 | PowerShell 别名不能带参数，需在 profile 里定义函数包裹 `-c <path>` | `readme.zh.md:91-104` | 事实 |
| 3.11 | 权限/防火墙/杀软：**未找到任何相关提示或处理** | 检索：全仓 `*.{go,md,yml,yaml,toml}` grep `firewall\|Firewall\|defender\|Defender\|antivirus\|防火墙\|杀软\|WSL\|wsl` → 仅 `magefile.go:264`、`readme.md:78`、`readme.zh.md:78`（均为终端工具建议） | 事实（检索未找到） |
| 3.12 | 编译/运行前提：Go 1.27+、mage 构建、Docker 构建；`CGO_ENABLED=0` 静态二进制；本机无法执行 `go`（沙箱限制）→ 未做 Windows 实机验证 | `go.mod:3`；`readme.zh.md:35-64`、`:21`；`magefile.go:37,49-50,88,107,121,131,260,278` | 事实 |
| 3.13 | 行尾与忽略规则：`.gitattributes` 强制 LF（TODO 记录已完成）；`.gitignore` 忽略 `mysshw.toml` / `.mysshw.toml` / `sshw.toml` / `.sshw.toml` / `mysshw` / `/dist` | `TODO.md:14-15`；`.gitignore:16`、`:26-31` | 事实 |

---

## 4. 构建与分发形态

| # | 结论 | 证据（file:line） | 事实/推断 |
|---|---|---|---|
| 4.1 | 三条获取路径：源码（`go mod tidy` + `mage build`）、GitHub Releases 二进制、Docker 镜像（alpine 3.19，非 root，~21 MB） | `readme.zh.md:33-64`、`:20`；`Dockerfile`、`docker-compose.yml` | 事实 |
| 4.2 | **无包管理器分发**：Homebrew tap、Scoop bucket 均「搁置（作者不想推）」；`go install github.com/cnphpbb/mysshw@latest` 文档化标记 ❌ | `TODO.md:273-275`；`readme.zh.md:1335`（`⏸️ P3：CI/CD、Homebrew、Scoop（非目标）`） | 事实 |
| 4.3 | **无 CI**：仓库无 `.github/` 目录（`glob .github/**` → No files found）；TODO 记「自动化 CI/CD 搁置（非生产环境工具）」 | `TODO.md:272`；`glob` 结果 | 事实 |
| 4.4 | 发布为**手工流程**：`mage pack` 产出 8 平台 tar.gz/zip + checksum，再用 Python 脚本 + GitHub PAT 上传（token 优先级 `$GITHUB_TOKEN` > `~/.hermes/.env`） | `scripts/publish_release.py:1-23`、`:41-45`；`magefile.go:49-50`、`:121-131`；`TODO.md:267-271` | 事实 |
| 4.5 | 本地 `dist/` 有 `mysshw-linux-amd64-gh-dev`、`mysshw-windows-amd64-gh-dev` 构建产物，但 `/dist` 被 gitignore，不随仓库分发 | `dist/` 目录；`.gitignore:16` | 事实 |
| 4.6 | 依赖体量：直接依赖 18 个、间接 50 个（含 bubbletea/bubbles、minio-go、mcp-go、gowebdav、jsonschema、viper 全家桶）；单二进制静态链接 | `go.mod:5-23`（直接）、`:25-76`（间接） | 事实 |
| 4.7 | 版本号 `v{YY.MM.DD}[.N]` 由 ldflags 注入；仓库入库 10 个 `changelog.v*.md` | `AGENTS.md` §7.2；`magefile.go`；仓库根 `changelog.v26.06.13.2.md` … `changelog.v26.10.25.0.md` | 事实 |

---

## 5. TODO.md 中与迁移 / 功能缺口 / 已知缺陷相关条目

| 条目 | 状态（TODO 自述） | 证据（file:line） | 本次核查结论 |
|---|---|---|---|
| `Ctrl+d` 退出（Windows 下失效） | ✅（附「Windows 下失效」） | `TODO.md:78` | 已知平台缺陷，代码中无 Ctrl+D 处理（1.8/3.3） |
| `q` / `Q` 退出 | ✅ | `TODO.md:79` | **代码未实现**（1.9/3.4）→ 文档与实现不一致 |
| 主界面支持搜索 | ✅（`ssh/cmd.go` huh Filter） | `TODO.md:81` | 代码未显式 `.Filtering(true)`；实际靠 huh 默认 `/` 键，且子串匹配 + 颜色码干扰（1.4-1.6） |
| 主界面主题 / huh 主题定制 | ⏸️ 搁置 | `TODO.md:82`、`:136-137`、`:408` | 未实现（无 theme 配置） |
| CI/CD、Homebrew、Scoop | ⏸️ 搁置 / ❌ | `TODO.md:272-275` | 无 `.github/`，无包管理器分发（4.2/4.3） |
| SOCKS5 密码 / GSSAPI | 不做 | `TODO.md:413` | `tunnel dynamic` 仅 NO AUTH（2.3） |
| `SSHNode.Jumps []string` 多跳字段 | 不做（用链式 `proxy`） | `TODO.md:414` | 与 `ssh/proxy.go` 多跳实现一致，但 `model_config.go:269` 注释未同步（2.1） |
| 首次运行向导 + What's New | ✅ | `TODO.md:101-102` | 迁移期额外强制交互（1.12） |
| 非交互 TOFU auto-trust（accept-new） | ✅ | `TODO.md:36` | 与 `ssh/hostkey.go:210-221,289-309` 一致（2.16） |
| NonInteractive 丢弃明文密码 bug | ✅ 已修 | `TODO.md:49`、`:205` | 与 `ssh/client.go:153-174` 当前分支一致 |

---

## 6. 对迁移阻力的直接含义（仅列本审计可支撑的部分）

1. **交互路径无法脚本化、失败静默**：默认模式必须真 TTY，表单错误被吞并以退出码 0 结束（1.10/1.11）→ 自动化/CI 用户只能改用 `exec`/`list`/`copy` 等子命令，等于换一套用法。
2. **没有「直连某节点」的交互入口**：想进 shell 必须先选组再选节点（1.1-1.3）→ 高频用户每次多两次按键，且无法 `mysshw <name>`。
3. **文档承诺与代码不一致**（`q`/`Q` 退出、搜索、`--cfg` 任意文件名、Windows 需 `scp.exe`）→ 迁移期首次试用即踩坑，直接损伤信任（1.6/1.9/1.15/3.2/3.4）。
4. **登录不支持 ssh-agent**（2.5）而 `config check` 与 readme 却暗示支持 → 已用 agent 的用户迁移后会突然要求密码/密钥。
5. **Windows 原生被官方标注「不推荐」并推荐 Docker**（3.1）→ Windows 用户迁移成本 = 额外装 Docker 或接受一堆终端限制。
6. **无 sftp、copy 仅单文件、无标签、无热重载、无重连、连接超时不可配**（2.7/2.10/2.12/2.13/2.15）→ 重度用户的功能缺口清单。
7. **分发与信任**：无 CI、无包管理器、手工发版（4.2-4.4）→ 「能不能长期维护」的信任成本。

## 7. 未解决 / 需他人确认

- 与原 sshw 的**逐项对比**（sshw 是否支持 agent、sftp、标签、模糊搜索、`sshw <name>` 直连等）需任务 A 的外部证据；本报告所有「相对 sshw」判断均未下结论。
- 所有标注「推断」的条目（1.5、1.7、1.11 非 TTY 实际行为、3.5 Windows 读密码、3.6 乱码、3.7 UNC 路径）需在真机（尤其 Windows）运行验证；本次因沙箱无法执行 `go` 而未验证。
- `mysshw yml` 迁移命令的字段覆盖与 YAML→TOML 成本属另一子任务范围，本报告仅指出 `--cfg` 文件名约束会拒绝非 `mysshw*` 命名（1.15）。
