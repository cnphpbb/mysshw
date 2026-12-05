package config

import (
	"errors"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withMockHomeDir 临时把 homeDirProvider 换成固定值 (或错误), 测试结束自动还原
func withMockHomeDir(t *testing.T, home string, err error) {
	t.Helper()
	orig := homeDirProvider
	homeDirProvider = func() (string, error) { return home, err }
	t.Cleanup(func() { homeDirProvider = orig })
}

// ==================== ExpandHomeDir (R3) ====================

func TestExpandHomeDir_TildePrefix(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	withMockHomeDir(t, home, nil)

	got, err := ExpandHomeDir("~")
	require.NoError(t, err)
	assert.Equal(t, home, got, "单独一个 ~ 应展开为家目录")

	got, err = ExpandHomeDir("~/.ssh/id_rsa")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".ssh", "id_rsa"), got)

	// Windows 风格分隔符也要能展开
	got, err = ExpandHomeDir(`~\.ssh\id_rsa`)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".ssh", "id_rsa"), got)
}

func TestExpandHomeDir_HomeEnvPrefix(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	withMockHomeDir(t, home, nil)

	got, err := ExpandHomeDir("$HOME")
	require.NoError(t, err)
	assert.Equal(t, home, got, "单独一个 $HOME 应展开为家目录")

	got, err = ExpandHomeDir("$HOME/.ssh/id_rsa")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".ssh", "id_rsa"), got)

	got, err = ExpandHomeDir(`$HOME\.ssh\id_rsa`)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".ssh", "id_rsa"), got)
}

func TestExpandHomeDir_NoExpansion(t *testing.T) {
	// 家目录 provider 故意返回错误: 不需要展开的路径绝不能触发查询, 也不能报错
	withMockHomeDir(t, "", errors.New("home dir provider should not be called"))

	cases := []string{
		"",                        // 空串
		"/absolute/path/to/file",  // Unix 绝对路径
		`C:\Users\me\.ssh\id_rsa`, // Windows 绝对路径
		"relative/path/id_rsa",    // 相对路径
		"~username/path",          // ~ 后不跟分隔符 → 不展开 (与 ssh 包一致)
		"~x",                      // 同上
		"$HOMEusername/path",      // $HOME 后不跟分隔符 → 不展开
	}
	for _, in := range cases {
		got, err := ExpandHomeDir(in)
		require.NoError(t, err, "input=%q 不应报错", in)
		assert.Equal(t, in, got, "input=%q 应原样返回", in)
	}
}

func TestExpandHomeDir_HomeDirUnavailable(t *testing.T) {
	withMockHomeDir(t, "", errors.New("user: unknown userid 1234"))

	got, err := ExpandHomeDir("~/.ssh/id_rsa")
	require.Error(t, err, "家目录无法确定时必须返回 error")
	assert.Empty(t, got)
	assert.Contains(t, err.Error(), "mysshw::", "错误信息沿用 mysshw:: 前缀风格")
	assert.Contains(t, err.Error(), "unknown userid")

	_, err = ExpandHomeDir("$HOME/.ssh/id_rsa")
	require.Error(t, err, "$HOME 前缀同样需要家目录")

	// 不需要展开的路径即使家目录不可用也不能报错
	got, err = ExpandHomeDir("/abs/key")
	require.NoError(t, err)
	assert.Equal(t, "/abs/key", got)
}

func TestExpandHomeDir_HomeDirEmpty(t *testing.T) {
	withMockHomeDir(t, "   ", nil)

	_, err := ExpandHomeDir("~/.ssh/id_rsa")
	require.Error(t, err, "家目录为空/空白时视为无法确定")
	assert.Contains(t, err.Error(), "cannot determine home directory")
}

func TestExpandHomeDir_RealHomeDir(t *testing.T) {
	// 不 mock: 与 os/user.Current() (即 ssh 包连接期取值方式) 保持一致
	u, err := user.Current()
	require.NoError(t, err)
	require.NotEmpty(t, u.HomeDir)

	got, err := ExpandHomeDir("~/.ssh/id_rsa")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(u.HomeDir, ".ssh", "id_rsa"), got)
}

// ==================== isAllowedConfigFileName (R4) ====================

func TestIsAllowedConfigFileName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"mysshw.toml", true},
		{".mysshw.toml", true},
		{"mysshw", true},
		{".mysshw", true},
		{"custom.toml", true},  // R4: 任意 .toml 文件名
		{"config.toml", true},  // R4: readme.zh.md 示例
		{"CUSTOM.TOML", true},  // 扩展名大小写不敏感
		{"config.yaml", false}, // 非 .toml 且不以 mysshw 结尾 → 仍拒绝
		{"foo.txt", false},
		{"custom", false},
		{"mysshw.toml.bak", false},
		{"", false},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, isAllowedConfigFileName(tc.name), "name=%q", tc.name)
	}
}
