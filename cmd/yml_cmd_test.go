package cmd

import (
	"bytes"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"mysshw/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================
// yml 命令单元测试 (R1 / R2 / R5a)
//
// 测试策略:
//   - 配置文件读写通过 ymlReadConfigFile / ymlWriteConfig 注入内存文件系统,
//     绝不触碰用户真实的 ~/.mysshw.toml
//   - R1 断言写入路径 "不是当前工作目录" (go test 时 cwd = cmd/ 目录)
//   - 另有一个真实文件用例覆盖 config.WriteTomlWithBackup 的原子写 + 自动备份
// ============================================================

// ------------------------------------------------------------
// 测试夹具
// ------------------------------------------------------------

// ymlFakeFS 内存文件系统: 记录写入路径, 支持注入损坏 / 失败
type ymlFakeFS struct {
	files          map[string][]byte
	writes         []string
	corruptOnWrite bool
	readErr        error
	writeErr       error
}

func newYMLFakeFS() *ymlFakeFS {
	return &ymlFakeFS{files: make(map[string][]byte)}
}

func (f *ymlFakeFS) read(p string) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	if data, ok := f.files[p]; ok {
		return data, nil
	}
	return nil, os.ErrNotExist
}

func (f *ymlFakeFS) write(p string, data []byte) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.writes = append(f.writes, p)
	if f.corruptOnWrite {
		f.files[p] = []byte("groups = \"broken")
		return nil
	}
	f.files[p] = append([]byte(nil), data...)
	return nil
}

// ymlTestEnv 测试环境: 内存 FS + 告警缓冲 + 解析后的目标路径
type ymlTestEnv struct {
	fs      *ymlFakeFS
	warn    *bytes.Buffer
	cfgPath string
}

// newYMLTestEnv 安装内存文件系统并把 config.CFG_PATH 指向 cfgPath
// existing == nil 表示目标配置文件不存在
func newYMLTestEnv(t *testing.T, cfgPath string, existing []byte) *ymlTestEnv {
	t.Helper()

	fs := newYMLFakeFS()
	warn := &bytes.Buffer{}

	oldRead, oldWrite := ymlReadConfigFile, ymlWriteConfig
	oldWarn, oldCfg := ymlWarnWriter, config.CFG_PATH

	ymlReadConfigFile = fs.read
	ymlWriteConfig = fs.write
	ymlWarnWriter = warn
	config.CFG_PATH = cfgPath

	resolved, err := config.GetCfgPath(cfgPath)
	require.NoError(t, err)
	if existing != nil {
		fs.files[resolved] = existing
	}

	t.Cleanup(func() {
		ymlReadConfigFile, ymlWriteConfig = oldRead, oldWrite
		ymlWarnWriter, config.CFG_PATH = oldWarn, oldCfg
	})

	return &ymlTestEnv{fs: fs, warn: warn, cfgPath: resolved}
}

// tempCfgPath 返回临时目录下的配置文件路径 (绝对路径, 以 .toml 结尾)
func tempCfgPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "mysshw.toml")
}

// writeYMLFixture 写一个临时 sshw YAML 文件并返回路径
func writeYMLFixture(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sshw.yml")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

// mustParseYML 解析 YAML 并返回节点 + 告警文本
func mustParseYML(t *testing.T, yamlText string) ([]ymlNode, string) {
	t.Helper()
	warn := &bytes.Buffer{}
	nodes, err := parseYMLNodes([]byte(yamlText), func(msg string) {
		warn.WriteString(msg + "\n")
	})
	require.NoError(t, err)
	return nodes, warn.String()
}

// ymlSampleFragment 一个合法的最小 TOML 片段 (供 appendToConfigFile 用)
const ymlSampleFragment = `[[nodes]]
groups = "g"

[[nodes.ssh]]
name = "n1"
host = "1.1.1.1"
port = 22

`

const ymlSampleYAML = `- name: prod
  children:
  - { name: web1, host: 10.0.0.9, user: root, port: 22 }
`

// ============================================================
// R1: 写入目标必须是 config.CFG_PATH, 绝不能是当前工作目录
// ============================================================

func TestResolveYMLConfigPath_DefaultIsHomeNotCwd(t *testing.T) {
	old := config.CFG_PATH
	config.CFG_PATH = config.CFGPATH
	t.Cleanup(func() { config.CFG_PATH = old })

	got, err := resolveYMLConfigPath()
	require.NoError(t, err)

	u, err := user.Current()
	require.NoError(t, err)
	assert.Equal(t, path.Join(u.HomeDir, ".mysshw.toml"), got)

	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.NotEqual(t, filepath.ToSlash(cwd), got, "R1: 绝不能解析到当前工作目录")
}

func TestResolveYMLConfigPath_EmptyFallsBackToDefault(t *testing.T) {
	old := config.CFG_PATH
	config.CFG_PATH = ""
	t.Cleanup(func() { config.CFG_PATH = old })

	got, err := resolveYMLConfigPath()
	require.NoError(t, err)

	u, err := user.Current()
	require.NoError(t, err)
	assert.Equal(t, path.Join(u.HomeDir, ".mysshw.toml"), got, "空 CFG_PATH 必须回退到默认路径")

	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.NotEqual(t, filepath.ToSlash(cwd), got, "R1: 空路径也不得落到当前工作目录")
}

func TestAppendToConfigFile_DefaultPath_NotCwd(t *testing.T) {
	env := newYMLTestEnv(t, config.CFGPATH, nil)

	require.NoError(t, appendToConfigFile(ymlSampleFragment))

	u, err := user.Current()
	require.NoError(t, err)
	want := path.Join(u.HomeDir, ".mysshw.toml")

	require.Len(t, env.fs.writes, 1)
	assert.Equal(t, want, env.fs.writes[0], "R1: 必须写入家目录下的 .mysshw.toml")

	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.NotEqual(t, filepath.ToSlash(cwd), env.fs.writes[0], "R1: 绝不能写入当前工作目录")

	c, err := verifyTOMLContent(env.fs.files[want])
	require.NoError(t, err)
	require.Len(t, c.Nodes, 1)
	assert.Equal(t, "g", c.Nodes[0].Groups)
	require.Len(t, c.Nodes[0].SSHNodes, 1)
	assert.Equal(t, "n1", c.Nodes[0].SSHNodes[0].Name)
}

func TestAppendToConfigFile_CustomCfgPath(t *testing.T) {
	cfg := tempCfgPath(t)
	env := newYMLTestEnv(t, cfg, nil)

	require.NoError(t, appendToConfigFile(ymlSampleFragment))

	require.Len(t, env.fs.writes, 1)
	assert.Equal(t, filepath.ToSlash(cfg), env.fs.writes[0], "--cfg 指定的路径必须被尊重")
}

func TestAppendToConfigFile_TargetExists_KeepsExisting(t *testing.T) {
	existing := []byte(`[[nodes]]
groups = "old"

[[nodes.ssh]]
name = "old1"
host = "10.0.0.1"
port = 22
`)
	env := newYMLTestEnv(t, tempCfgPath(t), existing)

	require.NoError(t, appendToConfigFile(ymlSampleFragment))

	require.Len(t, env.fs.writes, 1)
	final := string(env.fs.files[env.cfgPath])

	assert.Contains(t, final, `groups = "old"`, "原有内容必须保留")
	assert.Contains(t, final, `name = "old1"`)
	assert.Contains(t, final, `name = "n1"`, "新内容必须追加")

	c, err := verifyTOMLContent([]byte(final))
	require.NoError(t, err)
	assert.Equal(t, 2, countYMLNodes(c))
}

func TestAppendToConfigFile_TargetNotExists_Creates(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)

	require.NoError(t, appendToConfigFile(ymlSampleFragment))

	data, ok := env.fs.files[env.cfgPath]
	require.True(t, ok, "目标不存在时应创建配置文件")

	c, err := verifyTOMLContent(data)
	require.NoError(t, err)
	assert.Equal(t, 1, countYMLNodes(c))
}

func TestAppendToConfigFile_EncryptedTarget_Refuses(t *testing.T) {
	encrypted := append([]byte("MSEC"), bytes.Repeat([]byte{0x01}, 64)...)
	env := newYMLTestEnv(t, tempCfgPath(t), encrypted)

	err := appendToConfigFile(ymlSampleFragment)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "已加密")
	assert.Empty(t, env.fs.writes, "加密配置不得被覆盖")
}

func TestAppendToConfigFile_ExistingUnparsable_NoWrite(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), []byte("[[nodes]\ngroups = \n"))

	err := appendToConfigFile(ymlSampleFragment)
	require.Error(t, err)
	assert.Empty(t, env.fs.writes, "往返校验失败不得落盘")
}

// 真实文件系统: 覆盖 config.WriteTomlWithBackup 的原子写 + 自动备份 + 迁移后自检
func TestAppendToConfigFile_RealFile_BackupAndSelfCheck(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mysshw.toml")
	existing := `[[nodes]]
groups = "old"

[[nodes.ssh]]
name = "old1"
host = "10.0.0.1"
port = 22
`
	require.NoError(t, os.WriteFile(cfg, []byte(existing), 0o600))

	oldCfg := config.CFG_PATH
	oldRead, oldWrite := ymlReadConfigFile, ymlWriteConfig
	config.CFG_PATH = cfg
	ymlReadConfigFile = os.ReadFile
	ymlWriteConfig = config.WriteTomlWithBackup
	t.Cleanup(func() {
		config.CFG_PATH = oldCfg
		ymlReadConfigFile, ymlWriteConfig = oldRead, oldWrite
	})

	require.NoError(t, appendToConfigFile(ymlSampleFragment))

	data, err := os.ReadFile(cfg)
	require.NoError(t, err)
	c, err := verifyTOMLContent(data)
	require.NoError(t, err)
	assert.Equal(t, 2, countYMLNodes(c), "原有节点 + 新增节点")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	bak := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".bak") {
			bak++
		}
	}
	assert.GreaterOrEqual(t, bak, 1, "覆盖写入前必须自动备份原配置")
}

func TestRunYMLMigration_WritesToConfiguredPath_NotCwd(t *testing.T) {
	env := newYMLTestEnv(t, config.CFGPATH, nil)
	ymlPath := writeYMLFixture(t, ymlSampleYAML)

	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, out: &bytes.Buffer{}}))

	require.Len(t, env.fs.writes, 1)
	u, err := user.Current()
	require.NoError(t, err)
	assert.Equal(t, path.Join(u.HomeDir, ".mysshw.toml"), env.fs.writes[0])

	cwd, err := os.Getwd()
	require.NoError(t, err)
	assert.NotEqual(t, filepath.ToSlash(cwd), env.fs.writes[0], "R1: 端到端也不得写入当前工作目录")
}

// ============================================================
// R2: 迁移器补齐 (jump / 嵌套组 / 不支持字段 / 未知 key / port / 转义)
// ============================================================

func TestParseYMLNodes_JumpMapsToProxy(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { name: web1, host: 10.0.0.9, jump: bastion }
`)
	require.Len(t, nodes, 1)
	assert.Equal(t, "bastion", nodes[0].Proxy, "sshw 的 jump 必须映射为 mysshw 的 proxy")
	assert.Empty(t, warns)

	out := convertYAMLToTOML(nodes)
	assert.Contains(t, out, `proxy = "bastion"`)
	assert.NotContains(t, out, "jump")
}

func TestParseYMLNodes_UnsupportedFieldsWarn(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { name: web1, host: 10.0.0.9, agentpath: /tmp/agent.sock, callback-shells: "ls -l" }
`)
	require.Len(t, nodes, 1, "不支持字段不得导致节点被丢弃")
	assert.Equal(t, "web1", nodes[0].Name)

	assert.Contains(t, warns, "agentpath")
	assert.Contains(t, warns, "callback-shells")

	out := convertYAMLToTOML(nodes)
	assert.NotContains(t, out, "agentpath")
	assert.NotContains(t, out, "callback-shells")
}

func TestParseYMLNodes_UnknownKeyWarns(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { name: web1, host: 10.0.0.9, somethingnew: 42 }
`)
	require.Len(t, nodes, 1)
	assert.Contains(t, warns, "somethingnew", "未知 key 必须逐条 warn, 不得静默丢弃")
}

func TestParseYMLNodes_NestedChildrenFlattened(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: outer
  children:
  - name: inner
    children:
    - { name: s1, host: 1.1.1.1 }
`)
	require.Len(t, nodes, 1)
	assert.Equal(t, "outer/inner", nodes[0].Group, "嵌套组必须展平为路径")
	assert.Equal(t, "s1", nodes[0].Name)
	assert.Contains(t, warns, "嵌套组")

	out := convertYAMLToTOML(nodes)
	assert.Contains(t, out, `groups = "outer/inner"`)
}

func TestParseYMLNodes_PortStringAndInt(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { name: s1, host: 1.1.1.1, port: "2222" }
  - { name: s2, host: 1.1.1.2, port: 22 }
`)
	require.Len(t, nodes, 2)
	assert.Equal(t, 2222, nodes[0].Port, "字符串端口必须兼容")
	assert.Equal(t, 22, nodes[1].Port)
	assert.Empty(t, warns)
}

func TestParseYMLNodes_InvalidPortWarnsAndDefaults(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { name: s1, host: 1.1.1.1, port: abc }
`)
	require.Len(t, nodes, 1)
	assert.Equal(t, 0, nodes[0].Port)
	assert.Contains(t, warns, "port")

	out := convertYAMLToTOML(nodes)
	assert.Contains(t, out, "port = 22", "非法端口回退默认值 22")
}

func TestParseYMLNodes_PortOutOfRangeSkipsNode(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { name: s1, host: 1.1.1.1, port: 70000 }
`)
	assert.Empty(t, nodes)
	assert.Contains(t, warns, "超出")
}

func TestParseYMLNodes_MissingNameOrHostSkips(t *testing.T) {
	nodes, warns := mustParseYML(t, `- name: prod
  children:
  - { host: 1.1.1.1 }
  - { name: s2 }
`)
	assert.Empty(t, nodes)
	assert.Contains(t, warns, "缺少 name")
	assert.Contains(t, warns, "缺少 host")
}

func TestParseYMLNodes_GroupWithoutNameUsesDefault(t *testing.T) {
	nodes, warns := mustParseYML(t, `- children:
  - { name: s1, host: 1.1.1.1 }
`)
	require.Len(t, nodes, 1)
	assert.Equal(t, "Default", nodes[0].Group)
	assert.Contains(t, warns, "Default")
}

func TestParseYMLNodes_TopLevelNodeGoesToDefault(t *testing.T) {
	nodes, warns := mustParseYML(t, `- { name: s1, host: 1.1.1.1 }
`)
	require.Len(t, nodes, 1)
	assert.Equal(t, "Default", nodes[0].Group)
	assert.Contains(t, warns, "Default")
}

func TestParseYMLNodes_TopLevelNotSequence(t *testing.T) {
	_, err := parseYMLNodes([]byte("name: prod\nchildren: []\n"), func(string) {})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "顶层应为分组列表")
}

func TestParseYMLNodes_InvalidYAML(t *testing.T) {
	_, err := parseYMLNodes([]byte("[unclosed\n"), func(string) {})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "YAML parsing error")
}

func TestParseYMLNodes_EmptyDocument(t *testing.T) {
	nodes, err := parseYMLNodes([]byte("# only a comment\n"), func(string) {})
	require.NoError(t, err)
	assert.Empty(t, nodes)
}

func TestConvertYAMLToTOML_DefaultsAndOptionalFields(t *testing.T) {
	nodes := []ymlNode{
		{Group: "prod", Name: "p1", Host: "10.0.0.1"},
		{
			Group: "prod", Name: "p2", Host: "10.0.0.2", Port: 2222, User: "root",
			Password: "pw", KeyPath: "/k", Passphrase: "pp", Alias: "a2", Proxy: "bastion",
		},
		{Group: "dev", Name: "d1", Host: "10.0.0.3"},
	}

	out := convertYAMLToTOML(nodes)

	assert.Equal(t, 2, strings.Count(out, "[[nodes]]\n"))
	assert.Equal(t, 3, strings.Count(out, "[[nodes.ssh]]\n"))
	assert.Contains(t, out, `groups = "prod"`)
	assert.Contains(t, out, `groups = "dev"`)
	assert.Contains(t, out, "port = 22", "缺省端口渲染为 22")
	assert.Contains(t, out, "port = 2222")

	// 可选字段只在有值时输出
	assert.Equal(t, 1, strings.Count(out, "password = "))
	assert.Equal(t, 1, strings.Count(out, "keypath = "))
	assert.Equal(t, 1, strings.Count(out, "passphrase = "))
	assert.Equal(t, 1, strings.Count(out, "alias = "))
	assert.Equal(t, 1, strings.Count(out, "proxy = "))

	c, err := verifyTOMLContent([]byte(out))
	require.NoError(t, err)
	require.NoError(t, verifyPlannedNodes(c, nodes))
}

func TestConvertYAMLToTOML_QuotesSpecialCharsInValues(t *testing.T) {
	name := `srv "q" \ b 's'`
	nodes := []ymlNode{{Group: "g", Name: name, Host: "1.1.1.1", Password: `p'w\d"`}}

	out := convertYAMLToTOML(nodes)

	assert.Contains(t, out, `name = "srv \"q\" \\ b 's'"`)
	assert.Contains(t, out, `password = "p'w\\d\""`)
	// 回归: 旧实现把单引号转义成 \' (在 TOML 双引号字面量里既多余又非法)
	assert.NotContains(t, out, `\'`)

	c, err := verifyTOMLContent([]byte(out))
	require.NoError(t, err)
	require.Len(t, c.Nodes, 1)
	require.Len(t, c.Nodes[0].SSHNodes, 1)
	assert.Equal(t, name, c.Nodes[0].SSHNodes[0].Name, "特殊字符必须无损往返")
	assert.Equal(t, `p'w\d"`, c.Nodes[0].SSHNodes[0].Password)
}

func TestConvertYAMLToTOML_QuotesGroupName(t *testing.T) {
	group := `gr"oup\1`
	nodes := []ymlNode{{Group: group, Name: "n1", Host: "1.1.1.1"}}

	out := convertYAMLToTOML(nodes)
	assert.Contains(t, out, `groups = "gr\"oup\\1"`)

	c, err := verifyTOMLContent([]byte(out))
	require.NoError(t, err)
	require.Len(t, c.Nodes, 1)
	assert.Equal(t, group, c.Nodes[0].Groups, "组名必须无损往返")
}

func TestParseYMLNodes_SpecialCharsRoundTrip(t *testing.T) {
	nodes, _ := mustParseYML(t, `- name: g
  children:
  - name: 'srv "q" \ b ''s'''
    host: 1.1.1.1
`)
	require.Len(t, nodes, 1)
	assert.Equal(t, `srv "q" \ b 's'`, nodes[0].Name)

	out := convertYAMLToTOML(nodes)
	c, err := verifyTOMLContent([]byte(out))
	require.NoError(t, err)
	require.NoError(t, verifyPlannedNodes(c, nodes))
	assert.Equal(t, nodes[0].Name, c.Nodes[0].SSHNodes[0].Name)
}

// ------------------------------------------------------------
// 往返校验 / 结构校验
// ------------------------------------------------------------

func TestVerifyTOMLContent_InvalidTOML(t *testing.T) {
	_, err := verifyTOMLContent([]byte("[[nodes]\ngroups = \n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "往返校验失败")
}

func TestVerifyTOMLContent_EmptyGroupRejected(t *testing.T) {
	_, err := verifyTOMLContent([]byte("[[nodes]]\ngroups = \"g\"\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "没有任何 SSH 节点")
}

func TestVerifyTOMLContent_MissingHostRejected(t *testing.T) {
	_, err := verifyTOMLContent([]byte("[[nodes]]\ngroups = \"g\"\n\n[[nodes.ssh]]\nname = \"n\"\nport = 22\n"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少 host")
}

func TestVerifyPlannedNodes_MismatchDetected(t *testing.T) {
	c := &config.Configs{
		Nodes: []config.Nodes{{
			Groups:   "g",
			SSHNodes: []*config.SSHNode{{Name: "n1", Host: "other", Port: 22}},
		}},
	}

	err := verifyPlannedNodes(c, []ymlNode{{Group: "g", Name: "n1", Host: "1.1.1.1"}})
	require.Error(t, err, "字段不一致必须被发现")

	err = verifyPlannedNodes(c, []ymlNode{{Group: "g", Name: "missing", Host: "1.1.1.1"}})
	require.Error(t, err, "节点缺失必须被发现")

	require.NoError(t, verifyPlannedNodes(c, []ymlNode{{Group: "g", Name: "n1", Host: "other"}}))
}

func TestWriteYMLConfig_InvalidContent_NoWrite(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)

	err := writeYMLConfig(env.cfgPath, []byte("[[nodes]\ngroups = \n"), 0)
	require.Error(t, err)
	assert.Empty(t, env.fs.writes, "校验失败不得落盘")
}

func TestWriteYMLConfig_NodeCountMismatch_ReportsError(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)

	err := writeYMLConfig(env.cfgPath, []byte(ymlSampleFragment), 5)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "节点数")
	require.Len(t, env.fs.writes, 1, "写入已发生, 由迁移后自检发现不一致")
}

func TestBuildYMLPlan_ExistingUnparsable_AbortsWithoutWrite(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), []byte("[[nodes]\ngroups = \n"))

	_, err := buildYMLPlan([]ymlNode{{Group: "g", Name: "n1", Host: "1.1.1.1"}}, false, func(string) {})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "配置未改动")
	assert.Empty(t, env.fs.writes)
}

func TestBuildYMLPlan_EncryptedTarget_Aborts(t *testing.T) {
	encrypted := append([]byte("MSEC"), bytes.Repeat([]byte{0x02}, 64)...)
	env := newYMLTestEnv(t, tempCfgPath(t), encrypted)

	_, err := buildYMLPlan([]ymlNode{{Group: "g", Name: "n1", Host: "1.1.1.1"}}, false, func(string) {})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "已加密")
	assert.Empty(t, env.fs.writes)
}

// ============================================================
// R5a: --dry-run / 幂等 / --overwrite / 迁移后自检
// ============================================================

func TestRunYMLMigration_DryRun_NoWrite(t *testing.T) {
	existing := []byte("[[nodes]]\ngroups = \"old\"\n\n[[nodes.ssh]]\nname = \"old1\"\nhost = \"10.0.0.1\"\nport = 22\n")
	env := newYMLTestEnv(t, tempCfgPath(t), existing)
	ymlPath := writeYMLFixture(t, ymlSampleYAML)
	out := &bytes.Buffer{}

	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, dryRun: true, out: out}))

	assert.Empty(t, env.fs.writes, "--dry-run 不得落盘")
	assert.Equal(t, existing, env.fs.files[env.cfgPath], "--dry-run 不得修改配置")

	s := out.String()
	assert.Contains(t, s, "[dry-run]")
	assert.Contains(t, s, "[[nodes.ssh]]", "应打印将写入的 TOML 片段")
	assert.Contains(t, s, `name = "web1"`)
	assert.Contains(t, s, "--- 现有配置")
	assert.Contains(t, s, "+++ 迁移后配置")
	assert.Contains(t, s, "未落盘")
}

func TestRunYMLMigration_Idempotent_SecondRunSkips(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)
	ymlPath := writeYMLFixture(t, ymlSampleYAML)

	out1 := &bytes.Buffer{}
	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, out: out1}))
	require.Len(t, env.fs.writes, 1)

	afterFirst := append([]byte(nil), env.fs.files[env.cfgPath]...)
	c1, err := verifyTOMLContent(afterFirst)
	require.NoError(t, err)
	require.Equal(t, 1, countYMLNodes(c1))

	out2 := &bytes.Buffer{}
	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, out: out2}))

	assert.Len(t, env.fs.writes, 1, "重复执行不得再次写入")
	assert.Equal(t, afterFirst, env.fs.files[env.cfgPath], "重复执行不得重复追加节点")
	assert.Contains(t, out2.String(), "没有需要迁移的新节点")
	assert.Contains(t, env.warn.String(), "已跳过")
}

func TestRunYMLMigration_Overwrite_ReplacesOnlyTargetNode(t *testing.T) {
	existing := []byte(`[[nodes]]
groups = "prod"

[[nodes.ssh]]
name = "web1"
host = "old.example.com"
user = "root"
port = 22

[[nodes.ssh]]
name = "web2"
host = "keep.example.com"
user = "root"
port = 22
`)
	env := newYMLTestEnv(t, tempCfgPath(t), existing)
	ymlPath := writeYMLFixture(t, `- name: prod
  children:
  - { name: web1, host: new.example.com, port: 2222 }
`)
	out := &bytes.Buffer{}

	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, overwrite: true, out: out}))

	require.Len(t, env.fs.writes, 1)
	final := env.fs.files[env.cfgPath]

	c, err := verifyTOMLContent(final)
	require.NoError(t, err)
	assert.Equal(t, 2, countYMLNodes(c), "覆盖不得产生重复节点")

	var web1, web2 *config.SSHNode
	for _, g := range c.Nodes {
		for _, n := range g.SSHNodes {
			switch n.Name {
			case "web1":
				web1 = n
			case "web2":
				web2 = n
			}
		}
	}
	require.NotNil(t, web1)
	require.NotNil(t, web2)
	assert.Equal(t, "new.example.com", web1.Host)
	assert.Equal(t, 2222, web1.Port)
	assert.Equal(t, "keep.example.com", web2.Host, "其他节点必须保持不变")
	assert.Equal(t, "root", web2.User)

	assert.NotContains(t, string(final), "old.example.com")
	assert.Contains(t, out.String(), "覆盖 1 个")
}

func TestRunYMLMigration_Overwrite_PrunesEmptyGroup(t *testing.T) {
	existing := []byte("[[nodes]]\ngroups = \"solo\"\n\n[[nodes.ssh]]\nname = \"only\"\nhost = \"old\"\nport = 22\n")
	env := newYMLTestEnv(t, tempCfgPath(t), existing)
	ymlPath := writeYMLFixture(t, `- name: solo
  children:
  - { name: only, host: new }
`)

	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, overwrite: true, out: &bytes.Buffer{}}))

	final := env.fs.files[env.cfgPath]
	c, err := verifyTOMLContent(final)
	require.NoError(t, err, "空组会让结构校验失败, 必须被清理")
	assert.Equal(t, 1, countYMLNodes(c))
	assert.Equal(t, 1, strings.Count(string(final), "[[nodes]]"), "覆盖后变空的 [[nodes]] 块应被移除")
	assert.Contains(t, env.warn.String(), "空组")
}

func TestRunYMLMigration_Overwrite_InlineArrayGroup_Errors(t *testing.T) {
	existing := []byte("[[nodes]]\ngroups = \"prod\"\nssh = [{ name = \"web1\", host = \"old\", port = 22 }]\n")
	env := newYMLTestEnv(t, tempCfgPath(t), existing)
	ymlPath := writeYMLFixture(t, `- name: prod
  children:
  - { name: web1, host: new }
`)

	err := runYMLMigration(ymlRunOptions{file: ymlPath, overwrite: true, out: &bytes.Buffer{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "内联数组")
	assert.Empty(t, env.fs.writes, "无法安全覆盖时不得落盘")
}

func TestRunYMLMigration_SuccessMessage_NoRestartService(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)
	ymlPath := writeYMLFixture(t, ymlSampleYAML)
	out := &bytes.Buffer{}

	require.NoError(t, runYMLMigration(ymlRunOptions{file: ymlPath, out: out}))
	require.Len(t, env.fs.writes, 1)

	s := strings.ReplaceAll(out.String(), env.cfgPath, "<cfg>")
	assert.Contains(t, s, "迁移完成")
	assert.Contains(t, s, "mysshw list")
	assert.NotContains(t, strings.ToLower(s), "restart", "mysshw 是命令行工具, 不存在需要重启的服务")
	assert.NotContains(t, strings.ToLower(s), "service")
}

func TestRunYMLMigration_MissingYAMLFile_Errors(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)

	err := runYMLMigration(ymlRunOptions{
		file: filepath.Join(t.TempDir(), "does-not-exist.yml"),
		out:  &bytes.Buffer{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read YAML file")
	assert.Empty(t, env.fs.writes)
}

func TestRunYMLMigration_NoNodes_Errors(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)
	ymlPath := writeYMLFixture(t, "- name: empty\n")

	err := runYMLMigration(ymlRunOptions{file: ymlPath, out: &bytes.Buffer{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未在 YAML 文件中解析到可迁移的节点")
	assert.Empty(t, env.fs.writes)
}

func TestRunYMLMigration_SelfCheckFailure_ReportsError(t *testing.T) {
	env := newYMLTestEnv(t, tempCfgPath(t), nil)
	env.fs.corruptOnWrite = true
	ymlPath := writeYMLFixture(t, ymlSampleYAML)

	err := runYMLMigration(ymlRunOptions{file: ymlPath, out: &bytes.Buffer{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "自检")
}

// ============================================================
// 文本工具
// ============================================================

func TestParseTOMLStringValue(t *testing.T) {
	v, ok := parseTOMLStringValue(`"prod"`)
	assert.True(t, ok)
	assert.Equal(t, "prod", v)

	v, ok = parseTOMLStringValue(`'prod'`)
	assert.True(t, ok)
	assert.Equal(t, "prod", v)

	v, ok = parseTOMLStringValue(`"a\"b"`)
	assert.True(t, ok)
	assert.Equal(t, `a"b`, v)

	_, ok = parseTOMLStringValue("22")
	assert.False(t, ok)

	_, ok = parseTOMLStringValue(`"unterminated`)
	assert.False(t, ok)
}

func TestScanTOMLLayout(t *testing.T) {
	lines := strings.Split(`[[nodes]]
groups = "prod"

[[nodes.ssh]]
name = "web1"
host = "1.1.1.1"

[[nodes.ssh]]
name = "web2"
host = "1.1.1.2"

[sync]
type = "webdav"
`, "\n")

	groups, nodes := scanTOMLLayout(lines)
	require.Len(t, groups, 1)
	assert.Equal(t, "prod", groups[0].groups)
	require.Len(t, nodes, 2)
	assert.Equal(t, "web1", nodes[0].name)
	assert.Equal(t, "web2", nodes[1].name)
	assert.Equal(t, "prod", nodes[0].group)
}

func TestRemoveLineRanges(t *testing.T) {
	lines := []string{"a", "b", "c", "d"}

	assert.Equal(t, []string{"a", "d"}, removeLineRanges(lines, [][2]int{{1, 3}}))
	assert.Equal(t, []string{"a", "b"}, removeLineRanges(lines, [][2]int{{2, 99}}), "越界应安全截断")
	assert.Equal(t, lines, removeLineRanges(lines, nil))
}

func TestJoinTOMLContent(t *testing.T) {
	assert.Equal(t, []byte("x"), joinTOMLContent(nil, []byte("x")))
	assert.Equal(t, "a\n\nb", string(joinTOMLContent([]byte("a"), []byte("b"))))
	assert.Equal(t, "a\n\nb", string(joinTOMLContent([]byte("a\n"), []byte("b"))))
}

func TestSimpleLineDiff(t *testing.T) {
	d := simpleLineDiff("a\nb\n", "a\nc\n")

	assert.Contains(t, d, "--- 现有配置")
	assert.Contains(t, d, "+++ 迁移后配置")
	assert.Contains(t, d, "  a")
	assert.Contains(t, d, "- b")
	assert.Contains(t, d, "+ c")
}

func TestTomlQuote(t *testing.T) {
	assert.Equal(t, `"plain"`, tomlQuote("plain"))
	assert.Equal(t, `"a\"b"`, tomlQuote(`a"b`))
	assert.Equal(t, `"a\\b"`, tomlQuote(`a\b`))
	assert.Equal(t, `"it's"`, tomlQuote("it's"), "单引号在双引号字面量内无需转义")
}
