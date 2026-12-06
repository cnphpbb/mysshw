# Changelog v26.12.06.1

## Release Info
- **Tag**: v26.12.06.1
- **Date**: 2026-12-06
- **Previous**: v26.10.25.0（v26.12.06.0 的 tag 曾推送但流水线失败，未产出 Release，该 tag 事后已删除）
- **Commits**: 23（含 3 个 merge）
- **Tag 指向**: `f24ccbb` (merge: 合并 gh-dev (CI 发版修复) 到 main) — 本 changelog 文件的提交 (`docs: 添加 v26.12.06.1 changelog`) 按 AGENTS.md 流程排在 tag 之后

> 本次发布包含 v26.12.06.0 的全部产品变更（`config restore` 子命令、配置路径解析修复、yml 迁移修正等），并**修复了 GitHub Actions 发布流水线自身的一个缺陷** —— v26.12.06.0 的流水线跑到了最后一步「创建 Release」时失败，根因是 `gh release create` 在非 git 工作区无法推断目标仓库。
>
> ⚠️ v26.12.06.0 的 tag 在失败后已从本地与两个远端删除（从未产出 Release，不构成已发布版本）；本仓库的版本号序列中不存在 v26.12.06.0。已发布的 v26.12.06.1 Release body 保留发布当时的原始描述。

---

## 🐛 修复

### fix(ci): gh release create 显式传 --repo, 修复非 git 工作区发版失败 (`7d39b32`) ⭐ 本次主要修复

**现象**：v26.12.06.0 的 tag 推送后，GitHub Actions 流水线前 11 个步骤全部成功（交叉编译 8 平台、归档数校验、release body 组装、checksum 生成均通过），唯独最后一步「Create GitHub Release」失败，且 GitHub 上**没有生成 Release**（该 tag 事后已删除）。

**根因**：workflow 用两个子目录做 checkout —— tag 源码在 `src/`、main 在 `meta/` —— 因此**工作区根目录不是 git 仓库**。`gh release create` 需要从当前目录的 git remote 推断目标仓库，根目录无 `.git` 时命令在**创建 release 之前**就退出。这与 2026-10-24 那次 v26.10.25.0 的补发 run（同样 `failure`）是同一个原因，也正是当初撤下该流水线改回手工发布的原因。

**修复**：

- `gh release create` 显式传 `--repo ${{ github.repository }}`，不再依赖 git remote 推断
- 产物列表改用 `shopt -s nullglob` 展开：若某个平台因 zip 不可用回退成 tar.gz，对应 glob 会展开为空，而不是把字面量 `*.zip` 当成文件名传给 gh
- 上传前断言产物数 ≥ 9（8 个归档 + `checksum.txt`），缺失直接失败并列出实际文件

**实测**：有 zip / 无 zip（回退 tar.gz）/ 产物缺失三种场景的展开与拦截行为均符合预期。

---

## 📦 本次发布包含的产品变更（v26.12.06.0 同批）

### ✨ 新功能

- **feat: 新增 `config restore` 子命令并修正首次运行向导路径** (`2ca0afc`) — `mysshw config restore [<backup-file>] [--list] [--confirm]`，从 mysshw 自动生成的本地备份（`<配置>.<YYYYMMDD_HHMMSS>.bak`）回滚配置，dry-run 默认
- **feat: 修正 yml 迁移写入目标并补齐字段映射与幂等** (`6ed2c4d`) — 迁移结果写入真实配置文件而非当前目录；补齐 keypath/passphrase 等字段映射；同名节点默认跳过（`--overwrite` 覆盖）；新增 `--dry-run`、写入前往返校验、迁移后解析自检
- **feat: 放宽 `--cfg` 配置文件名约束** (`2118cb5`) — 允许任意 `.toml` 文件名，与 readme 示例对齐；`~/.mysshw.toml` 等历史用法保持不变

### 🐛 修复

- **fix: 解析默认配置路径, 修复 config/export/import 读写落到当前目录** (`efd69be`) — 此前这些子命令在未指定 `--cfg` 时把配置读写落到进程 cwd，与 `list`/`exec`/`sync` 读到的不是同一个文件；现统一走同一套默认路径解析
- **fix: 加载期展开 keypath 的 `~` 与 `$HOME`** (`f6f4486`) — 私钥路径此前只在连接时展开，导致 `config check` 误判「密钥文件不存在」
- **fix(mage): 修 Windows 目标 zip 打包混入整个项目源码** (`1080c49`) — 改为在 `dist/<name>/` 目录内打包

### 🏠 构建

- **chore(ci): 恢复 GitHub Actions 发布流水线** (`60c8408`) — `v*` tag 推送 → 交叉编译 8 平台 → 创建 GitHub Release；幂等跳过、归档数校验、changelog 校验；动作版本 `checkout@v6` / `setup-go@v6`，Go 版本由 `go-version-file` 读取
- **chore(deps): Go 版本要求提升至 1.27+** (`2643608` / `5c2bcec`)

### 📝 文档

- **docs: 添加 sshw→mysshw 迁移阻力分析报告** (`17a8192`) — `docs/sshw-migration-analysis.md` 及两份审计报告
- **docs: 补充 CI 与发版流程说明** (`60c8408`) — `AGENTS.md` §7.4 新增发布流水线章节，§9.7 Tag 流程补充自动发版说明

---

## 📦 元数据

### merge: 合并 gh-dev (CI 发布流水线 + config restore + 配置路径修复) 到 main (`d766b4b`)
### merge: 合并 main 到 gh-dev (`1c46873`)
### merge: 合并 gh-dev (CI 发版修复) 到 main (`f24ccbb`)
### merge: 合并 main 到 gh-dev (`c7e6f49`)

---

## 📊 统计

- **23 个 commit**（含 3 个 merge）
- **产品代码 +1608 / -134**，**测试 +2056 / -135**（109 个新测试函数，仓库测试函数总数 745）
- **全量测试全绿**（8 packages），vet 0 警告，gofmt 干净
- **向后兼容**：✅ 是
  - CLI 既有参数与退出码语义不变
  - 新增能力（`config restore`、`yml --dry-run`/`--overwrite`）均为可选，默认行为不变
  - `--cfg` 是放宽而非收紧
  - 配置路径修复会让此前「落在当前目录」的文件不再被写到 cwd —— 依赖旧错误行为的脚本需改为显式传 `--cfg`
- **推荐升级**：✅ 推荐（配置回滚能力 + 配置读写路径修正 + 发版自动化）
