package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mysshw/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================
// configCmd 集成测试
//
// 策略: 编译 mysshw 二进制, 通过 os/exec 调用
// 优点: 隔离测试, 真实环境, 无 cobra 全局状态污染
// 缺点: 编译稍慢 (~3s), 但只在 TestMain 跑一次
// ============================================================

var testBinary string

func TestMain(m *testing.M) {
	// Build mysshw binary for integration tests
	// 注意: go test ./cmd/ 时 os.Getwd() 返回 cmd/ 目录, 而主二进制在项目根目录
	// 使用 runtime.Caller(0) 获取本文件路径, 再上溯两层得到项目根目录
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		panic("failed to get caller info")
	}
	projectRoot := filepath.Dir(filepath.Dir(filename))

	tmp, err := os.MkdirTemp("", "mysshw-cfg-test-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "mysshw")
	// Windows 上 exec 启动进程时会自动补 .exe, 二进制不带扩展名会启动失败
	// (表现为输出为空 + 退出码 0, 集成测试全部误报失败)
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = projectRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		panic("build failed: " + err.Error() + "\n" + string(out))
	}
	testBinary = bin
	os.Exit(m.Run())
}

const fixtureTOML = `
[[nodes]]
groups = "Production"
[[nodes.ssh]]
name = "prod-1"
alias = "Web01"
host = "10.0.0.1"
user = "app"
port = 22
password = "${MYSSHW_PWD_prod_1}"

[[nodes.ssh]]
name = "prod-2"
host = "10.0.0.2"
user = "root"
port = 2222
password = "${MYSSHW_PWD_prod_2}"

[[nodes]]
groups = "Staging"
[[nodes.ssh]]
name = "stag-1"
host = "192.168.1.1"
user = "deploy"
`

func writeFixtureConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mysshw.toml")
	require.NoError(t, os.WriteFile(path, []byte(fixtureTOML), 0600))
	return path
}

// runConfigCmd 跑 mysshw config <subargs>, 捕获输出 + 退出码
func runConfigCmd(t *testing.T, cfgPath string, subargs ...string) (string, int) {
	t.Helper()
	args := append([]string{"-c", cfgPath, "config"}, subargs...)
	return runMySshwCmd(t, args...)
}

// runMySshwCmd 跑 mysshw <args>, 捕获输出 + 退出码
//
// 用于测试顶层子命令 (export / import / list / exec 等不隶属 config 的命令)。
// 历史上 import_export_test.go 错误地把 export/import 走 runConfigCmd
// 导致被多加了 "config" 子命令前缀, 详见 import_export_test.go 顶部说明。
func runMySshwCmd(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(testBinary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if ee, ok := err.(*exec.ExitError); ok {
		exitCode = ee.ExitCode()
	}
	return stdout.String() + stderr.String(), exitCode
}

// ============================================================
// list
// ============================================================

func TestConfigList_Plain(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "list")
	assert.Equal(t, 0, exitCode, "expected success, got: %s", out)
	assert.Contains(t, out, "prod-1")
	assert.Contains(t, out, "prod-2")
	assert.Contains(t, out, "stag-1")
}

func TestConfigList_JSON(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "list", "--format", "json")
	assert.Equal(t, 0, exitCode)

	start := strings.Index(out, "[")
	require.GreaterOrEqual(t, start, 0, "no JSON array in output: %s", out)
	jsonPart := out[start:]

	var nodes []map[string]any
	require.NoError(t, json.Unmarshal([]byte(jsonPart), &nodes))
	assert.NotEmpty(t, nodes)
	for _, n := range nodes {
		_, hasPwd := n["password"]
		assert.False(t, hasPwd, "JSON 不能含 password 字段")
	}
}

func TestConfigList_GroupFilter(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "list", "--group", "Production", "--format", "json")
	assert.Equal(t, 0, exitCode)

	start := strings.Index(out, "[")
	jsonPart := out[start:]
	var nodes []map[string]any
	require.NoError(t, json.Unmarshal([]byte(jsonPart), &nodes))
	for _, n := range nodes {
		assert.Equal(t, "Production", n["group"])
	}
}

func TestConfigList_EmptyConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mysshw.toml")
	require.NoError(t, os.WriteFile(path, []byte(""), 0600))
	out, exitCode := runConfigCmd(t, path, "list")
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, out, "no nodes")
}

// ============================================================
// get
// ============================================================

func TestConfigGet_ByName(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "get", "prod-1")
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, out, "Name:         prod-1")
	assert.Contains(t, out, "Host:         10.0.0.1")
	assert.Contains(t, out, "Alias:        Web01")
	assert.NotContains(t, out, "${MYSSHW_PWD_prod_1}")
}

func TestConfigGet_ByAlias(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "get", "Web01")
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, out, "Name:         prod-1")
}

func TestConfigGet_NotFound(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "get", "nonexistent")
	assert.NotZero(t, exitCode)
	assert.Equal(t, 78, exitCode, "got: %s", out)
}

func TestConfigGet_MissingArg(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "get")
	assert.NotZero(t, exitCode)
	assert.Equal(t, 64, exitCode, "got: %s", out)
}

// ============================================================
// add
// ============================================================

func TestConfigAdd_DryRun(t *testing.T) {
	path := writeFixtureConfig(t)
	origData, _ := os.ReadFile(path)

	out, exitCode := runConfigCmd(t, path,
		"add",
		"--group", "NewGroup",
		"--name", "new-1",
		"--host", "10.0.0.99",
		"--user", "deploy",
	)
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, out, "dry-run")

	newData, _ := os.ReadFile(path)
	assert.Equal(t, origData, newData, "dry-run 不应写文件")
}

func TestConfigAdd_WithConfirm(t *testing.T) {
	path := writeFixtureConfig(t)

	_, exitCode := runConfigCmd(t, path,
		"add",
		"--group", "NewGroup",
		"--name", "new-1",
		"--host", "10.0.0.99",
		"--user", "deploy",
		"--confirm",
	)
	assert.Equal(t, 0, exitCode)

	cfg, _ := config.ReadConfigOrEmpty(path)
	found := false
	for _, g := range cfg.Nodes {
		for _, n := range g.SSHNodes {
			if n.Name == "new-1" {
				found = true
				assert.Equal(t, "10.0.0.99", n.Host)
			}
		}
	}
	assert.True(t, found)
}

func TestConfigAdd_DuplicateName(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path,
		"add",
		"--group", "Production",
		"--name", "prod-1", // 重复
		"--host", "10.0.0.99",
		"--confirm",
	)
	assert.NotZero(t, exitCode)
	assert.Equal(t, 78, exitCode, "got: %s", out)
}

func TestConfigAdd_DuplicateAlias(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path,
		"add",
		"--group", "NewGroup",
		"--name", "another",
		"--alias", "Web01", // 重复
		"--host", "10.0.0.99",
		"--confirm",
	)
	assert.NotZero(t, exitCode)
	assert.Equal(t, 78, exitCode, "got: %s", out)
}

func TestConfigAdd_MissingRequired(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path,
		"add",
		"--name", "x",
		"--host", "10.0.0.1",
		// 缺 --group
	)
	assert.NotZero(t, exitCode)
	assert.Equal(t, 64, exitCode, "got: %s", out)
}

// ============================================================
// remove
// ============================================================

func TestConfigRemove_DryRun(t *testing.T) {
	path := writeFixtureConfig(t)
	origData, _ := os.ReadFile(path)

	_, exitCode := runConfigCmd(t, path, "remove", "prod-1")
	assert.Equal(t, 0, exitCode)

	newData, _ := os.ReadFile(path)
	assert.Equal(t, origData, newData, "dry-run 不修改文件")
}

func TestConfigRemove_WithConfirm(t *testing.T) {
	path := writeFixtureConfig(t)

	_, exitCode := runConfigCmd(t, path, "remove", "prod-1", "--confirm")
	assert.Equal(t, 0, exitCode)

	cfg, _ := config.ReadConfigOrEmpty(path)
	for _, g := range cfg.Nodes {
		for _, n := range g.SSHNodes {
			assert.NotEqual(t, "prod-1", n.Name)
		}
	}
}

func TestConfigRemove_NotFound(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "remove", "nope", "--confirm")
	assert.NotZero(t, exitCode)
	assert.Equal(t, 78, exitCode, "got: %s", out)
}

// ============================================================
// update
// ============================================================

func TestConfigUpdate_DryRun(t *testing.T) {
	path := writeFixtureConfig(t)
	origData, _ := os.ReadFile(path)

	_, exitCode := runConfigCmd(t, path, "update", "prod-1", "--port", "2222")
	assert.Equal(t, 0, exitCode)

	newData, _ := os.ReadFile(path)
	assert.Equal(t, origData, newData, "dry-run 不修改文件")
}

func TestConfigUpdate_Port(t *testing.T) {
	path := writeFixtureConfig(t)

	_, exitCode := runConfigCmd(t, path, "update", "prod-1", "--port", "2222", "--confirm")
	assert.Equal(t, 0, exitCode)

	cfg, _ := config.ReadConfigOrEmpty(path)
	for _, g := range cfg.Nodes {
		for _, n := range g.SSHNodes {
			if n.Name == "prod-1" {
				assert.Equal(t, 2222, n.Port)
			}
		}
	}
}

func TestConfigUpdate_NoChanges(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "update", "prod-1", "--confirm")
	assert.NotZero(t, exitCode)
	assert.Equal(t, 64, exitCode, "got: %s", out)
}

// ============================================================
// diff
// ============================================================

func TestConfigDiff_SameNode(t *testing.T) {
	path := writeFixtureConfig(t)
	_, exitCode := runConfigCmd(t, path, "diff", "prod-1", "prod-2")
	assert.Equal(t, 0, exitCode)
}

func TestConfigDiff_NotFound(t *testing.T) {
	path := writeFixtureConfig(t)
	out, exitCode := runConfigCmd(t, path, "diff", "prod-1", "nope")
	assert.NotZero(t, exitCode)
	assert.Equal(t, 78, exitCode, "got: %s", out)
}

// ============================================================
// 集成: add → update → remove 完整 lifecycle
// ============================================================

func TestConfigCRUD_Lifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mysshw.toml")
	require.NoError(t, os.WriteFile(path, []byte(""), 0600))

	// 1. add
	_, exitCode := runConfigCmd(t, path,
		"add",
		"--group", "Test",
		"--name", "lifecycle",
		"--host", "1.2.3.4",
		"--user", "u",
		"--password", "${MYSSHW_PWD_lifecycle}",
		"--confirm",
	)
	assert.Equal(t, 0, exitCode)

	cfg, _ := config.ReadConfigOrEmpty(path)
	require.Equal(t, 1, len(cfg.Nodes))
	assert.Equal(t, "lifecycle", cfg.Nodes[0].SSHNodes[0].Name)

	// 2. update
	_, exitCode = runConfigCmd(t, path, "update", "lifecycle",
		"--port", "9999",
		"--alias", "lc",
		"--confirm",
	)
	assert.Equal(t, 0, exitCode)

	cfg, _ = config.ReadConfigOrEmpty(path)
	assert.Equal(t, 9999, cfg.Nodes[0].SSHNodes[0].Port)
	assert.Equal(t, "lc", cfg.Nodes[0].SSHNodes[0].Alias)

	// 3. remove
	_, exitCode = runConfigCmd(t, path, "remove", "lifecycle", "--confirm")
	assert.Equal(t, 0, exitCode)

	cfg, _ = config.ReadConfigOrEmpty(path)
	for _, g := range cfg.Nodes {
		for _, n := range g.SSHNodes {
			assert.NotEqual(t, "lifecycle", n.Name)
		}
	}
}

// ============================================================
// R6: 配置路径解析 (resolveCfgPathForCmd / resolveCfgPathFromRaw)
// ============================================================

// withCfgPath 临时替换 config.CFG_PATH (包级全局), 测试结束后恢复
func withCfgPath(t *testing.T, p string) {
	t.Helper()
	orig := config.CFG_PATH
	config.CFG_PATH = p
	t.Cleanup(func() { config.CFG_PATH = orig })
}

// withCfgPathResolver 临时注入解析实现 (覆盖解析失败分支, 不改动 config 包)
func withCfgPathResolver(t *testing.T, fn func(string) (string, error)) {
	t.Helper()
	orig := cfgPathResolver
	cfgPathResolver = fn
	t.Cleanup(func() { cfgPathResolver = orig })
}

// normPathForCompare 统一分隔符 (Windows 下再转小写), 用于跨平台路径比较
func normPathForCompare(s string) string {
	n := strings.ReplaceAll(s, "\\", "/")
	if runtime.GOOS == "windows" {
		n = strings.ToLower(n)
	}
	return n
}

func TestResolveCfgPathForCmd_DefaultTildeExpandsToHome(t *testing.T) {
	withCfgPath(t, "")
	got, err := resolveCfgPathForCmd()
	require.NoError(t, err)

	u, err := user.Current()
	require.NoError(t, err)
	assert.Equal(t,
		normPathForCompare(filepath.Join(u.HomeDir, ".mysshw.toml")),
		normPathForCompare(got),
		"默认 ~/.mysshw.toml 必须解析到家目录")

	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.False(t, samePathForCmd(got, cwd),
		"默认配置路径不得等于当前工作目录: got=%s cwd=%s", got, cwd)
}

func TestResolveCfgPathFromRaw_BlankFallsBackToDefault(t *testing.T) {
	u, err := user.Current()
	require.NoError(t, err)
	want := normPathForCompare(filepath.Join(u.HomeDir, ".mysshw.toml"))
	cwd, err := os.Getwd()
	require.NoError(t, err)

	for _, raw := range []string{"", "   ", "\t", "\n "} {
		got, err := resolveCfgPathFromRaw(raw)
		require.NoError(t, err, "raw=%q", raw)
		assert.Equal(t, want, normPathForCompare(got), "raw=%q", raw)
		assert.False(t, samePathForCmd(got, cwd), "raw=%q 不得落到当前工作目录", raw)
	}
}

func TestResolveCfgPathFromRaw_TildeCfgFlagExpandsToHome(t *testing.T) {
	u, err := user.Current()
	require.NoError(t, err)

	got, err := resolveCfgPathFromRaw("~/custom/mysshw.toml")
	require.NoError(t, err)
	assert.Equal(t,
		normPathForCompare(filepath.Join(u.HomeDir, "custom", "mysshw.toml")),
		normPathForCompare(got),
		"含 ~ 的 --cfg 必须解析到家目录")
}

func TestResolveCfgPathFromRaw_AbsolutePathReturnedUnchanged(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "abs.toml")
	got, err := resolveCfgPathFromRaw(abs)
	require.NoError(t, err)
	assert.Equal(t, abs, got, "绝对路径必须原样返回")
}

func TestResolveCfgPathFromRaw_RelativePathStillJoinsCwd(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	got, err := resolveCfgPathFromRaw("sub/mysshw.toml")
	require.NoError(t, err)
	assert.Equal(t,
		normPathForCompare(filepath.Join(cwd, "sub", "mysshw.toml")),
		normPathForCompare(got),
		"普通相对路径保持既有行为 (相对当前工作目录)")
}

func TestResolveCfgPathFromRaw_RejectsUnsupportedForms(t *testing.T) {
	// 这些写法在 config.GetCfgPath 下会落到当前工作目录 (cwd/~, cwd/~user, cwd/$HOME ...),
	// 必须显式拒绝, 不能悄悄把配置写到 CWD
	for _, raw := range []string{"~", "~cnphp/x.toml", "$HOME", "$HOME/.mysshw.toml", "."} {
		got, err := resolveCfgPathFromRaw(raw)
		require.Error(t, err, "raw=%q 不应被接受", raw)
		assert.Empty(t, got, "raw=%q", raw)
		assert.Contains(t, err.Error(), "mysshw::", "raw=%q", raw)
	}
}

func TestResolveCfgPathImpl_RejectsCwdResult(t *testing.T) {
	// "." 经 config.GetCfgPath 解析后等于当前工作目录 (即 config.GetCfgPath("") 的旧行为)
	_, err := resolveCfgPathImpl(".")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "current working directory")
}

func TestResolveCfgPathForCmd_ResolverFailurePropagates(t *testing.T) {
	withCfgPath(t, "")
	withCfgPathResolver(t, func(string) (string, error) {
		return "", fmt.Errorf("mysshw:: injected home lookup failure")
	})

	got, err := resolveCfgPathForCmd()
	require.Error(t, err)
	assert.Empty(t, got)
	assert.Contains(t, err.Error(), "injected home lookup failure")
}

// TestResolveCfgPathFromRaw_HomeLookupFailure 覆盖真实实现里"取不到家目录"的失败分支:
// 带子目录的 "~/" 由 cmd 层用 cmdUserHomeDir 展开, 注入失败后必须返回 mysshw:: 错误且不落到 CWD
func TestResolveCfgPathFromRaw_HomeLookupFailure(t *testing.T) {
	orig := cmdUserHomeDir
	cmdUserHomeDir = func() (string, error) {
		return "", fmt.Errorf("injected user.Current failure")
	}
	t.Cleanup(func() { cmdUserHomeDir = orig })

	got, err := resolveCfgPathFromRaw("~/custom/mysshw.toml")
	require.Error(t, err)
	assert.Empty(t, got)
	assert.Contains(t, err.Error(), "mysshw::")
	assert.Contains(t, err.Error(), "injected user.Current failure")

	// 默认路径 "~/.mysshw.toml" 的目录部分恰好是 "~/", 由 config.GetCfgPath 展开
	// (不经过 cmdUserHomeDir), 因此注入失败不影响它 —— 如实断言它仍解析到家目录且不残留 ~
	got2, err2 := resolveCfgPathFromRaw("")
	require.NoError(t, err2)
	assert.NotContains(t, got2, "~")
	assert.NotEmpty(t, got2)
}

// TestResolveCfgPathFromRaw_TildeSubdirMatchesConfigGetCfgPath 断言带子目录的 "~/" 与
// config.GetCfgPath 对 "~/<file>" 的展开结果落在同一个家目录下 (只读, 不写任何文件)
func TestResolveCfgPathFromRaw_TildeSubdirMatchesConfigGetCfgPath(t *testing.T) {
	home, err := cmdUserHomeDir()
	require.NoError(t, err)
	require.NotEmpty(t, home)

	got, err := resolveCfgPathFromRaw("~/custom/mysshw.toml")
	require.NoError(t, err)
	want := filepath.Join(home, "custom", "mysshw.toml")
	assert.Equal(t, normPathForCompare(want), normPathForCompare(got))
	assert.NotContains(t, got, "~", "解析结果里不应残留 ~ 目录段")
}

// ============================================================
// R6: loadOrCreateConfig 必须在解析后的路径上读
// ============================================================

func TestLoadOrCreateConfig_ReadsResolvedAbsolutePath(t *testing.T) {
	path := writeFixtureConfig(t)
	withCfgPath(t, path)

	cfg, err := loadOrCreateConfig()
	require.NoError(t, err)
	require.NotNil(t, cfg)
	require.Len(t, cfg.Nodes, 2, "应读到 fixture 的两个节点组")
}

func TestLoadOrCreateConfig_UsesResolvedPathNotCwd(t *testing.T) {
	// CWD 里放一份"陷阱"配置: 若 loadOrCreateConfig 仍用未解析/相对路径就会读到它
	dir := t.TempDir()
	t.Chdir(dir)
	trap := filepath.Join(dir, ".mysshw.toml")
	require.NoError(t, os.WriteFile(trap, []byte(
		"[[nodes]]\ngroups = \"Trap\"\n[[nodes.ssh]]\nname = \"trap-1\"\nhost = \"10.9.9.9\"\nuser = \"root\"\n"), 0600))

	withCfgPath(t, "")
	resolved, err := resolveCfgPathForCmd()
	require.NoError(t, err)
	require.False(t, samePathForCmd(resolved, dir), "解析后的默认路径不得是 CWD")

	// 只读: 解析后的默认路径 (家目录) 存在与否都不写盘
	want, wantErr := config.ReadConfigOrEmpty(resolved)
	got, gotErr := loadOrCreateConfig()
	assert.Equal(t, wantErr == nil, gotErr == nil, "错误状态应与直接读解析后路径一致")
	if wantErr == nil {
		require.NotNil(t, got)
		for _, g := range got.Nodes {
			assert.NotEqual(t, "Trap", g.Groups, "不得读到当前工作目录下的配置")
		}
		assert.Equal(t, len(want.Nodes), len(got.Nodes))
	}
}

func TestLoadOrCreateConfig_ResolverFailure(t *testing.T) {
	withCfgPath(t, "")
	withCfgPathResolver(t, func(string) (string, error) {
		return "", fmt.Errorf("mysshw:: injected home lookup failure")
	})

	cfg, err := loadOrCreateConfig()
	require.Error(t, err)
	assert.Nil(t, cfg)
}

// ============================================================
// R6: 写盘路径也必须解析 (集成: 相对 --cfg 在指定 CWD 下写盘)
// ============================================================

// runMySshwCmdIn 在指定工作目录跑 mysshw <args>, 捕获输出 + 退出码
func runMySshwCmdIn(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(testBinary, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if ee, ok := err.(*exec.ExitError); ok {
		exitCode = ee.ExitCode()
	}
	return stdout.String() + stderr.String(), exitCode
}

func TestConfigAdd_WritesResolvedRelativeCfgPath(t *testing.T) {
	dir := t.TempDir()
	// 相对 --cfg: 解析后应写到 <dir>/mysshw.toml
	out, exitCode := runMySshwCmdIn(t, dir,
		"-c", "mysshw.toml", "config", "add",
		"--group", "probe", "--name", "probe-1",
		"--host", "127.0.0.1", "--user", "u", "--confirm")
	assert.Equal(t, 0, exitCode, "out: %s", out)

	data, err := os.ReadFile(filepath.Join(dir, "mysshw.toml"))
	require.NoError(t, err, "应写到解析后的路径; out: %s", out)
	assert.Contains(t, string(data), "probe-1")
}
