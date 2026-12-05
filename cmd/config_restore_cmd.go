package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"mysshw/config"

	"github.com/spf13/cobra"
)

// ============================================================
// mysshw config restore —— 从本地备份恢复配置文件 (R5b)
// ============================================================
//
// 备份命名规则与 config/backup_config.go 的写入/prune 逻辑保持一致:
//   <cfg>.<YYYYMMDD_HHMMSS>.bak
//
// 安全设计:
//   - 默认 dry-run, 只打印将要执行的动作, 不写盘; 只有 --confirm 才真正恢复
//   - 恢复前先把当前配置备份一份 (复用 config.WriteTomlWithBackup 的 rename 备份 + prune)
//   - 恢复内容按字节原样写回 (不重新序列化, 保留注释与格式)
//   - 备份文件必须能被解析为 TOML 配置, 否则拒绝恢复

// backupNameSuffixRe 备份文件名后缀: <YYYYMMDD_HHMMSS>.bak
var backupNameSuffixRe = regexp.MustCompile(`^\d{8}_\d{6}\.bak$`)

var (
	configRestoreList    bool
	configRestoreConfirm bool
)

// configRestoreCmd 从本地备份恢复配置文件
var configRestoreCmd = &cobra.Command{
	Use:   "restore [<backup-file>] [--list] [--confirm]",
	Short: "Restore the config file from a local backup (dry-run by default)",
	Long: `Restore the config file from a local backup.

Backups are created automatically whenever mysshw rewrites the config file.
Naming rule: <config>.<YYYYMMDD_HHMMSS>.bak (same directory as the config file).

Examples:
  mysshw config restore --list                          # 列出可用备份 (最新在前)
  mysshw config restore mysshw.toml.20250101_120000.bak  # dry-run, 只打印动作
  mysshw config restore mysshw.toml.20250101_120000.bak --confirm  # 先备份当前配置, 再恢复

Notes:
  - 默认 dry-run: 不写盘, 只打印将要执行的动作; 需要 --confirm 才真正恢复
  - 恢复前会先把当前配置备份为 <config>.<now>.bak (并按 backup_keep 清理旧备份)
  - <backup-file> 接受完整备份文件名; 相对路径按配置文件所在目录解析`,
	Args: cobra.MaximumNArgs(1),
	RunE: runConfigRestore,
}

func init() {
	f := configRestoreCmd.Flags()
	f.BoolVar(&configRestoreList, "list", false,
		"List available backups for the resolved config path (newest first)")
	f.BoolVar(&configRestoreConfirm, "confirm", false,
		"Actually restore (default: dry-run, nothing is written)")
}

// runConfigRestore config restore 主流程
func runConfigRestore(cmd *cobra.Command, args []string) error {
	out := cmd.OutOrStdout()

	// R6: 必须用解析后的配置路径, 不能把未展开的 "~/.mysshw.toml" 当相对路径
	cfgPath, err := resolveCfgPathForCmd()
	if err != nil {
		return WrapExit(ExitConfig, err)
	}

	backups, err := listConfigBackups(cfgPath)
	if err != nil {
		return WrapExit(ExitIOErr, err)
	}

	// --list: 只列出备份, 不写盘
	if configRestoreList {
		if len(backups) == 0 {
			fmt.Fprintf(out, "mysshw:: no backups found for %s (pattern: %s.<YYYYMMDD_HHMMSS>.bak)\n",
				cfgPath, filepath.Base(cfgPath))
			return nil
		}
		for _, b := range backups {
			fmt.Fprintln(out, filepath.Base(b))
		}
		return nil
	}

	if len(args) == 0 {
		return NewExitError(ExitUsage,
			"missing backup file name (run `mysshw config restore --list` to see available backups)")
	}

	// 定位备份文件: 绝对路径原样使用, 相对路径按配置文件所在目录解析
	backupArg := args[0]
	backupPath := backupArg
	if !filepath.IsAbs(backupPath) {
		backupPath = filepath.Join(filepath.Dir(cfgPath), backupArg)
	}
	if info, statErr := os.Stat(backupPath); statErr != nil || info.IsDir() {
		if len(backups) == 0 {
			return WrapExit(ExitConfig, fmt.Errorf(
				"mysshw:: no backups found for %q (pattern: %s.<YYYYMMDD_HHMMSS>.bak)",
				cfgPath, filepath.Base(cfgPath)))
		}
		return WrapExit(ExitNoInput, fmt.Errorf(
			"mysshw:: backup %q not found in %q (run `mysshw config restore --list`)",
			backupArg, filepath.Dir(cfgPath)))
	}

	// 校验备份可解析, 避免把坏文件写成用户配置
	if _, err := config.ReadConfigOrEmpty(backupPath); err != nil {
		return WrapExit(ExitConfig, fmt.Errorf(
			"mysshw:: backup %q is not a valid config: %v", backupPath, err))
	}

	// 先把备份内容读进内存: 恢复时当前配置会被 rename 成新备份, 不能依赖原文件还在
	data, err := os.ReadFile(backupPath)
	if err != nil {
		return WrapExit(ExitIOErr, fmt.Errorf("mysshw:: read backup %q: %v", backupPath, err))
	}

	_, curErr := os.Stat(cfgPath)
	currentExists := curErr == nil

	// dry-run: 只打印动作, 不写盘
	if !configRestoreConfirm {
		fmt.Fprintf(out, "mysshw:: dry-run mode, restore would:\n")
		if currentExists {
			fmt.Fprintf(out, "  1. back up current config %s → %s.<YYYYMMDD_HHMMSS>.bak\n",
				cfgPath, filepath.Base(cfgPath))
		} else {
			fmt.Fprintf(out, "  1. current config %s not found → no pre-restore backup will be created\n",
				cfgPath)
		}
		fmt.Fprintf(out, "  2. restore %s → %s\n", backupPath, cfgPath)
		fmt.Fprintln(out, "  pass --confirm to actually restore")
		return nil
	}

	// --confirm: 先备份当前配置 (rename + prune), 再原子写回所选备份内容
	before := make(map[string]bool, len(backups))
	for _, b := range backups {
		before[b] = true
	}
	if err := config.WriteTomlWithBackup(cfgPath, data); err != nil {
		return WrapExit(ExitIOErr, fmt.Errorf(
			"mysshw:: restore %q → %q: %v", backupPath, cfgPath, err))
	}

	if !currentExists {
		fmt.Fprintf(out, "mysshw:: note: previous config %s did not exist, nothing was backed up\n", cfgPath)
	}
	// 报告新生成的备份 (恢复前当前配置的那一份)
	if after, listErr := listConfigBackups(cfgPath); listErr == nil {
		for _, b := range after {
			if !before[b] {
				fmt.Fprintf(out, "mysshw:: backed up previous config to %s\n", filepath.Base(b))
				break
			}
		}
	}
	fmt.Fprintf(out, "mysshw:: restored %s → %s\n", backupPath, cfgPath)
	return nil
}

// listConfigBackups 列出 cfgPath 对应目录下的备份文件 (完整路径), 按文件名(即时间戳)倒序: 最新在前。
//
// 只接受 config/backup_config.go 的命名规则 <cfg>.<YYYYMMDD_HHMMSS>.bak;
// 目录不存在视为"无备份" (返回 nil, nil), 由调用方给出明确提示。
func listConfigBackups(cfgPath string) ([]string, error) {
	dir := filepath.Dir(cfgPath)
	base := filepath.Base(cfgPath)

	matches, err := filepath.Glob(cfgPath + ".*.bak")
	if err != nil {
		return nil, fmt.Errorf("mysshw:: list backups in %q: %v", dir, err)
	}

	prefix := base + "."
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		name := filepath.Base(m)
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if !backupNameSuffixRe.MatchString(strings.TrimPrefix(name, prefix)) {
			continue // 排除 mysshw.toml.bak / mysshw.toml.foo.bak 之类非标准命名
		}
		info, statErr := os.Stat(m)
		if statErr != nil || info.IsDir() {
			continue
		}
		out = append(out, filepath.Join(dir, name))
	}

	// 文件名里的时间戳是零填充定长, 字典序即时间序; 倒序 = 最新在前
	sort.Slice(out, func(i, j int) bool {
		return filepath.Base(out[i]) > filepath.Base(out[j])
	})
	return out, nil
}
