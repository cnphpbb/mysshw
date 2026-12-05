# 为什么 sshw 用户不愿迁移到 mysshw — 迁移阻力分析与行动路线图

- **日期**：2026-12-05
- **范围**：只读分析。未修改源码、未提交 git；新增本文件，以及 `reports/` 下两份过程报告（可删）
- **基准**：原 sshw = [yinheli/sshw](https://github.com/yinheli/sshw)（Go + YAML，MIT，2018-07-21 创建）；对比对象 = 本仓库 mysshw（`gh-dev` 分支）
- **方法**：外部 = GitHub API / README / 源码 / issue 列表 / 第三方文章（2026-12-05 经 web_fetch 读取）；内部 = 静态阅读源码（`文件:行号`）
- **重要限制**：本次分析**未编译、未实机运行**（沙箱内 `go`、`git.exe` 不可执行）。所有"实际报错文本 / 实际观感"结论均标为【推断】
- **标注约定**：【事实】= 可在引用位置直接核对的代码或数据；【推断】= 基于事实的推论，未实测；【未找到证据】= 已检索但无结果

---

## 0. 一句话结论

sshw 用户不是"不愿意换"，而是**换不动**：唯一的迁移入口 `mysshw yml` 会把内容写到**当前工作目录**而不是配置文件（`cmd/yml_cmd.go:189` + `config/utils.go:60-79`），Windows 上必然失败、Unix 上会把用户当前目录改名；即使手工迁完，sshw 用户最看重的三件事——复用 `~/.ssh/config`、ssh-agent 登录、登录后回调命令——在 mysshw 里都没有对应物，而 mysshw 主打的 AI / MCP / 同步 / 加密对他们是**超集而非替代**。叠加 802 vs 9 star、18 vs 1 contributor、0 条公开反馈、无 CI 的信任差距，"没坏就别换"是理性选择。

---

## 1. 执行摘要：Top 5 阻力

| # | 阻力 | 类别 | 关键证据 | 影响 | 性质 |
|---|---|---|---|---|---|
| 1 | **迁移命令本身不可用**：`mysshw yml` 忽略 `--cfg`，写入目标解析成当前工作目录；`WriteTomlWithBackup` 随后对该目录做 `os.Rename` | 迁移成本 | `cmd/yml_cmd.go:59-64,187-211`；`config/utils.go:51-79`；`config/backup_config.go:52-70` | 高（第一次尝试即失败/破坏现场） | 【事实】代码路径；【推断】OS 层结果 |
| 2 | **能力倒退**：sshw 有的 `~/.ssh/config` 复用（`-s`）、`agentpath`（ssh-agent 登录）、`callback-shells`（登录后回调）、嵌套 `children` 分组，mysshw 全部没有 | 硬性不兼容 | 全仓 `*.go` 检索 `ProxyCommand\|ssh_config\|.ssh/config\|IdentityAgent` = 0 命中；`auth/auth.go:66` 定义 `SshAgent` 但**全仓无调用**；`ssh/client.go:111-231` 认证链只有 PublicKeys/Password/KeyboardInteractive；`config/model_config.go:253-284` 无 `agentpath`/`callback` 字段 | 高（迁完即丢功能） | 【事实】 |
| 3 | **日常手感倒退**：没有 `sshw <alias>` 式直连交互 shell；菜单搜索默认关闭且过滤对象含 ANSI 颜色码；`q` 退出未实现但文档让用户用；中断错误被吞、退出码 0 | 体验倒退 | `cmd/runssh_cmd.go:42-59`（`Login` 仅此一处）；`ssh/cmd.go:72-92`（选项文本用 lipgloss 上色后作为 `huh` Key）；全仓 `Filtering(` = 0 命中；`ssh/cmd.go:108` 与 `ssh/messages.go:12` 错误串不匹配 | 中–高（每天都踩） | 【事实】机制；【推断】观感 |
| 4 | **信任与成熟度差距**：802 vs 9 star、18 vs 1 contributor、0 issue / 0 discussion；无 CI、无 `go install`、无 Homebrew/Scoop；两个"握手必然失败 / 误报 MITM"级缺陷到 v26.10.25.0 才修 | 信任成熟度 | [sshw repo](https://api.github.com/repos/yinheli/sshw)、[mysshw repo](https://api.github.com/repos/cnphpbb/mysshw)、[v26.10.25.0 release](https://github.com/cnphpbb/mysshw/releases/tag/v26.10.25.0)；`go.mod:1` = `module mysshw`；`TODO.md:272-275`；无 `.github/` | 高（决定"敢不敢用"） | 【事实】数据；【推断】心理影响 |
| 5 | **定位漂移 + 获客缺位**：sshw 用户诉求是"少配置、复用 ssh config、密码别明文"，mysshw 主打 AI/MCP/同步/加密；仓库内无上游致谢/链接、无迁移专页，`yml` 文档仅 3 行；Windows 官方标注"不推荐" | 定位漂移 / 认知获客 | sshw issue [#12](https://github.com/yinheli/sshw/issues/12)（7 👍，wontfix）、[#47](https://github.com/yinheli/sshw/issues/47)；`readme.zh.md:7,66-74,1203-1210`；全仓 `*.md`/`*.go` 检索 `sshw\|upstream\|fork` 无上游 URL | 中–高（决定"想不想换"） | 【事实】文档/数据；【推断】画像匹配 |

> **如果只做三件事**：① 修 `yml` 写入目标 + 补 `appendToConfigFile` 测试；② 加 `mysshw connect <alias>` 直连与 ssh-agent 登录；③ 出一页 `docs/migrate-from-sshw.md` 字段映射表并把 `~/.ssh/config` 复用排进 P1。

---

## 2. 阻力证据表（按类别）

| 阻力 | 类别 | 证据（文件:行号 / 链接） | 影响 | 受影响用户画像 | 性质 |
|---|---|---|---|---|---|
| `yml` 写入目标 = CWD，`--cfg` 失效 | 迁移成本 | `cmd/yml_cmd.go:59-64`（设 `config.CFG_PATH`）、`:187-211`（却调 `config.GetCfgPath("")`）；`config/utils.go:60-79`（空串 → 相对路径 → CWD）；`config/backup_config.go:52-70`（对目录 `os.Rename`） | 高 | 全体迁移者 | 事实（代码）+ 推断（OS 结果） |
| 同一 bug 让首次运行向导 / What's New 永不触发，`init` 也写 CWD | 迁移成本 | `cmd/init_cmd.go:49,342-357`；`cmd/cobra_cmd.go:60-74` | 中 | 新用户 | 事实 |
| `~` keypath 在**加载期**硬校验存在且不展开 → sshw 常见 `keypath: ~/.ssh/id_rsa` 迁移后直接启动失败 | 迁移成本 | `config/validated_config.go:114-121`（仅 `\`→`/`，无 `~` 展开）；`ssh/client.go:120-124`（展开只在连接时）；而 `readme.zh.md:135,159` 推荐用 `~` | 高 | 用密钥的 sshw 用户（多数） | 事实 |
| TOML 转义 bug：单引号字面量里插 `\'`/`\\` → 含 `'` 生成非法 TOML（整份配置解析失败），含 `\` 被翻倍 | 迁移成本 | `cmd/yml_cmd.go:137-164,176-182`；测试把错误行为断言为期望 `cmd/yml_cmd_test.go:114-135` | 高 | 密码含 `'`、Windows 路径的键 | 事实 |
| 组名零转义；未知 key 静默丢弃（无 warning） | 迁移成本 | `cmd/yml_cmd.go:73-76,130-132` | 中 | 用 `jump`/`agentpath`/`callback-shells`/嵌套组的用户 | 事实 |
| 源结构硬编码"顶层组 + children"，仅 8 字段；不支持嵌套组、顶层直接是 server、多文档 | 迁移成本 | `cmd/yml_cmd.go:106-121`；无 children 组被 `config/validated_config.go:82-88` 硬拒 | 高 | 嵌套分组 / 扁平列表用户 | 事实 |
| 无 dry-run、非幂等（重复执行重复追加）、无写前/写后校验、无回滚命令 | 迁移成本 | `cmd/yml_cmd.go:187-211`；未走 `config/writer.go:50-74`；检索 `rollback\|restore` 无结果 | 中 | 谨慎型运维 | 事实 |
| 会破坏加密配置：明文 TOML 拼到 `MSEC` 密文尾部 | 迁移成本 | `config/encrypt.go:67-71`；`config/config.go:171-177` | 中 | 已启用文件级加密者 | 事实 |
| 旧配置零自动迁移：全仓无代码读 `~/.sshw.yml`；`-f` 被 `MarkFlagRequired`，位置参数实际不可用 | 迁移成本 | `cmd/yml_cmd.go:44-57,99-103`；检索 `.sshw` 仅命中 `cmd/yml_cmd.go` 与文档 | 中 | 全体迁移者 | 事实 |
| 路径与命名约束：`--cfg` 文件名必须以 `mysshw.toml`/`mysshw` 结尾（与文档示例冲突）；只展开 `~/`，不展开 `$HOME` | 迁移成本 | `config/config.go:157-160` vs `readme.zh.md:117,514`；`config/utils.go:49-51,64-77` | 中 | 自定义路径 / Windows 用户 | 事实 |
| 缺 `~/.ssh/config` 复用（sshw `-s`） | 硬性不兼容 | 全仓 `*.go` 检索 `ProxyCommand\|ssh_config\|.ssh/config\|IdentityAgent` = 0 命中；sshw README/`cmd/sshw/main.go` 有 `-s`；sshw [#12](https://github.com/yinheli/sshw/issues/12) 7 👍 被 wontfix | 高 | 已在用 OpenSSH config 的用户（sshw 用户的主流诉求） | 事实 |
| 缺 ssh-agent 登录（sshw `agentpath`） | 硬性不兼容 | `auth/auth.go:66-80` 有 `SshAgent` 但**无任何调用**；`ssh/client.go:117-176` 无 agent 分支；`config/model_config.go:257-284` 无 `agentpath`；而 `config/config_check.go:199`、`readme.zh.md:133,544` 暗示支持 | 高 | 用 agent 管理多把密钥的用户 | 事实 |
| 缺登录后回调命令（sshw `callback-shells{cmd,delay}`） | 硬性不兼容 | 检索 `callback` 仅命中 host key / session end / stream 回调，无"登录后执行命令" | 中 | 靠回调跑 tmux/日志/审计的用户 | 事实 |
| 缺嵌套分组（sshw `children`），mysshw 只有单层 `groups`，`list --group` 精确且区分大小写 | 硬性不兼容 | `config/model_config.go:253-256`；`cmd/list_cmd.go:46`；检索 `Tags\|tags\|标签` = 0 命中 | 中 | 分组层级多的用户 | 事实 |
| 缺 ProxyCommand（sshw issue #61 仍 open） | 硬性不兼容 | 同上 0 命中 | 中 | 需 ProxyCommand 的用户（sshw 也没有，但 mysshw 也没有补上） | 事实 |
| 无 `sshw <alias>` 直连交互 shell | 体验倒退 | `Login` 仅 `cmd/runssh_cmd.go:54`；`session.Shell()` 仅 `ssh/client.go:399`；子命令清单（`cmd/*.go` 的 `Use:`）无 connect/ssh/login | 高 | 每天连固定几台机器的用户 | 事实 |
| 菜单搜索默认关闭；过滤对象 `option.Key` 含 ANSI 颜色码 → 跨颜色段的 `user@host`、`name(alias)` 匹配不到 | 体验倒退 | 全仓 `Filtering(` = 0 命中（`go.mod:7` huh v1.0.0 默认 `filtering:false`）；`ssh/cmd.go:72-92` | 中 | 节点多的用户 | 事实（机制）+ 推断（结果） |
| 无分页（未设 `.Height()`）→ 节点多时整表渲染 | 体验倒退 | `ssh/cmd.go:95-103` | 中 | 节点多的用户 | 事实（机制）+ 推断（观感） |
| `q`/`Q` 退出未实现，但文档让 Windows 用户用 `q|Q`；`TODO.md:79` 标 ✅ | 体验倒退 | `readme.zh.md:70`；`TODO.md:79`；huh keymap 仅 `ctrl+c` | 中 | Windows 用户 | 事实 |
| 表单中断错误被吞（`"interrupted"` vs huh `"user aborted"` 不匹配），`Choose` 返回 nil 后打印提示并 **退出码 0** | 体验倒退 | `ssh/messages.go:12`；`ssh/cmd.go:105-112`；`cmd/runssh_cmd.go:46-50` | 中 | 脚本化调用者 | 事实 |
| 中文列宽按**字节**计算 → 中文组名/别名表格错位 | 体验倒退 | `cmd/table.go:42,46-47,56`（`len(cell)` + `%-*s`） | 低–中 | 中文用户（本项目主要人群） | 事实 |
| 每次进菜单硬清屏，抹掉 scrollback | 体验倒退 | `cmd/messages.go:5`；`cmd/runssh_cmd.go:43,56` | 低 | 全体 | 事实 |
| 首次运行强制 4 步交互向导 + 硬编码 What's New，结束要求重启 | 体验倒退 | `cmd/cobra_cmd.go:60-74`；`cmd/init_cmd.go:48-99,103-259,301-321` | 中 | 新用户 / 自动化环境 | 事实 |
| 无 CI、无 `.github/` | 信任成熟度 | glob `.github/**` = 0；`TODO.md:272` | 高 | 运维/团队评估者 | 事实 |
| 无 `go install`（`module mysshw` 非可安装路径）、无 Homebrew/Scoop、发版靠手工脚本 + PAT | 信任成熟度 | `go.mod:1`；`TODO.md:273-275`；`readme.zh.md:1335`；`scripts/publish_release.py:1-23,41-45` | 中–高 | 全体 | 事实 |
| 社区规模 802 vs 9 star、94 vs 3 fork、18 vs 1 contributor、open issue 4 vs 0、0 discussion | 信任成熟度 | [sshw](https://api.github.com/repos/yinheli/sshw)、[mysshw](https://api.github.com/repos/cnphpbb/mysshw) | 高 | 全体 | 事实 |
| 两个高危缺陷到 v26.10.25.0 才修：sync 忽略 `keypath` 致握手必然失败；host key 算法与 OpenSSH 不一致致误报 MITM（且改偏好会改写 known_hosts 条目） | 信任成熟度 | [v26.10.25.0](https://github.com/cnphpbb/mysshw/releases/tag/v26.10.25.0) | 高 | 用 sync / 严格指纹校验的用户 | 事实 |
| sshw 虽冻结但稳定：最后提交仅 dependabot，v1.1.2 = 2024-12-31，18 个功能 issue 被 wontfix 但用户用 fork 解决 | 信任成熟度 | [releases](https://api.github.com/repos/yinheli/sshw/releases?per_page=5)、[issues](https://api.github.com/search/issues?q=repo:yinheli/sshw+type:issue&per_page=100&sort=created&order=asc)、[cooker/sshw](https://cooker.github.io/sshw/) | 高 | 全体 | 事实（数据）+ 推断（"没坏就别换"） |
| 定位漂移：sshw 诉求 = 少配置 / 复用 ssh config / 密码别明文；mysshw 主打 AI/MCP/同步/加密/批量执行 | 定位漂移 | sshw [#12](https://github.com/yinheli/sshw/issues/12)、[#47](https://github.com/yinheli/sshw/issues/47)、[hysenlabs 评测](https://hysenlabs.com/projects/yinheli-sshw)；`readme.zh.md:22-29` | 高 | "固定几台机器、只想快点连上"的画像 | 事实（引语）+ 推断（画像匹配） |
| 仓库内无上游 URL / 作者 / 致谢 / fork 说明 → sshw 用户搜不到 mysshw | 认知获客 | 检索全部 `*.md`/`*.go`/`go.mod` 的 `sshw\|upstream\|fork\|原 sshw` 仅命中措辞"the original sshw project"（`cmd/yml_cmd.go:37`）、"旧版 sshw"（`readme.zh.md:1203`） | 中–高 | 全体 | 事实 |
| 迁移文档仅 3 行、无字段映射表 | 认知获客 | `readme.zh.md:1203-1210`；`TODO.md:94` | 中 | 全体迁移者 | 事实 |
| Windows 官方标注"原生不推荐"、推荐 Docker；文档称 sync 需 `scp.exe` 但代码是纯 Go | 认知获客 / 体验倒退 | `readme.zh.md:7,66-74`；非测试代码检索 `os/exec\|exec.Command` 仅命中 `cmd/config_cmd_test.go:7,50,107` 与 `cmd/mcp_cmd.go:720` 注释；sync 走 `cmd/sync_cobra.go:245` | 中–高 | Windows 用户（sshw 的 [#37](https://github.com/yinheli/sshw/issues/37)/[#53](https://github.com/yinheli/sshw/issues/53) 虽未修但用户仍在用） | 事实 |
| Windows 细节：Ctrl+D 失效；fd 取法三处不一致；0600 与权限体检跳过；绝对路径靠 `strings.Contains(dir,":/")` 识别（未覆盖 `C:foo`/UNC） | 体验倒退 | `TODO.md:78`；`ssh/client.go:362-363,370-374,196,308,565-570`；`config/config_check.go:476`；`config/utils.go:70-72` | 中 | Windows 用户 | 事实（代码）+ 推断（后果） |

---

## 3. sshw vs mysshw 对比表

| 维度 | sshw（yinheli/sshw） | mysshw | 迁移影响 |
|---|---|---|---|
| 配置格式 | YAML 顶层列表，`~/.sshw.yml`（6 个候选路径，首个存在即用） | TOML，`~/.mysshw.toml`（4 个候选，`config/config.go:25`） | 必须转换 |
| 字段 | `name alias host user port keypath passphrase password agentpath jump children callback-shells` | `name alias host user port keypath passphrase password proxy strict_host_key_checking rotate_known_hosts`（`config/model_config.go:257-284`） | `agentpath`/`callback-shells`/`children` 无对应；`jump`→`proxy` 需映射 |
| 交互选择 | promptui 两级（组→节点），可搜索 name/user/host，可返回上级 | huh v1.0.0 两级（`ssh/cmd.go:31-118`），搜索默认关闭、选项含 ANSI 颜色码、无分页 | 手感下降 |
| 直连 | `sshw <alias>` | **无**（19 个子命令无 connect/ssh/login） | 高频用法缺失 |
| 跳板 | `jump`（单跳） | `proxy` 多跳 ≤6 + 环检测（`ssh/proxy.go:14-18,27-56,110-190`；`config/model_config.go:266-270` 注释仍写"仅支持单跳"） | 更强，但需每跳 `AllowTcpForwarding yes`（`readme.zh.md:791-803`） |
| 嵌套分组 | `children` | 单层 `groups` | 需展平 |
| 复用 `~/.ssh/config` | `-s` | **无** | 硬缺口（sshw 用户最强诉求） |
| ProxyCommand | 无（[#61](https://github.com/yinheli/sshw/issues/61) open） | **无** | 双方都缺 |
| ssh-agent 登录 | `agentpath` | **无**（`auth.SshAgent` 死代码） | 硬缺口 |
| 登录后回调命令 | `callback-shells{cmd,delay}` | **无** | 硬缺口 |
| 端口转发 | 无（[#20](https://github.com/yinheli/sshw/issues/20) wontfix） | local / reverse / dynamic（`cmd/tunnel_cmd.go:28-118`），SOCKS5 仅 NO AUTH | mysshw 更强 |
| 批量执行 | 无 | `exec`（`--timeout/--parallel/--no-pty/--dry-run/-f`）+ 流式 JSON 事件 | mysshw 更强 |
| 文件传输 | 无 | `copy`（SCP，单文件；下载限单节点，`cmd/copy_cmd.go:156-160,180-183`）；sftp/rsync 无（`TODO.md:292`） | mysshw 更强但有缺口 |
| 密码保护 | 明文 YAML（[#47](https://github.com/yinheli/sshw/issues/47) wontfix） | bcrypt / bcrypt-pepper / `${ENV}` / 文件级 Argon2id+AES-256-GCM | mysshw 更强（但迁移器会破坏加密配置） |
| 配置同步 | 无 | SCP / WebDAV / S3 + 端到端加密 | mysshw 更强 |
| AI 集成 | 无 | `mcp`（stdio，9 工具）+ 全命令 `-o json` | mysshw 更强（对 sshw 画像是超集） |
| 主机指纹 | 无校验（promptui 时代） | TOFU + 严格校验 + `hostkey` 管理（`ssh/hostkey.go:210-221,289-309`） | 更安全，但首次连接/轮换需学习成本 |
| 平台 | 官方未提 Windows（[#37](https://github.com/yinheli/sshw/issues/37) wontfix、[#53](https://github.com/yinheli/sshw/issues/53) open） | 官方标注 Windows 原生"不推荐"，推荐 Docker（`readme.zh.md:7,66-74`） | Windows 用户两边都不顺 |
| 分发 | Releases 二进制 | Releases + Docker；无 CI / 无 `go install` / 无 Homebrew / Scoop（`TODO.md:272-275`） | mysshw 更弱 |
| 维护节奏 | 2 年 1 版（v1.1.1 2022-08 → v1.1.2 2024-12-31），最后提交仅 dependabot | 2026 年 3 版 | mysshw 更活跃 |
| 社区 | 802 star / 94 fork / 18 contributor / 4 open issue | 9 star / 3 fork / 1 contributor / 0 issue / 0 discussion | mysshw 显著更弱 |

---

## 4. 建议路线图（按投入产出排序）

### P0 — 立刻做（合计 ≈ 1–2 天，直接解除"换不动"）

| 编号 | 动作 | 成本 | 收益 | 验证方式 |
|---|---|---|---|---|
| R1 | **修 `yml` 写入目标**：`appendToConfigFile` 改用 `config.GetCfgPath(config.CFG_PATH)`（`cmd/yml_cmd.go:189`），并为 `appendToConfigFile` 补单元测试（`--cfg` 指定 / 默认 / 已有配置 / 空配置 四态） | ~1h | 迁移从"必然失败"变为可用；顺带修好 `init` 与首次运行向导（`cmd/init_cmd.go:49,342-357`） | `go test ./cmd -run TestAppendToConfigFile`；在临时目录实跑 `mysshw yml -f sample.yml` 后 `mysshw list -o json` 能列出节点 |
| R2 | **迁移器补齐与告警**：`jump`→`proxy`；`agentpath`/`callback-shells` 明确 warn（暂不支持）；嵌套 `children` 展平为 `groups`（如 `a/b`）+ warn；未知 key 逐条 warn（`yaml.Decoder.KnownFields(true)` 或手工比对）；`port: "22"` 兼容；TOML 改用双引号基本字符串 + `strconv.Quote` 正确转义（`cmd/yml_cmd.go:176-182`）；组名同样转义；写入前用现有解析器做往返校验，失败不落盘 | ~0.5–1 天 | 消除"静默丢字段"与"整份配置解析失败"两类致命摩擦 | 构造含 `'`、`\`、`jump`、`children`、`agentpath` 的样例 YAML，迁移后 `mysshw config check` 无 error、`mysshw list -o json` 节点数与源一致 |
| R3 | **加载期展开 `~`/`$HOME`**：`config/validated_config.go:114-121` 复用 `ssh/client.go:120-124` 的展开逻辑（把展开函数下沉到 `config` 包） | ~2h | 解除 sshw 最常见 `keypath: ~/.ssh/id_rsa` 的硬阻断 | 单元测试：`keypath = "~/.ssh/id_rsa"` 通过校验；`$HOME/...` 同理 |
| R4 | **放宽 `--cfg` 文件名约束或改文档**：`config/config.go:157-160` 与 `readme.zh.md:117,514` 二者取一 | ~1h | 文档示例不再被拒；自定义路径可用 | `mysshw -c /tmp/custom.toml list -o json` 成功 |
| R5 | **`--dry-run` + 幂等 + 自检 + 回滚**：`mysshw yml --dry-run` 打印将写入的 TOML 与 diff；同名节点跳过/覆盖；迁移后自动跑 `mysshw list -o json` 校验；新增 `mysshw config restore <bak>` | ~0.5 天 | 迁移可预览、可重复、可回退，谨慎型用户敢用 | 同一 YAML 连续执行两次，节点数不变；`--dry-run` 不产生文件与备份 |

### P1 — 1–2 周内（直接对冲"能力倒退"与"手感倒退"）

| 编号 | 动作 | 成本 | 收益 | 验证方式 |
|---|---|---|---|---|
| R6 | **`mysshw connect <name\|alias>`**：非菜单直连交互 shell，复刻 `sshw <alias>`（复用 `ssh.NewClient` + `Login`） | ~0.5 天 | 补上最高频用法，迁移后肌肉记忆不用改 | 本地 sshd 容器 e2e：`mysshw connect web01` 进入 shell |
| R7 | **ssh-agent 登录**：把 `auth.SshAgent` 接进 `genSSHConfig`（`ssh/client.go:117-176`），新增 per-node `agent = true`（Windows 走 `\\.\pipe\openssh-ssh-agent`） | ~0.5–1 天 | 解除 `agentpath` 用户的硬缺口；消除"文档说支持、代码不支持"的自相矛盾 | 启动 agent + `ssh-add` 后免密登录；无 agent 时优雅降级 |
| R8 | **读 `~/.ssh/config`**：`mysshw --ssh-config` 或节点字段 `ssh_config_host = "web01"`，解析 `Host/HostName/User/Port/IdentityFile/ProxyJump`（`ProxyCommand` 可先只支持 `ProxyJump`） | ~1–2 天 | 命中 sshw 用户最强诉求（[#12](https://github.com/yinheli/sshw/issues/12)，7 👍，wontfix） | 对一份真实 `~/.ssh/config` 生成 `mysshw list -o json`，字段与 `ssh -G` 一致 |
| R9 | **菜单体验修整**：`.Filtering(true)` + 用纯文本作为 `option.Key`（去掉 ANSI，`ssh/cmd.go:72-92`）；`.Height()` 分页；实现 `q` 退出并与 `readme.zh.md:70` 一致；`Choose` 正确传播中断错误（非 0 退出码，`ssh/cmd.go:105-112`）；`cmd/table.go` 用 `runewidth` 计算列宽；清屏改为可选（`--no-clear`） | ~0.5–1 天 | 日常手感不低于 sshw；中文表格不再错位 | 50 个节点下搜索 `user@host` 命中；中文组名表格对齐；`q` 与 `ctrl+c` 均以非 0 退出 |
| R10 | **修文档与代码不符**：Windows 章节"scp 二进制调用"（`readme.zh.md:68,71` vs `cmd/sync_cobra.go:245` 纯 Go）、`--cfg` 示例（`readme.zh.md:514`）、`q|Q` 退出（`readme.zh.md:70`）、`TODO.md:79,81` 的 ✅ 标记 | ~1h | 新用户第一步不再踩坑；避免"文档不可信"的印象 | 逐条对照 README 与代码 |

### P2 — 1–2 月（信任与获客）

| 编号 | 动作 | 成本 | 收益 | 验证方式 |
|---|---|---|---|---|
| R11 | **CI + 自动化发版**：GitHub Actions（`go build ./...` + `go test ./...`，Linux/macOS/Windows 矩阵），Release 由 CI 产出（去掉手工脚本 + PAT，`scripts/publish_release.py`） | ~1 天 | 补上"敢不敢用"的最大短板；防止 R1 类回归 | PR 上三平台绿灯；tag 推送自动出 Release |
| R12 | **可安装分发**：module path 改为 `github.com/cnphpbb/mysshw` 使 `go install ...@latest` 可用；Homebrew tap + Scoop manifest（`TODO.md:273-275` 已列） | ~0.5–1 天 | 安装门槛从"找 Release 页面"降到一条命令 | `go install`、`brew install`、`scoop install` 实测 |
| R13 | **一页迁移指南** `docs/migrate-from-sshw.md`：字段映射表（含 `jump`/`agentpath`/`callback-shells`/`children` 处理）、前后对比、3 分钟上手、常见错误（`~` keypath、`'`/`\` 转义、加密配置）、回滚方式；README 顶部加入口 | ~0.5 天 | 把"换不动"变成"照着做 3 分钟" | 找 1 位真实 sshw 用户照文档实跑并记录卡点 |
| R14 | **上游可见性**：在 README/文档中明确致谢并链接 [yinheli/sshw](https://github.com/yinheli/sshw)（MIT），说明"现代化重写"定位；在 sshw 的 [#90](https://github.com/yinheli/sshw/issues/90)/[#61](https://github.com/yinheli/sshw/issues/61) 等 open issue 下做一次低侵入告知（提供迁移路径，而非推销） | ~1h | 让 sshw 用户能搜到 mysshw；把"fork 分流"（[cooker/sshw](https://cooker.github.io/sshw/) 等）的一部分用户吸引过来 | 文档评审；issue 回复后观察 star/issue 变化 |
| R15 | **登录后回调命令**：`post_login_cmd` + `post_login_delay`（对齐 `callback-shells`） | ~0.5 天 | 补齐最后一个 sshw 独有能力 | e2e：登录后自动执行 `tmux attach` |

### P3 — 按需排期（当前 sshw 用户未明确诉求）

- sftp / 目录与多文件传输（`copy` 目前单文件、下载限单节点）
- 标签 / 多组（现在只有单层 `groups`，`list --group` 精确且区分大小写）
- per-node 连接超时（现在硬编码 10s，`ssh/client.go:219`）、连接重试 / 退避
- 配置热重载（`cmd/runssh_cmd.go:21` 只加载一次）、日志文件（`config/config.go:27` `//LOG_PATH` 已注释）
- 系统钥匙串 / Credential Manager 集成
- SOCKS5 认证（`TODO.md:413`）

---

## 5. 事实 / 推断 / 未找到证据

### 5.1 关键【事实】（可在引用位置核对）

- `mysshw yml` 写入目标解析为当前工作目录：`cmd/yml_cmd.go:189` 调 `config.GetCfgPath("")`，`config/utils.go:60-79` 对空串走"相对路径"分支并 `path.Join(currentDir, "")`。
- `WriteTomlWithBackup` 对已存在路径先 `os.Rename` 再写：`config/backup_config.go:52-70`。
- 加载期 keypath 存在性校验不展开 `~`：`config/validated_config.go:114-121`；展开仅在连接期：`ssh/client.go:120-124`。
- TOML 单引号字面量中插入 `\'`/`\\`：`cmd/yml_cmd.go:176-182`。
- 交互登录认证链无 ssh-agent：`ssh/client.go:117-176`；`auth.SshAgent`（`auth/auth.go:66`）全仓无调用。
- 无 `~/.ssh/config` / ProxyCommand 支持：全仓 `*.go` 检索 0 命中。
- 无 `connect`/`ssh`/`login` 子命令：`cmd/*.go` 的 `Use:` 清单。
- huh 未启用 `.Filtering(true)`：全仓 `Filtering(` 0 命中；选项文本含 lipgloss 颜色码：`ssh/cmd.go:72-92`。
- `--cfg` 文件名硬约束：`config/config.go:157-160`（与 `readme.zh.md:117,514` 冲突）。
- 非测试代码无 `os/exec`（Windows 文档"scp 二进制调用"不成立）：检索仅命中 `cmd/config_cmd_test.go:7,50,107`、`cmd/mcp_cmd.go:720` 注释。
- 无 `.github/`、无 CI（`TODO.md:272`）；`go.mod:1` = `module mysshw`；无 Homebrew/Scoop（`TODO.md:273-275`）。
- 社区规模：sshw 802 star / 94 fork / 18 contributor / 4 open issue；mysshw 9 star / 3 fork / 1 contributor / 0 issue / 0 discussion（2026-12-05 读取）。
- sshw 维护状态：最后提交 2026-02-16 仅 dependabot；v1.1.2 = 2024-12-31，v1.1.1 = 2022-08-24；18 个功能/缺陷 issue 被 wontfix；[#90](https://github.com/yinheli/sshw/issues/90) 提交 10 个月 0 回复；PR #97/#98 被关闭未合。

### 5.2 关键【推断】（未实测）

- Unix 上 `mysshw yml` 会把用户当前目录重命名为 `<dir>.<ts>.bak` 并在原路径写出一个文件；Windows 上对进程 CWD 目录 `os.Rename` 通常被拒 → 报 `failed to backup existing config`，迁移必然失败且无产物。
- huh 过滤态下，跨颜色段的 `user@host`、`name(alias)` 搜不到（机制为事实，结果为推断）。
- 节点多时无分页导致整表渲染的观感；非 TTY 下表单的实际行为；Windows fd 取法不一致的后果；`C:foo`/UNC 路径未被识别为绝对路径的后果。
- "没坏就别换"是 sshw 用户的主流心态（基于冻结但稳定的事实 + fork 分流现象）。
- sshw 用户画像与 mysshw 主打能力不匹配（基于 issue 引语与 README 侧重点）。

### 5.3 【未找到证据】

- Reddit / HN / V2EX / 掘金 / 少数派 上关于 sshw 的第一人称评价。
- sshw 的总安装量、star 增长曲线。
- 任何"sshw 用户明确拒绝迁移到 mysshw"的公开讨论（mysshw 0 issue / 0 discussion）。
- 仓库内上游 sshw 的 URL / 作者 / 致谢 / fork 说明。
- 仓库内真实的 sshw 配置样本（无法验证嵌套组 / 顶层 server / 字符串型 port 的真实分布）。
- `mysshw yml` 在 Windows / Unix 上的实际失败形态与 yaml.v3 的具体报错文本（沙箱内无法执行二进制）。
- sshw 的 4 个 open PR 仅核实 #99 / #100。

---

## 6. 证据索引

### 6.1 外部来源

- [yinheli/sshw 仓库](https://github.com/yinheli/sshw) ｜ [API](https://api.github.com/repos/yinheli/sshw) ｜ [README](https://raw.githubusercontent.com/yinheli/sshw/master/README.md) ｜ [config.go](https://raw.githubusercontent.com/yinheli/sshw/master/config.go) ｜ [cmd/sshw/main.go](https://raw.githubusercontent.com/yinheli/sshw/master/cmd/sshw/main.go)
- [sshw releases](https://api.github.com/repos/yinheli/sshw/releases?per_page=5) ｜ [sshw issues（全部）](https://api.github.com/search/issues?q=repo:yinheli/sshw+type:issue&per_page=100&sort=created&order=asc)
- [cnphpbb/mysshw API](https://api.github.com/repos/cnphpbb/mysshw) ｜ [mysshw releases](https://api.github.com/repos/cnphpbb/mysshw/releases?per_page=5) ｜ [v26.10.25.0](https://github.com/cnphpbb/mysshw/releases/tag/v26.10.25.0)
- [sshw 名称检索（425 个仓库）](https://api.github.com/search/repositories?q=sshw+in:name&sort=stars&order=desc)
- 第三方：[hysenlabs 评测](https://hysenlabs.com/projects/yinheli-sshw) ｜ [jishuzhan 介绍](https://jishuzhan.net/article/2081558166964936706) ｜ [codercto 2018 报道](https://www.codercto.com/a/20517.html) ｜ [cooker/sshw（活跃 fork）](https://cooker.github.io/sshw/) ｜ [libraries.io](https://libraries.io/go/github.com%2Fyinheli%2Fsshw)
- 用户原声（sshw issues）：[#12](https://github.com/yinheli/sshw/issues/12) ｜ [#20](https://github.com/yinheli/sshw/issues/20) ｜ [#31](https://github.com/yinheli/sshw/issues/31) ｜ [#33](https://github.com/yinheli/sshw/issues/33) ｜ [#35](https://github.com/yinheli/sshw/issues/35) ｜ [#37](https://github.com/yinheli/sshw/issues/37) ｜ [#46](https://github.com/yinheli/sshw/issues/46) ｜ [#47](https://github.com/yinheli/sshw/issues/47) ｜ [#53](https://github.com/yinheli/sshw/issues/53) ｜ [#61](https://github.com/yinheli/sshw/issues/61) ｜ [#80](https://github.com/yinheli/sshw/issues/80) ｜ [#90](https://github.com/yinheli/sshw/issues/90)

### 6.2 仓库内部（`D:\mydata\cnphpbb\6t7git\mysshw`）

- 迁移器：`cmd/yml_cmd.go:34-211`（`:59-64` `--cfg` 处理、`:106-121` 源结构、`:124-182` 转换与转义、`:187-211` 写入）
- 路径解析：`config/utils.go:11-79`；配置加载与文件名约束：`config/config.go:140-199`
- 校验：`config/validated_config.go:80-124`；备份与原子写：`config/backup_config.go:11-141`
- 数据模型：`config/model_config.go:240-322`
- 交互与认证：`cmd/runssh_cmd.go:18-59`；`ssh/cmd.go:31-118`；`ssh/client.go:105-247,362-374,565-570`；`auth/auth.go:20-80`
- 输出与表格：`cmd/table.go:35-64`；`cmd/output.go:25-74`
- 文档：`readme.zh.md:7,66-74,110-117,135,159,171,514,544,549-550,791-803,1203-1210,1335`；`TODO.md:78-81,94,272-275,292,413`
- 过程报告（本次分析产物）：`reports/mysshw-config-migration-audit.md`（迁移器 36 条结论）、`reports/mysshw-runtime-audit.md`（运行时/能力/Windows/分发）

---

## 7. 复现方法与局限

1. **外部数据**：GitHub API 与 raw 文件经 `web_fetch` 读取（pwsh 直连 api.github.com SSL 握手失败）；数值会随时间变化，本报告为 2026-12-05 快照。
2. **内部数据**：全部来自静态阅读源码；沙箱内 `go` 与 `git.exe` 不可执行（named pipe 被拒），因此**未编译、未运行、未实机验证**。
3. **建议的最小验证集**（在有 Go 环境的机器上执行）：
   ```bash
   go build ./... && go test ./...
   # 迁移器冒烟
   mkdir /tmp/mig && cd /tmp/mig
   printf -- "- name: g1\n  children:\n  - { name: s1, user: root, host: 127.0.0.1, keypath: ~/.ssh/id_rsa }\n" > .sshw.yml
   mysshw yml -f .sshw.yml ; echo "exit=$?" ; ls -la
   mysshw list -o json
   ```
   预期（当前代码）：Windows 报 `failed to backup existing config`；Unix 上 `/tmp/mig` 被改名且原路径变成一个 TOML 文件；`keypath: ~/.ssh/id_rsa` 在 `ValidateConfig` 阶段报错。
4. **本报告未覆盖**：mysshw 的性能、并发稳定性、sync 三协议的实际可靠性、MCP 在真实 AI 客户端中的表现——这些属于"用了之后好不好"的范畴，不在"迁不迁"这一问之内。
