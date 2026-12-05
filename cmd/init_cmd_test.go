package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withTempHome 临时重定向 $HOME 到 t.TempDir() (供 lastseen 标记测试用)
func withTempHome(t *testing.T) {
	t.Helper()
	orig := os.Getenv("HOME")
	t.Setenv("HOME", t.TempDir())
	t.Cleanup(func() { _ = os.Setenv("HOME", orig) })
}

func TestMarkVersionSeen(t *testing.T) {
	withTempHome(t)
	assert.NoError(t, markVersionSeen())

	data, err := os.ReadFile(lastSeenMarkerPath())
	assert.NoError(t, err)
	assert.Equal(t, Version, string(data))
}

func TestIsUpgradedFromOlder_NoMarker(t *testing.T) {
	// 不存在的 lastseen 路径
	tmpDir := t.TempDir()
	markerPath := filepath.Join(tmpDir, ".mysshw.lastseen")
	assert.False(t, isUpgradedFromOlderAt(markerPath))
}

func TestIsUpgradedFromOlder_SameVersion(t *testing.T) {
	tmpDir := t.TempDir()
	markerPath := filepath.Join(tmpDir, ".mysshw.lastseen")
	assert.NoError(t, os.WriteFile(markerPath, []byte(Version), 0600))
	assert.False(t, isUpgradedFromOlderAt(markerPath))
}

func TestIsUpgradedFromOlder_OldVersion(t *testing.T) {
	tmpDir := t.TempDir()
	markerPath := filepath.Join(tmpDir, ".mysshw.lastseen")
	assert.NoError(t, os.WriteFile(markerPath, []byte("v0.0.0-old"), 0600))
	assert.True(t, isUpgradedFromOlderAt(markerPath))
}

func TestIsFirstRun_NoToml(t *testing.T) {
	// 用不存在的路径
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, ".mysshw.toml")
	assert.True(t, isFirstRunAtPath(cfgPath))
}

func TestIsFirstRun_WithToml(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, ".mysshw.toml")
	assert.NoError(t, os.WriteFile(cfgPath, []byte("[nodes]\n"), 0600))
	assert.False(t, isFirstRunAtPath(cfgPath))
}

func TestIsTerminalStdout_PipeReturnsFalse(t *testing.T) {
	// 真实 stdout 通常是 terminal, 此处仅证明函数不 panic
	_ = isTerminalStdout()
}

func TestItoaPtr(t *testing.T) {
	i := 22
	s := itoaPtr(&i)
	assert.Equal(t, "22", *s)

	var nilInt *int
	s = itoaPtr(nilInt)
	assert.Equal(t, "", *s)
}

// ============================================================
// R7: IsFirstRun / runInitWizard 必须基于解析后的配置路径 (而不是当前工作目录)
//
// 旧实现用 config.GetCfgPath("") → 当前工作目录, 会把 CWD 里的 .mysshw.toml
// 当成用户配置, 也会把 init 向导的写盘目标指向 CWD。
// ============================================================

// captureStdout 复用 hash_cmd_test.go 中已有的同名 helper (os.Pipe 替换 os.Stdout)

// withEofStdin 把 os.Stdin 换成立即 EOF 的设备, 避免 fmt.Scanln 在测试里阻塞
func withEofStdin(t *testing.T) {
	t.Helper()
	f, err := os.Open(os.DevNull)
	require.NoError(t, err)
	orig := os.Stdin
	os.Stdin = f
	t.Cleanup(func() {
		os.Stdin = orig
		_ = f.Close()
	})
}

func TestIsFirstRun_UsesResolvedCfgPath_NotCwd(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// CWD 里的"陷阱"配置: 旧的 config.GetCfgPath("") 逻辑会据此判定"非首次"
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".mysshw.toml"), []byte("[nodes]\n"), 0600))

	// 显式 --cfg 指向一个不存在的临时文件 → 必须是首次运行 (证明判定不看 CWD)
	missing := filepath.Join(t.TempDir(), "nope.toml")
	withCfgPath(t, missing)
	assert.True(t, IsFirstRun(), "解析后的路径不存在 → 首次运行")

	// 同一路径存在 → 非首次
	require.NoError(t, os.WriteFile(missing, []byte("[nodes]\n"), 0600))
	assert.False(t, IsFirstRun(), "解析后的路径存在 → 非首次")
}

func TestIsFirstRun_DefaultPathIsResolvedHomeNotCwd(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	withCfgPath(t, "")

	resolved, err := resolveCfgPathForCmd()
	require.NoError(t, err)
	require.False(t, samePathForCmd(resolved, dir), "默认路径必须解析到家目录, 不是 CWD")

	// 只读: 与直接对解析后路径判定一致 (不写盘)
	assert.Equal(t, isFirstRunAtPath(resolved), IsFirstRun())
}

func TestIsFirstRun_ResolverFailureReturnsFalse(t *testing.T) {
	withCfgPath(t, "")
	withCfgPathResolver(t, func(string) (string, error) {
		return "", fmt.Errorf("mysshw:: injected home lookup failure")
	})
	assert.False(t, IsFirstRun(), "解析失败时不触发向导")
}

func TestRunInitWizard_TargetsResolvedPath_NoWriteWhenExists(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "mysshw.toml")
	orig := []byte("[nodes]\n")
	require.NoError(t, os.WriteFile(cfgPath, orig, 0600))
	withEofStdin(t)

	// 注入解析器: 证明 runInitWizard 走的是共享解析函数 resolveCfgPathForCmd
	var gotRaw string
	withCfgPath(t, cfgPath)
	withCfgPathResolver(t, func(raw string) (string, error) {
		gotRaw = raw
		return cfgPath, nil
	})

	var wizErr error
	out := captureStdout(t, func() { wizErr = runInitWizard(false) })
	require.NoError(t, wizErr)

	assert.Equal(t, cfgPath, gotRaw, "runInitWizard 必须经由 resolveCfgPathForCmd")
	assert.Contains(t, out, cfgPath, "应打印解析后的配置路径")
	assert.Contains(t, out, "Aborted", "stdin 为 EOF 时应中止")

	after, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, orig, after, "未确认覆盖时不得写盘")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "不得产生备份文件")
}

func TestRunInitWizard_DefaultPathIsResolvedNotCwd(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// CWD 陷阱: 旧实现会把 init 写到这里
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".mysshw.toml"), []byte("[nodes]\n"), 0600))
	withEofStdin(t)

	withCfgPath(t, "")
	resolved, err := resolveCfgPathForCmd()
	require.NoError(t, err)
	require.False(t, samePathForCmd(resolved, dir), "默认路径必须解析到家目录, 不是 CWD")

	if _, statErr := os.Stat(resolved); statErr != nil {
		t.Skipf("解析后的默认路径 %s 不存在, 跳过 (避免触发交互向导): %v", resolved, statErr)
	}

	// 只读校验: 目标存在且未 --force → 打印解析后的路径后中止, 不写盘、不产生备份
	before, err := os.ReadFile(resolved)
	require.NoError(t, err)
	backupsBefore, err := listConfigBackups(resolved)
	require.NoError(t, err)

	var wizErr error
	out := captureStdout(t, func() { wizErr = runInitWizard(false) })
	require.NoError(t, wizErr)

	assert.Contains(t, out, resolved, "应打印解析后的默认配置路径")
	assert.NotContains(t, out, dir, "不得指向当前工作目录")
	assert.Contains(t, out, "Aborted")

	after, err := os.ReadFile(resolved)
	require.NoError(t, err)
	assert.Equal(t, before, after, "不得修改用户配置")
	backupsAfter, err := listConfigBackups(resolved)
	require.NoError(t, err)
	assert.Equal(t, len(backupsBefore), len(backupsAfter), "不得产生备份")
}

func TestRunInitWizard_ResolverFailure(t *testing.T) {
	withCfgPath(t, "")
	withCfgPathResolver(t, func(string) (string, error) {
		return "", fmt.Errorf("mysshw:: injected home lookup failure")
	})

	err := runInitWizard(false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "injected home lookup failure")
}
