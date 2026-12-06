package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCfgPath_TildeExpansion(t *testing.T) {
	// 期望: "~/.mysshw.toml" 应展开为 "$HOME/.mysshw.toml"
	// 历史 bug: 原 TestGetCfgPath 错误断言 "~/..." == "/home/...", 实际应展开
	got, err := GetCfgPath("~/.mysshw.toml")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(got, "/.mysshw.toml"),
		"应展开为带 .mysshw.toml 后缀的绝对路径, got: %s", got)
	assert.NotEqual(t, "~/.mysshw.toml", got, "应展开 ~ 不应原样返回")
}

func TestGetCfgPath_AbsolutePath(t *testing.T) {
	// 绝对路径应原样保留 (Unix 风格)
	got, err := GetCfgPath("/etc/mysshw.toml")
	require.NoError(t, err)
	assert.Equal(t, "/etc/mysshw.toml", got)
}

func TestGetCfgPath_RelativePath(t *testing.T) {
	// 相对路径应 join 当前工作目录
	got, err := GetCfgPath("./mysshw.toml")
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(got), "相对路径应展开为绝对路径, got: %s", got)
	assert.True(t, strings.HasSuffix(got, "/mysshw.toml"))
}

func TestGetCfgPath_PureDoesNotMutateGlobal(t *testing.T) {
	// 设计: GetCfgPath 纯函数, 不应修改全局 CFG_PATH
	// P2.3 重构后: 调用 GetCfgPath 后 CFG_PATH 应保持调用前的值
	before := CFG_PATH
	_, err := GetCfgPath("~/.mysshw.toml")
	require.NoError(t, err)
	assert.Equal(t, before, CFG_PATH, "GetCfgPath 不应修改全局 CFG_PATH")
}

// ==================== R4: 放宽 --cfg 文件名约束 ====================

// writeMinimalConfig 写一个最小合法配置 (不含 keypath, 避免依赖家目录)
func writeMinimalConfig(t *testing.T, path string) {
	t.Helper()
	content := "[[nodes]]\ngroups = \"Test\"\n\n[[nodes.ssh]]\nname = \"n1\"\nhost = \"127.0.0.1\"\nuser = \"root\"\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
}

// isolateLoadViperConfig 隔离 viper / 全局配置状态 / 体检输出, 避免测试间互相污染
func isolateLoadViperConfig(t *testing.T) {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	SetConfigCheckOutput(io.Discard)
	t.Cleanup(func() { SetConfigCheckOutput(nil) })
	oldCFG, oldPath := CFG, CFG_PATH
	t.Cleanup(func() { CFG, CFG_PATH = oldCFG, oldPath })
}

func TestLoadViperConfig_AcceptsArbitraryTomlFileName(t *testing.T) {
	isolateLoadViperConfig(t)

	cfgPath := filepath.Join(t.TempDir(), "custom.toml")
	writeMinimalConfig(t, cfgPath)

	require.NoError(t, LoadViperConfig(cfgPath), "R4: 任意 .toml 文件名 (readme.zh.md 示例) 应被接受")
	require.NotNil(t, CFG)
	require.Len(t, CFG.Nodes, 1)
	require.Len(t, CFG.Nodes[0].SSHNodes, 1)
	assert.Equal(t, "n1", CFG.Nodes[0].SSHNodes[0].Name)
}

func TestLoadViperConfig_RejectsNonTomlFileName(t *testing.T) {
	isolateLoadViperConfig(t)

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "custom.yaml")
	writeMinimalConfig(t, cfgPath) // 内容是合法 TOML, 但扩展名不是 .toml

	err := LoadViperConfig(cfgPath)
	require.Error(t, err, "非 .toml 且不以 mysshw 结尾的文件名仍应被拒绝")
	assert.Contains(t, err.Error(), "mysshw::")
	assert.Contains(t, err.Error(), ".toml")

	// 文件名检查发生在读盘之前: 不应产生备份 / 默认配置等副作用
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Len(t, entries, 1, "被拒绝的配置文件不应被备份或改写")
}

func TestLoadViperConfig_DefaultPathSemanticsUnchanged(t *testing.T) {
	// 默认配置路径常量与展开语义不变 (R4 只放宽文件名, 不改默认路径)
	assert.Equal(t, "~/.mysshw.toml", CFGPATH)

	got, err := getConfigPath(CFGPATH)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(got, "/.mysshw.toml"), "默认路径仍应展开为 $HOME/.mysshw.toml, got: %s", got)

	dir, file, ext := isCfgPath(CFGPATH)
	assert.Equal(t, ".mysshw", file)
	assert.Equal(t, CFG_EXT_TYPE, ext)
	assert.True(t, strings.HasSuffix(dir, "/"))
	assert.True(t, isAllowedConfigFileName(file+"."+ext))
}
