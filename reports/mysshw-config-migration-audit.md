# mysshw 配置与迁移链路只读核查（子任务 A：yml 迁移 / YAML→TOML / 默认路径 / 破坏性 / 上游线索）

- 核查对象：`D:\mydata\cnphpbb\6t7git\mysshw`（只读，未修改源码，未执行 git 提交/推送）
- 行号以当前工作区文件内容为准；引用格式 `相对路径:行号`
- 规划模型假设核对：① 工作区根即仓库根（成立，含 `cmd/`、`config/`、`ssh/`、`readme.zh.md`、`TODO.md`、`go.mod`）；② 行号按当前文件（成立）；③ 目标点名文件均存在，未拆分（`cmd/yml_cmd.go`、`config/*.go` 全部存在）；④ 输出中文 UTF-8（成立）。无假设需要修正。
- 检索范围与关键词：全仓 `*.go` / `*.md` / `go.mod`，关键词 `sshw`、`yml`、`yaml`、`toml`、`migrat`、`import`、`GetCfgPath`、`getConfigPath`、`keypath`、`CFGPATH`、`CFG_PATH`、`expandHomeDir`、`MSEC`、`upstream`、`legacy`、`原 sshw`。

---

## 0. 结论总表（三列：结论 / 证据 / 事实或推断）

| # | 结论 | 证据（file:line） | 事实/推断 |
|---|------|-------------------|-----------|
| 1 | `mysshw yml -f <path>` 是唯一的迁移入口；`-f/--file` 被标记为必填，同时 `Args` 又接受位置参数（位置参数路径实际不可用） | `cmd/yml_cmd.go:34-42`、`cmd/yml_cmd.go:44-49`、`cmd/yml_cmd.go:99-103`（`YMLCmd.MarkFlagRequired("file")`）、`cmd/cobra_cmd.go:171` | 事实（代码）；「位置参数不可用」为推断（cobra 在 RunE 前校验必填 flag，未实测） |
| 2 | 源 YAML 结构被硬编码为「顶层组数组 + `children`」，仅识别 8 个字段 | `cmd/yml_cmd.go:106-121`（`YMLServerGroup{Name, Children}`、`YMLServer{name,alias,host,user,port,keypath,passphrase,password}`）、示例注释 `cmd/yml_cmd.go:14-31` | 事实 |
| 3 | 字段映射：group.name→`[[nodes]] groups`；children[].name/alias/host 总是输出；user 空则省略；port ≤0 写成 22；password/keypath/passphrase 非空才输出 | `cmd/yml_cmd.go:128-170`（`groups = "%s"`:132；`[[nodes.ssh]]`:137；alias:138；host:139；name:140；user:143-145；port:147-152；password:154-156；keypath:158-160；passphrase:162-164） | 事实 |
| 4 | 转换后落到的 TOML 键与 schema 对齐（`nodes`/`nodes.ssh`/`keypath` 全小写） | `config/model_config.go:253-284`（`Nodes.Groups`/`SSHNodes`、`SSHNode` 各 toml tag）、`config/model_config.go:93-135`（默认模板示例） | 事实 |
| 5 | 任何其他 YAML key 被**静默丢弃**（`yaml.Unmarshal` 非 strict，无 `KnownFields`，无任何 warning 输出） | `cmd/yml_cmd.go:73-76`、`cmd/yml_cmd.go:11`（`gopkg.in/yaml.v3`） | 事实（代码）；「上游 sshw 是否真有这些 key」需外部核实（推断） |
| 6 | 不支持：mysshw 侧字段（`proxy`、`strict_host_key_checking`、`rotate_known_hosts`、`[sync]`、`known_hosts_path`、`backup_keep`）在转换器中完全不存在 | `cmd/yml_cmd.go:112-121` 对比 `config/model_config.go:257-284`、`config/model_config.go:176-212` | 事实 |
| 7 | 不支持嵌套组（`children` 内再嵌套被忽略）、不支持多文档 YAML（`yaml.Unmarshal` 只解第一个文档）、不支持「顶层直接是 server」的写法（会变成无 children 的组） | `cmd/yml_cmd.go:106-121`、`cmd/yml_cmd.go:73-76`；无 children 的组会被硬校验拒绝 `config/validated_config.go:82-88` | 事实（代码）+ 推断（上游是否存在这些写法需外部核实） |
| 8 | **转义 bug**：`escapeTomlString` 在 TOML **单引号字面量字符串**里插入 `\'` 与 `\\`；TOML 字面量字符串不支持任何转义 → 含 `'` 的值生成**非法 TOML**（整份配置解析失败），含 `\` 的值被翻倍（Windows `keypath: C:\Users\...` 变成 `C:\\Users\\...`） | `cmd/yml_cmd.go:137-164`（全部用 `'%s'`）、`cmd/yml_cmd.go:176-182`（`ReplaceAll(s,"\\","\\\\")`、`ReplaceAll(s,"'","\\'")`）；测试把错误行为断言为期望 `cmd/yml_cmd_test.go:114-135` | 事实（代码+测试）；「TOML 规范后果」为事实性规范推断，未实测解析器报错文本 |
| 9 | group 名完全未转义：`groups = "%s"` → 组名含 `"`、`\`、换行即生成非法 TOML | `cmd/yml_cmd.go:130-132` | 事实 |
| 10 | 值含换行（YAML 多行块标量）→ 单行字面量字符串非法，转换器不做处理 | `cmd/yml_cmd.go:137-164`（无换行处理） | 事实 |
| 11 | 明文密码直通，且 `${...}` 语义被改写：mysshw 运行时对 `password`/`passphrase` 做 `${VAR}` 解析 → 迁移后含 `${...}` 的密码被当 env 引用静默替换 | 写入 `cmd/yml_cmd.go:154-164`；解析 `config/env.go:31-51`、`ssh/client.go:140`、`ssh/client.go:158`；明文只给 warn `config/config_check.go:204-212` | 事实 |
| 12 | **硬阻断**：`keypath` 在配置加载时做存在性硬校验且**不展开 `~`**（展开只在连接时）→ sshw 常见的 `keypath: ~/.ssh/id_rsa` 迁移后 `ValidateConfig` 报错，mysshw 无法启动；而 mysshw 自己的文档/提示却推荐 `~` | 硬校验 `config/validated_config.go:115-121`（仅把 `\`→`/`，随后 `os.Stat`）；展开 `ssh/client.go:120-124`（`expandHomeDir`）；加载链 `config/config.go:62-72`、`config/config.go:205`；推荐 `~` 的文档 `readme.zh.md:135`、`readme.zh.md:159`、`cmd/sync_cobra.go:220` | 事实 |
| 13 | 其他硬校验：组名空 / 组无节点 / 节点缺 name / 缺 host 都会让整份配置加载失败；`port < 0` 被转换器静默改成 22 | `config/validated_config.go:80-107`、`cmd/yml_cmd.go:147-152` | 事实 |
| 14 | 旧默认路径 `~/.sshw.yml` **不会被自动探测或自动迁移**：全仓无任何代码读取该路径，只有 yml 子命令在用户显式 `-f` 时读取 | `cmd/yml_cmd.go:37-42`、`cmd/yml_cmd.go:51-57`（空路径直接报错）、`readme.zh.md:549`；grep `sshw\.yml|\.sshw` 仅命中 `cmd/yml_cmd.go` 与文档 | 事实 |
| 15 | 新默认路径 `~/.mysshw.toml`；readme 声明 4 个候选位置；`--cfg/-c` 为全局持久 flag | `config/config.go:25`、`config/model_config.go:5`、`readme.zh.md:110-117`、`cmd/cobra_cmd.go:161` | 事实 |
| 16 | 配置文件名强校验：必须以 `mysshw.toml` 或 `mysshw` 结尾 → 转换产物若命名为 `sshw.toml` / `nodes.toml` 会被直接拒绝 | `config/config.go:157-160` | 事实 |
| 17 | 路径解析只展开 `~/`，**不展开 `$HOME`**（与函数注释声称不符）→ `--cfg "$HOME/.mysshw.toml"` 被当相对路径落到 CWD | `config/utils.go:49-51`（注释称支持 `$HOME`）vs `config/utils.go:64-77`（switch 仅 `~/`、`/`、`:/`、default 相对） | 事实 |
| 18 | 路径平台行为：家目录取 `user.Current().HomeDir`；Windows 靠预先把 `\`→`/` 兼容，`X:/` 判为 Windows 绝对路径；拼接用 `path.Join`（正斜杠） | `config/utils.go:52`、`config/utils.go:26-31`、`config/utils.go:14`、`config/utils.go:58`、`config/utils.go:70-72`、`config/utils.go:79` | 事实 |
| 19 | **最高危：写入目标错误**。`appendToConfigFile` 用 `config.GetCfgPath("")`，而 `getConfigPath("")` 对空串走 default 分支返回**当前工作目录**；RunE 里设置的 `config.CFG_PATH = cfgPath` 完全不参与写入路径 → `--cfg` 被忽略，文档承诺的「追加到 mysshw.toml」不成立 | `cmd/yml_cmd.go:61-64`、`cmd/yml_cmd.go:187-192`（`config.GetCfgPath("")`）、`config/utils.go:45-47`、`config/utils.go:60-79`（`path.Split("")`→dir/file 皆空→default→`path.Join(cwd,"")`=cwd） | 事实（代码路径）；OS 层后果为推断（未实测） |
| 20 | 上述目标的破坏性：`WriteTomlWithBackup` 先 `os.Stat(path)`（目录存在→成功）→ `os.Rename(CWD → CWD.<ts>.bak)` → 再把**文件**写到原目录路径。Unix 上等于把用户当前目录改名并在原位置生成同名文件；Windows 上对进程 CWD 目录改名通常被拒 → 命令报 `failed to backup existing config`，迁移必然失败且无产物 | `config/backup_config.go:52-70`（Stat:53、Rename:57、write:69）、`config/backup_config.go:111-116`、`cmd/yml_cmd.go:85-87`（错误包装） | 事实（代码）+ 推断（Unix/Windows 实际系统调用结果，未实测） |
| 21 | 同一 bug 影响首次运行向导：`IsFirstRun()` 对 CWD 做 `os.Stat` 恒成功 → 首次运行向导与 What's New **永不触发**；`mysshw init` 也会把配置写到 CWD 路径 | `cmd/init_cmd.go:49`、`cmd/init_cmd.go:342-357`、`cmd/cobra_cmd.go:60-74` | 事实（代码）+ 推断（运行时表现，未实测） |
| 22 | 该行为是长期存在的，不是 v26.10.24 的新回归：重构前 `getConfigPath` 同样把空串 join 到 CWD（且有把 `CFG_PATH` 改成 CWD 的副作用），去副作用后行为未变 | `git show 17d853e -- config/utils.go`（diff：仅删除 `CFG_PATH = path.Join(...)` 赋值，default 分支不变）、`changelog.v26.10.24.md:90-96` | 事实（git 历史，只读查看） |
| 23 | 备份与回滚：目标存在时先 rename 成 `<path>.<YYYYMMDD_HHMMSS>.bak` 再写新内容，保留 `backup_keep`（默认 5）个，超出自动删除；**没有自动回滚命令** | `config/backup_config.go:11-12`、`config/backup_config.go:52-70`、`config/backup_config.go:75-96`、`config/model_config.go:181-184` | 事实 |
| 24 | 源 YAML 只读（不删、不改名、不覆盖）→ 源侧可回滚 | `cmd/yml_cmd.go:67`（`os.ReadFile`） | 事实 |
| 25 | 无 dry-run、无写后校验：转换结果不经过 `validateAndSerialize` 的往返解析校验，直接把字符串交给 `WriteTomlWithBackup`；写完不 re-parse，不查重名/重复组/凭据 | `cmd/yml_cmd.go:194-211`；对比有校验的路径 `config/writer.go:50-74`、`config/writer.go:108-117` | 事实 |
| 26 | 非幂等：重复执行会把同一批节点再追加一遍（读全文件 + 拼接），无去重 → 重复组/重复节点 | `cmd/yml_cmd.go:194-207` | 事实 |
| 27 | 会破坏加密配置：若目标文件是 `MSEC` 密文，append 会把明文 TOML 拼到密文尾部；`IsEncryptedFile` 只看头部 magic → 之后解密必然失败，只能靠 `.bak` 手工恢复 | `cmd/yml_cmd.go:194-207`、`config/encrypt.go:67-71`、`config/config.go:171-177`、`config/config.go:214-225` | 事实（代码）+ 推断（解密失败的具体报错未实测） |
| 28 | 错误可定位性差：错误信息不含目标路径；成功提示不打印写入路径，且残留「restart mysshw service」（mysshw 不是服务） | `cmd/yml_cmd.go:69`、`cmd/yml_cmd.go:75`、`cmd/yml_cmd.go:81`、`cmd/yml_cmd.go:86`、`cmd/yml_cmd.go:90-91` | 事实 |
| 29 | 写入权限 0600；Windows 上 chmod 为 no-op，权限由 NTFS ACL 控制 | `config/backup_config.go:108-116`、`config/backup_config.go:118-141`、`readme.zh.md:171`、`readme.zh.md:500` | 事实 |
| 30 | 文档层面几乎没有迁移说明：readme 中 `yml` 章节只有 3 行，无字段映射表、无限制说明、无「转换后需手工做什么」；TODO 只把它记为「✅ sshw YAML 配置导入」 | `readme.zh.md:1203-1210`、`readme.zh.md:548-550`、`readme.md:1207-1211`、`TODO.md:94`、`cmd/cobra_cmd.go:142-143` | 事实 |
| 31 | 测试只覆盖纯函数（`escapeTomlString` / `convertYAMLToTOML`），**没有任何测试覆盖 `appendToConfigFile` 写入路径** → 上述写入目标 bug 不会被 CI 发现 | `cmd/yml_cmd_test.go:10-149`（无 `appendToConfigFile` 调用）；`config/config_test.go:12-44`（无 `GetCfgPath("")` 用例） | 事实 |
| 32 | 上游 sshw 身份在仓库内**无法确认**：无上游 URL、无作者、无致谢、无 fork 说明；仅有「the original sshw project」「旧版 sshw」「legacy sshw」这类措辞 | `cmd/yml_cmd.go:33-42`、`readme.zh.md:1203-1205`、`readme.md:1207`；grep `empty1ee|yankeguo|sshw\.git|upstream|原 ?sshw` 仅命中 mysshw 自身仓库地址与上述措辞 | 事实（未找到证据：已检索全部 `*.md`/`*.go`/`go.mod`） |
| 33 | mysshw 自身身份线索：module path 为 `mysshw`（非 `github.com/cnphpbb/mysshw`）→ `go install github.com/cnphpbb/mysshw@latest` 不可用；仓库地址与作者可确认 | `go.mod:1`、`TODO.md:275-279`、`AGENTS.md:7-9`、`readme.zh.md:38`、`analysis.md:26`、`config/config.go:1-8` | 事实 |
| 34 | YAML 依赖仅用于迁移：`gopkg.in/yaml.v3 v3.0.1`，readme 依赖清单标注用途为「YAML migration」 | `go.mod:22`、`readme.md:1352` | 事实 |
| 35 | YAML→TOML 语法/类型成本：YAML 隐式类型 + 缩进 + flow 映射必须重写为 TOML 表数组；`port` 必须是 int（`port: "22"` 触发 yaml TypeError → 整次迁移中止）；TOML 侧 `port` 也是 int；注释全部丢失（只保留一行 `# 组名`）；多行字符串不支持 | flow 写法示例 `cmd/yml_cmd.go:14-31`；port int `cmd/yml_cmd.go:117`、`config/model_config.go:262`；中止点 `cmd/yml_cmd.go:73-76`；注释 `cmd/yml_cmd.go:129-130`；TOML 数组表 `cmd/yml_cmd.go:132`、`cmd/yml_cmd.go:137`、内联数组示例 `config/model_config.go:167-172` | 事实（代码）；「yaml.v3 对 `!!str`→int 返回 TypeError」为库行为推断（未实测） |
| 36 | YAML 锚点/别名/merge key 由 yaml.v3 自行处理，转换器不特殊处理（可用，但无法在产物中体现） | `cmd/yml_cmd.go:73-76`（仅 `yaml.Unmarshal`） | 推断（未实测） |

---

## 1. yml 迁移命令：字段覆盖与限制

### 1.1 命令名与触发方式

- 命令：`mysshw yml`，注册于 `cmd/cobra_cmd.go:171`；定义 `cmd/yml_cmd.go:34-95`。
- 触发：`-f/--file`（`cmd/yml_cmd.go:101`），且被 `MarkFlagRequired("file")` 标记为必填（`cmd/yml_cmd.go:102`）。
- `Args` 钩子会把 `args[0]` 赋给 `ymlFilePath`（`cmd/yml_cmd.go:44-49`），`PreRunE` 只检查非空（`cmd/yml_cmd.go:51-57`）。由于必填 flag 校验在 `RunE` 之前完成，仅传位置参数（`mysshw yml ~/.sshw.yml`）预期会报 `required flag(s) "file" not set`（推断，未实测）。
- 无 dry-run、无 `--force`、无 `--output`、无「仅打印转换结果」选项（`cmd/yml_cmd.go:99-103` 是全部 flag）。

### 1.2 读取的源 YAML 结构

```go
// cmd/yml_cmd.go:106-121
type YMLServerGroup struct {
	Name     string      `yaml:"name"`
	Children []YMLServer `yaml:"children"`
}
type YMLServer struct {
	Name       string `yaml:"name"`
	Alias      string `yaml:"alias,omitempty"`
	Host       string `yaml:"host"`
	User       string `yaml:"user,omitempty"`
	Port       int    `yaml:"port,omitempty"`
	KeyPath    string `yaml:"keypath,omitempty"`
	Passphrase string `yaml:"passphrase,omitempty"`
	Password   string `yaml:"password,omitempty"`
}
```

作者假定的 sshw 格式写在文件头注释（`cmd/yml_cmd.go:14-31`）：顶层是组数组，组内 `children` 是行内 flow 映射的 server 列表。**仓库内没有任何真实 sshw 配置样本**（未找到证据：已检索 `example/`、`docs/`、全部 `*.md`）。

### 1.3 逐字段映射表（转换器实际行为）

| 源 YAML | 目标 TOML | 条件 | 证据 |
|---|---|---|---|
| `name`（组） | `[[nodes]]` + `groups = "<name>"` | 总是（双引号、**未转义**） | `cmd/yml_cmd.go:130-132` |
| `children[].alias` | `alias = '<v>'` | 总是（空值也输出 `alias = ''`） | `cmd/yml_cmd.go:138` |
| `children[].host` | `host = '<v>'` | 总是 | `cmd/yml_cmd.go:139` |
| `children[].name` | `name = '<v>'` | 总是 | `cmd/yml_cmd.go:140` |
| `children[].user` | `user = '<v>'` | 仅非空（空 → 省略 → 运行时默认 root，`config/model_config.go:287-292`） | `cmd/yml_cmd.go:143-145` |
| `children[].port` | `port = <int>` | `>0` 用原值，否则写 `port = 22`（含负数） | `cmd/yml_cmd.go:147-152` |
| `children[].password` | `password = '<v>'` | 仅非空（**明文直写**） | `cmd/yml_cmd.go:154-156` |
| `children[].keypath` | `keypath = '<v>'` | 仅非空（**不展开 `~`**） | `cmd/yml_cmd.go:158-160` |
| `children[].passphrase` | `passphrase = '<v>'` | 仅非空 | `cmd/yml_cmd.go:162-164` |
| 其它任何 key | — | **静默丢弃** | `cmd/yml_cmd.go:73-76`（非 strict Unmarshal） |
| 注释 | 仅保留一行 `# <组名>` | 其余全部丢失 | `cmd/yml_cmd.go:129-130` |

### 1.4 转换后落到的 TOML 键

`[[nodes]] groups` + `[[nodes.ssh]] {alias,host,name,user,port,password,keypath,passphrase}`，与 `config/model_config.go:253-284` 的 `Nodes`/`SSHNode` tag 完全一致（`keypath` 全小写，见 `config/model_config.go:263`；`[sync]`、`proxy`、`strict_host_key_checking` 等 mysshw 字段转换器不产出）。

### 1.5 限制清单（迁移后会出问题的地方）

1. 转义 bug（结论 8/9/10）：单引号字面量里塞 `\'`/`\\`；组名零转义；换行值不支持。
2. `${}` 语义改写（结论 11）：迁移过来的密码若含 `${...}`，运行时会被当 env 引用。
3. `~` keypath 硬失败（结论 12）。
4. 空组 / 无 children 组 / 缺 name 或 host 的节点 → 整份配置硬校验失败（结论 13）。
5. 未知字段静默丢弃、无任何提示（结论 5）。
6. 写入目标错误、`--cfg` 被忽略（结论 19/20）。
7. 无字段映射表与限制说明（结论 30）；无写入路径测试（结论 31）。

---

## 2. YAML→TOML 迁移成本

| 维度 | sshw（YAML） | mysshw（TOML） | 是否需手工改写 | 证据 |
|---|---|---|---|---|
| 顶层结构 | 组数组 + `children` | `[[nodes]]` + `[[nodes.ssh]]` 两级数组表（或内联数组） | 转换器已处理，但组必须非空且有节点 | `cmd/yml_cmd.go:128-170`、`config/model_config.go:93-172`、`config/validated_config.go:80-97` |
| 行内 flow 映射 | `- { name: x, user: y, host: z }` | 需展开成表或内联表数组 | 转换器已展开 | `cmd/yml_cmd.go:14-31` → `cmd/yml_cmd.go:137-164` |
| 字符串引号 | 单/双引号、裸值均可 | 转换器固定用**单引号字面量**（无转义能力） | 含 `'`、`\`、换行必须手工改 | `cmd/yml_cmd.go:137-164`、`cmd/yml_cmd.go:176-182` |
| 多行字符串 | `|` / `>` 块标量 | 单行字面量/基本字符串（跨行需 `"""`） | **必须手工改** | `cmd/yml_cmd.go:137-164`（无处理） |
| 注释 | 任意位置 | 全部丢失（仅剩 `# 组名`） | 需手工补回 | `cmd/yml_cmd.go:129-130` |
| 锚点/别名/merge key | 支持 | 由 yaml.v3 解析，产物中不体现 | 一般可用（推断） | `cmd/yml_cmd.go:73-76` |
| 数字/布尔/字符串严格性 | 隐式类型 | `port` 必须 int；`port: "22"` 会让整次迁移中止 | **必须手工改** | `cmd/yml_cmd.go:117`、`cmd/yml_cmd.go:73-76`、`config/model_config.go:262` |
| 未知 key | 允许 | 静默丢弃 | 需人工比对源文件 | `cmd/yml_cmd.go:73-76` |
| 密码存储 | 明文 | 明文（warn）/ `${ENV}` / bcrypt / bcrypt-pepper | 迁移后仍是明文，需二次治理 | `cmd/yml_cmd.go:154-156`、`config/config_check.go:204-212`、`readme.zh.md:217-238` |
| 路径写法 | `~/.ssh/id_rsa` 常见 | 加载期硬校验存在性且不展开 `~` | **必须改成绝对路径** | `config/validated_config.go:115-121`、`ssh/client.go:120-124` |

---

## 3. 默认配置路径变化

| 项 | 旧（sshw 风格） | 新（mysshw） | 证据 |
|---|---|---|---|
| 默认文件 | `~/.sshw.yml`（YAML） | `~/.mysshw.toml`（TOML） | `cmd/yml_cmd.go:37-42`、`readme.zh.md:549` / `config/config.go:25`、`config/model_config.go:5` |
| 候选位置 | 无（单一路径） | `~/.mysshw.toml`、`~/.mysshw`、`./.mysshw.toml`、`./.mysshw` | `readme.zh.md:110-117`；viper 搜索路径 `config/config.go:162-166` |
| 文件名约束 | `.sshw.yml` | 必须以 `mysshw.toml` 或 `mysshw` 结尾，否则报错 | `config/config.go:157-160` |
| 自定义 | — | 全局持久 flag `--cfg/-c` | `cmd/cobra_cmd.go:161` |
| 自动探测旧配置 | — | **无**（无任何代码读 `.sshw.yml`） | grep 结果：仅 `cmd/yml_cmd.go` 与文档 |
| 自动迁移 | — | **无**（必须显式 `mysshw yml -f`） | `cmd/yml_cmd.go:51-57` |
| 家目录来源 | — | `user.Current().HomeDir` | `config/utils.go:26-31`、`config/utils.go:52` |
| 平台差异 | — | 统一把 `\`→`/`；`X:/` 判为 Windows 绝对路径；`path.Join` 输出正斜杠；Windows 上 chmod 0600 为 no-op | `config/utils.go:14`、`config/utils.go:58`、`config/utils.go:70-72`、`config/utils.go:79`、`config/backup_config.go:118-127` |
| `$HOME` 支持 | — | **不支持**（只展开 `~/`，与注释不符） | `config/utils.go:49-51` vs `config/utils.go:64-77` |
| 写入路径（yml/init） | — | `GetCfgPath("")` = **当前工作目录**（bug） | `cmd/yml_cmd.go:189`、`cmd/init_cmd.go:49`、`config/utils.go:60-79` |

---

## 4. 迁移的破坏性与可回滚性

| 方面 | 现状 | 证据 | 事实/推断 |
|---|---|---|---|
| 源 YAML | 只读，不删不改名 | `cmd/yml_cmd.go:67` | 事实 |
| 目标文件 | 先 `os.Rename` 成 `<path>.<YYYYMMDD_HHMMSS>.bak`，再写新内容（原文件不丢） | `config/backup_config.go:52-70` | 事实 |
| 备份保留 | `backup_keep`（默认 5），超出自动删除最旧 | `config/backup_config.go:11-12`、`config/backup_config.go:75-96`、`config/model_config.go:181-184` | 事实 |
| 自动回滚 | **无**（只能手工把 `.bak` 改回） | 全仓无回滚命令（grep `rollback|restore` 未命中配置回滚实现） | 事实（未找到证据：已检索 `cmd/`、`config/` 全部 `.go`） |
| dry-run | **无** | `cmd/yml_cmd.go:99-103` | 事实 |
| 写前/写后校验 | **无**（不经 `validateAndSerialize` 往返校验，不 re-parse，不查重名/凭据） | `cmd/yml_cmd.go:194-211` vs `config/writer.go:50-74` | 事实 |
| 幂等性 | **无**（重复执行会重复追加整批节点） | `cmd/yml_cmd.go:194-207` | 事实 |
| 加密配置 | 会被破坏（明文 TOML 拼到 `MSEC` 密文尾部，之后解密失败） | `cmd/yml_cmd.go:194-207`、`config/encrypt.go:67-71`、`config/config.go:171-177` | 事实（代码）+ 推断（报错文本未实测） |
| 写入目标 | **CWD（目录）**，`--cfg` 被忽略；Unix 上会把当前目录改名并生成同名文件，Windows 上大概率直接失败 | `cmd/yml_cmd.go:61-64`、`cmd/yml_cmd.go:187-192`、`config/utils.go:60-79`、`config/backup_config.go:52-70` | 事实（代码）+ 推断（OS 行为未实测） |
| 权限 | 写入 0600；Windows no-op | `config/backup_config.go:108-116`、`config/backup_config.go:118-141` | 事实 |
| 错误可定位性 | 错误不含目标路径；成功提示不打印路径；残留「restart mysshw service」 | `cmd/yml_cmd.go:69/75/81/86/90-91` | 事实 |

---

## 5. 仓库内指向上游 sshw 的线索

| 线索 | 内容 | 证据 | 事实/推断 |
|---|---|---|---|
| module path | `module mysshw`（**不是** `github.com/cnphpbb/mysshw`） | `go.mod:1`、`TODO.md:275-279` | 事实 |
| 上游 URL / 作者 / 致谢 / fork 说明 | **未找到** | 已检索全部 `*.md`、`*.go`、`go.mod`，关键词 `sshw`、`upstream`、`empty1ee`、`yankeguo`、`sshw.git`、`原 sshw`、`legacy`、`original sshw`；仅命中措辞「the original sshw project」(`cmd/yml_cmd.go:37`)、「旧版 sshw」(`readme.zh.md:1203`)、「legacy sshw」(`readme.md:1207`) | 事实（未找到证据） |
| mysshw 自身仓库 | `https://github.com/cnphpbb/mysshw`；远端 `git@6t7.net:cnphpbb/mysshw.git`；作者 DenysGeng `<cnphp@hotmail.com>` | `AGENTS.md:7-9`、`readme.zh.md:38`、`analysis.md:26`、`config/config.go:1-8` | 事实 |
| 迁移功能定位 | TODO 记为「✅ sshw YAML 配置导入」；readme 依赖清单标注 yaml.v3 用途为「YAML migration」 | `TODO.md:94`、`readme.md:1352`、`go.mod:22` | 事实 |
| 迁移功能成熟度 | 只有纯函数单测，**无写入路径测试**；无字段映射文档 | `cmd/yml_cmd_test.go:10-149`、`readme.zh.md:1203-1210` | 事实 |

---

## 6. 未解决 / 需外部核实

1. 上游 sshw 的真实 YAML schema（是否支持 `children` 之外的字段、嵌套组、顶层 server 条目、字符串型 port）——本仓库无法确认，需任务 A 的外部检索结论。
2. `mysshw yml` 在 Windows / Unix 上的实际失败形态（`os.Rename` 对进程 CWD 目录的真实结果）——本次为只读核查，未执行二进制。
3. yaml.v3 对 `port: "22"` 的具体报错文本、以及单引号字面量含 `\'` 时 GuanceCloud/toml 与 viper 的具体解析错误文本——未实测。
4. 仓库内未找到任何真实 sshw 配置样本或迁移前后对照示例（未找到证据：已检索 `example/`、`docs/`、全部 `*.md`）。
