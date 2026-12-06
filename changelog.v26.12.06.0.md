# Changelog v26.12.06.0

## Release Info
- **Tag**: v26.12.06.0
- **Date**: 2026-12-06
- **Previous**: v26.10.25.0
- **Commits**: 21（含 2 个 merge）
- **Tag 指向**: `d766b4b` (merge: 合并 gh-dev (CI 发布流水线 + config restore + 配置路径修复) 到 main) — 本 changelog 文件的提交 (`docs: 添加 v26.12.06.0 changelog`) 按 AGENTS.md 流程排在 tag 之后

> 本次发布的两个核心变化：**新增 `config restore` 子命令**（配置被误改或损坏时，从 mysshw 自动生成的本地备份一键回滚），以及**修复配置路径解析**（`config` / `export` / `import` 此前会把配置读写落到**当前工作目录**，而不是配置文件所在目录 —— 这会让脚本化调用在任意 cwd 下读到错误的配置）。同时恢复了 GitHub Actions 发布流水线，`v*` tag 推送即自动产出 Release。

---

## ✨ 新功能

### feat: 新增 config restore 子命令并修正首次运行向导路径 (`2ca0afc`) ⭐ 本次主要新增

mysshw 每次改写配置文件时都会自动生成一份备份（`<配置>.<YYYYMMDD_HHMMSS>.bak`，与配置文件同目录），但此前**没有任何方式把配置恢复回来**。新增：

- `mysshw config restore [<backup-file>] [--list] [--confirm]`
- `--list` 列出该配置文件目录下所有可用备份（按时间倒序）
- 不带参数时默认使用**最新**一份备份
- **dry-run 默认**：先打印将要恢复的内容与差异，`--confirm` 才真正覆盖当前配置
- 恢复走原子写 + 自动备份（恢复前的旧配置也会留底，不会二次损坏）
- 同步修正首次运行向导（`init`）的路径解析 —— 之前向导会把默认配置写到当前目录

新增测试：`cmd/config_restore_cmd_test.go`（+263）、`cmd/init_cmd_test.go`（+142）。

### feat: 修正 yml 迁移写入目标并补齐字段映射与幂等 (`6ed2c4d`)

`mysshw yml`（sshw YAML → mysshw TOML 迁移）此前存在三个问题：

- **写入目标错误**：`GetCfgPath("")` 解析到当前工作目录，迁移结果落在"哪跑哪"的地方 —— 改用统一的 `config.CFG_PATH`
- **字段映射不全**：补齐 `keypath` / `passphrase` 等字段，并对 `port` 的字符串/数值两种写法做兼容
- **不幂等**：重复执行会产生重复节点；现在同名节点默认**跳过**，`--overwrite` 才覆盖

同时新增 `--dry-run`（只打印将写入的 TOML 与 diff，不落盘、不产生备份）、写入前的**往返校验**（用现有解析器回读校验，校验失败不落盘）、原子写 + 自动备份，以及迁移后自动做一次配置解析自检。

`cmd/yml_cmd.go`（+1163 / -223）、`cmd/yml_cmd_test.go`（+976）。

### feat: 放宽 --cfg 配置文件名约束 (`2118cb5`)

此前 `--cfg` 只接受以 `mysshw` 结尾的文件名，而 readme 中的 `--cfg /path/to/custom/config.toml` 示例会被直接拒绝 —— 文档与实现冲突。现在：

- 允许**任意 `.toml` 文件名**
- 保留历史行为：`~/.mysshw.toml`、`~/mysshw.toml`、`./mysshw.toml`、`~/.mysshw` 继续可用
- 错误提示同步更新为可执行的示例

新增 `config/config_test.go` 用例（+69）。

---

## 🐛 修复

### fix: 解析默认配置路径, 修复 config/export/import 读写落到当前目录 (`efd69be`) ⭐ 本次主要修复

`config add` / `config update` / `config remove` / `export` / `import` 系列命令在未显式指定 `--cfg` 时，用**相对路径**读写配置，结果文件落在进程当前工作目录 —— 与 `list` / `exec` / `sync` 等命令读到的配置**不是同一个文件**。在脚本、cron、AI agent（cwd 不固定）等场景下尤其容易踩坑。

- 抽出统一的默认配置路径解析（家目录 + 跨平台兼容），上述命令全部改为使用同一解析结果
- 读写路径与备份路径保持一致，原子写 + 自动备份不再产生"备份落在别处"的错位

新增测试：`cmd/config_cmd_test.go`（+247）、`cmd/import_export_test.go`（+111）。

### fix: 加载期展开 keypath 的 ~ 与 $HOME (`f6f4486`)

私钥路径此前只在**连接时**展开 `~` 与 `$HOME`，加载期不展开 —— 于是配置里的 `keypath = "~/.ssh/id_rsa"` 在 `config check` 体检阶段会被误判为"密钥文件不存在"，而实际连接时又是对的。现在：

- 加载期即展开 `~` / `$HOME`，校验、体检与连接使用**同一份**路径
- `config/utils.go` 新增路径展开实现（+84）

新增测试：`config/utils_test.go`（+138）、`config/config_check_test.go`（+96）、`config/validated_config_test.go`（+88）。

### fix(mage): 修 Windows 目标 zip 打包混入整个项目源码 (`1080c49`)

Windows 目标的 zip 在**项目根目录**打包 `.`，把 662 个源码文件一起打进归档（解压后是一整个代码仓库而不是一个可执行文件）。改为在 `dist/<name>/` 目录内打包。

---

## 🏠 构建

### chore(ci): 恢复 GitHub Actions 发布流水线 (`60c8408`)

新增 `.github/workflows/release.yml`：`v*` tag 推送 → 交叉编译 8 平台 → 创建 GitHub Release。

- **触发**：push `v*` tag ｜ push `release/<tag>` 分支（历史 tag 补发）｜ Actions 页面手动 dispatch
- **幂等**：release 已存在则整体跳过，不覆盖已发布的产物
- **校验**：归档数必须为 8（darwin/freebsd/linux × amd64/arm64 + windows × 2）；`changelog.${tag}.md` 必须存在于 `main`
- **发布**：body = changelog（去首行 H1）+ 运行时 sha1 checksum 段，附 8 个归档与 `checksum.txt`
- **动作版本**：`actions/checkout@v6` / `actions/setup-go@v6`，Go 版本改由 `go-version-file` 读取，不再写死
- **范围**：只负责打包发布，**不跑测试**（测试仍由本地 `mage test` / `go test ./...` 负责）
- 手工发布备选方案 `scripts/publish_release.py` 保留，与流水线互为备份

### chore(deps): Go 版本要求提升至 1.27+ (`2643608` / `5c2bcec`)

- `go.mod` 提升至 `go 1.27.0`
- 依赖同步升级

---

## 📝 文档

### docs: 添加 sshw→mysshw 迁移阻力分析报告 (`17a8192`)

- `docs/sshw-migration-analysis.md` —— sshw 老用户迁移到 mysshw 的阻力分析
- `reports/mysshw-config-migration-audit.md`、`reports/mysshw-runtime-audit.md`

### docs: 补充 CI 与发版流程说明 (`60c8408`)

- `AGENTS.md` 新增 §7.4「GitHub Actions 发布流水线」
- `AGENTS.md` §9.7「Tag 与 Changelog 流程」补充第 8 条：push `v*` tag 会自动触发发版，前提是 changelog 已进 `main`
- `TODO.md` 的 CI/CD 标记由「搁置」更新为「已完成（仅发布流水线）」

---

## 📦 元数据

### merge: 合并 gh-dev (CI 发布流水线 + config restore + 配置路径修复) 到 main (`d766b4b`)
### merge: 合并 main 到 gh-dev (`1c46873`)

---

## 📊 统计

- **21 个 commit**（含 2 个 merge）
- **+4982 / -335 行** 跨 46 文件
  - 生产代码：**+1608 / -134**（16 文件）
  - 测试：**+2056 / -135**（14 文件）
  - 文档：**+1318 / -66**（16 文件）
- **109 个新测试函数**（仓库测试函数总数 745）
- **全量测试全绿**（8 packages），vet 0 警告，gofmt 干净
- **向后兼容**：✅ 是
  - CLI 既有参数与退出码语义不变
  - 新增能力（`config restore`、`yml --dry-run`/`--overwrite`）均为**可选**，默认行为与之前一致
  - `--cfg` 放宽是**放宽**而非收紧：原先能用的文件名依旧能用
  - 配置路径修复会让此前"落在当前目录"的文件不再被写到 cwd —— 若有脚本依赖旧的错误行为，需要改为显式传 `--cfg`
- **推荐升级**：✅ 推荐（配置回滚能力 + 配置读写路径修正 + 发版自动化）
