package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================
// mysshw config restore 单元测试 (R5b)
//
// 安全: 全部使用 t.TempDir() 下的配置路径, 绝不触碰默认路径 / 用户真实家目录配置。
// ============================================================

const (
	restoreCurrentTOML = "[[nodes]]\ngroups = \"Current\"\n[[nodes.ssh]]\nname = \"cur-1\"\nhost = \"10.0.0.1\"\nuser = \"root\"\nport = 22\n"
	restoreBackupTOML  = "[[nodes]]\ngroups = \"Backup\"\n[[nodes.ssh]]\nname = \"bak-1\"\nhost = \"10.0.0.2\"\nuser = \"root\"\nport = 22\n"
)

// runRestore 直接调用 runConfigRestore (包内单元测试), 返回输出与错误
func runRestore(t *testing.T, args ...string) (string, error) {
	t.Helper()

	// 复位包级 flag 变量
	origList, origConfirm := configRestoreList, configRestoreConfirm
	t.Cleanup(func() { configRestoreList, configRestoreConfirm = origList, origConfirm })
	configRestoreList, configRestoreConfirm = false, false

	cmd := &cobra.Command{}
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	fs := cmd.Flags()
	fs.BoolVar(&configRestoreList, "list", false, "")
	fs.BoolVar(&configRestoreConfirm, "confirm", false, "")
	require.NoError(t, fs.Parse(args))

	err := runConfigRestore(cmd, fs.Args())
	return buf.String(), err
}

// newRestoreCfg 在临时目录写当前配置, 返回配置路径
func newRestoreCfg(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mysshw.toml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	return path
}

// writeBackup 在配置同目录写一个标准命名的备份, 返回备份文件名
func writeBackup(t *testing.T, cfgPath, ts, content string) string {
	t.Helper()
	name := filepath.Base(cfgPath) + "." + ts + ".bak"
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(cfgPath), name), []byte(content), 0600))
	return name
}

// backupNames 列出当前备份文件名 (最新在前)
func backupNames(t *testing.T, cfgPath string) []string {
	t.Helper()
	backups, err := listConfigBackups(cfgPath)
	require.NoError(t, err)
	names := make([]string, 0, len(backups))
	for _, b := range backups {
		names = append(names, filepath.Base(b))
	}
	return names
}

func TestConfigRestore_List_NewestFirst(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	old := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	newer := writeBackup(t, cfgPath, "20250101_020202", restoreBackupTOML)
	// 非标准命名不应被列出
	require.NoError(t, os.WriteFile(cfgPath+".bak", []byte(restoreBackupTOML), 0600))
	require.NoError(t, os.WriteFile(cfgPath+".notes.bak", []byte(restoreBackupTOML), 0600))

	withCfgPath(t, cfgPath)
	out, err := runRestore(t, "--list")
	require.NoError(t, err)

	lines := strings.Fields(strings.TrimSpace(out))
	require.Len(t, lines, 2, "只应列出标准命名的备份; out=%q", out)
	assert.Equal(t, newer, lines[0], "最新备份应排在最前")
	assert.Equal(t, old, lines[1])
	assert.NotContains(t, out, "mysshw.toml.bak")
}

func TestConfigRestore_List_NoBackups(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	withCfgPath(t, cfgPath)

	out, err := runRestore(t, "--list")
	require.NoError(t, err, "无备份时 --list 应明确输出而不是报错")
	assert.Contains(t, out, "no backups found")
	assert.Contains(t, out, cfgPath)
}

func TestConfigRestore_DryRun_DoesNotWrite(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	backup := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	withCfgPath(t, cfgPath)

	out, err := runRestore(t, backup)
	require.NoError(t, err)
	assert.Contains(t, out, "dry-run")
	assert.Contains(t, out, backup)

	// 未写盘: 配置内容不变, 也没有新增备份
	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreCurrentTOML, string(after))
	assert.Equal(t, []string{backup}, backupNames(t, cfgPath))
}

func TestConfigRestore_Confirm_BacksUpThenRestores(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	backup := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	withCfgPath(t, cfgPath)

	out, err := runRestore(t, backup, "--confirm")
	require.NoError(t, err)
	assert.Contains(t, out, "restored")
	assert.Contains(t, out, "backed up previous config")

	// 1) 目标配置内容 == 所选备份内容
	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreBackupTOML, string(after), "应恢复为所选备份的内容")

	// 2) 新生成的备份内容 == 恢复前的旧配置
	names := backupNames(t, cfgPath)
	require.Len(t, names, 2, "应新增一个备份; names=%v", names)
	var fresh string
	for _, n := range names {
		if n != backup {
			fresh = n
		}
	}
	require.NotEmpty(t, fresh, "应存在新生成的备份; names=%v", names)
	freshData, err := os.ReadFile(filepath.Join(filepath.Dir(cfgPath), fresh))
	require.NoError(t, err)
	assert.Equal(t, restoreCurrentTOML, string(freshData), "新备份内容应为恢复前的旧配置")
}

func TestConfigRestore_Confirm_AcceptsAbsoluteBackupPath(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	backup := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	withCfgPath(t, cfgPath)

	_, err := runRestore(t, filepath.Join(filepath.Dir(cfgPath), backup), "--confirm")
	require.NoError(t, err)

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreBackupTOML, string(after))
}

func TestConfigRestore_BackupNotFound(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	backup := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	withCfgPath(t, cfgPath)

	_, err := runRestore(t, "mysshw.toml.20990101_000000.bak")
	require.Error(t, err)
	assert.Equal(t, ExitNoInput, ExitCode(err), "备份文件不存在 → EX_NOINPUT")
	assert.Contains(t, err.Error(), "not found")

	// 不写盘
	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreCurrentTOML, string(after))
	assert.Equal(t, []string{backup}, backupNames(t, cfgPath))
}

func TestConfigRestore_NoBackupsAtAll(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	withCfgPath(t, cfgPath)

	_, err := runRestore(t, "mysshw.toml.20240101_010101.bak")
	require.Error(t, err)
	assert.Equal(t, ExitConfig, ExitCode(err), "目录下无备份 → EX_CONFIG")
	assert.Contains(t, err.Error(), "no backups found")

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreCurrentTOML, string(after))
}

func TestConfigRestore_CurrentConfigMissing(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "mysshw.toml") // 当前配置不存在
	backup := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	withCfgPath(t, cfgPath)

	// dry-run: 明确说明当前配置不存在, 不写盘
	out, err := runRestore(t, backup)
	require.NoError(t, err)
	assert.Contains(t, out, "not found")
	require.NoFileExists(t, cfgPath)

	// --confirm: 直接恢复, 不产生"恢复前备份"
	out, err = runRestore(t, backup, "--confirm")
	require.NoError(t, err)
	assert.Contains(t, out, "did not exist")

	data, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreBackupTOML, string(data))
	assert.Equal(t, []string{backup}, backupNames(t, cfgPath), "当前配置不存在时不应新增备份")
}

func TestConfigRestore_MissingArg(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)
	withCfgPath(t, cfgPath)

	_, err := runRestore(t)
	require.Error(t, err)
	assert.Equal(t, ExitUsage, ExitCode(err), "缺少备份标识 → EX_USAGE")
}

func TestConfigRestore_InvalidBackupContent(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	backup := writeBackup(t, cfgPath, "20240101_010101", "this is not toml === [[[")
	withCfgPath(t, cfgPath)

	_, err := runRestore(t, backup, "--confirm")
	require.Error(t, err)
	assert.Equal(t, ExitConfig, ExitCode(err), "坏备份 → EX_CONFIG, 不写盘")

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, restoreCurrentTOML, string(after), "坏备份不得覆盖当前配置")
}

func TestConfigRestore_ResolverFailure(t *testing.T) {
	withCfgPath(t, "")
	withCfgPathResolver(t, func(string) (string, error) {
		return "", fmt.Errorf("mysshw:: injected home lookup failure")
	})

	_, err := runRestore(t, "--list")
	require.Error(t, err)
	assert.Equal(t, ExitConfig, ExitCode(err))
	assert.Contains(t, err.Error(), "injected home lookup failure")
}

// TestConfigRestore_RegisteredUnderConfig 集成验证: restore 已注册为 config 的子命令
func TestConfigRestore_RegisteredUnderConfig(t *testing.T) {
	cfgPath := newRestoreCfg(t, restoreCurrentTOML)
	backup := writeBackup(t, cfgPath, "20240101_010101", restoreBackupTOML)

	out, exitCode := runConfigCmd(t, cfgPath, "restore", "--list")
	assert.Equal(t, 0, exitCode, "out: %s", out)
	assert.Contains(t, out, backup)
}
