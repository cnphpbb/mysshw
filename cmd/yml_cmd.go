package cmd

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"mysshw/config"

	pelletiertoml "github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// Config file example (sshw 的 .sshw.yml):
/*
# server group 1
- name: server group 1
  children:
  - { name: server 1, user: root, host: 192.168.1.2 }
  - { name: server 2, user: root, host: 192.168.1.3 }
# server group 2
- name: server group 2
  children:
  - { name: server 1, user: root, host: 192.168.2.2 }
  - { name: dev server fully configured, user: appuser, host: 192.168.8.35, port: 22, password: 123456 }
  - { name: dev server with key path, user: appuser, host: 192.168.8.35, port: 22, keypath: /root/.ssh/id_rsa }
  - { name: dev server with passphrase key, user: appuser, host: 192.168.8.35, port: 22, keypath: /root/.ssh/id_rsa, passphrase: abcdefghijklmn }
  - { name: dev server without port, user: appuser, host: 192.168.8.35 }
  - { name: dev server via bastion, user: appuser, host: 192.168.8.36, jump: bastion }
# 嵌套组 (sshw 支持, mysshw 展平为 groups = "外层/内层")
- name: outer
  children:
  - name: inner
    children:
    - { name: server 3, user: root, host: 192.168.9.9 }
*/

// ============================================================
// yml 命令 — sshw YAML → mysshw TOML 迁移
//
// P0 修复 (docs/sshw-migration-analysis.md §4):
//   R1  写入目标修正: 使用 config.CFG_PATH (不再 GetCfgPath("") → 当前工作目录)
//   R2  迁移器补齐: jump→proxy / 嵌套 children 展平 / 不支持字段与未知 key 逐条 warn /
//       port 字符串兼容 / 值与组名用 strconv.Quote 写 TOML 基本字符串 / 写入前往返校验
//   R5a --dry-run (只打印 TOML + diff, 不落盘不备份) / 同名节点幂等 (--overwrite 覆盖) /
//       迁移后配置解析自检
// ============================================================

var (
	ymlFilePath  string
	ymlDryRun    bool
	ymlOverwrite bool
)

// ymlWarnWriter 迁移告警输出通道 (默认 stderr, 不影响退出码)
var ymlWarnWriter io.Writer = os.Stderr

// 读/写通道做成变量, 便于单元测试注入 (默认走真实文件与 config.WriteTomlWithBackup)
var (
	ymlReadConfigFile = os.ReadFile
	ymlWriteConfig    = config.WriteTomlWithBackup
)

// ymlWarnf 打印一条迁移告警
func ymlWarnf(format string, a ...any) {
	if ymlWarnWriter == nil {
		return
	}
	fmt.Fprintf(ymlWarnWriter, "mysshw:: warning: "+format+"\n", a...)
}

// YMLCmd provides functionality to migrate from old SSHW YAML config to new mysshw TOML config
var YMLCmd = &cobra.Command{
	Use:   "yml",
	Short: "Migrate from sshw YAML config to mysshw TOML config file",
	Long: `Parse and migrate content from the .sshw.yml file of the original sshw project to the .toml config file of the mysshw project.

Example usage:
  mysshw yml -f ~/.sshw.yml
  mysshw yml -f ~/.sshw.yml --dry-run
  mysshw yml -f ~/.sshw.yml --overwrite

This command will read the specified YAML config file, convert it to TOML format, and merge it into the
current mysshw config file (config.CFG_PATH, i.e. --cfg or ~/.mysshw.toml).

Field mapping:
  jump            → proxy
  children (嵌套)  → 展平为 groups = "外层/内层"
  agentpath / callback-shells / 未知 key → 逐条 warn, 不静默丢弃
  port            → 数字或字符串 ("22") 均兼容

Safety:
  - 写入前用现有解析器做往返校验, 校验失败不落盘
  - 同名节点 (组路径 + 节点名) 默认跳过, --overwrite 才覆盖
  - --dry-run 只打印将写入的 TOML 与 diff, 不落盘、不产生备份
  - 写入走原子写 + 自动备份, 迁移后自动做一次配置解析自检`,

	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			ymlFilePath = args[0]
		}
		return nil
	},

	PreRunE: func(cmd *cobra.Command, args []string) error {
		// Check if ymlFilePath is set
		if ymlFilePath == "" {
			return fmt.Errorf("mysshw:: YAML file path is required")
		}
		return nil
	},

	RunE: func(cmd *cobra.Command, args []string) error {
		// Process config file path
		cfgPath, _ := cmd.Flags().GetString("cfg")
		if cfgPath != "" {
			config.CFG_PATH = cfgPath
		}

		return runYMLMigration(ymlRunOptions{
			file:      ymlFilePath,
			dryRun:    ymlDryRun,
			overwrite: ymlOverwrite,
			out:       cmd.OutOrStdout(),
		})
	},
}

func init() {
	// Configure command line parameters
	f := YMLCmd.Flags()
	f.StringVarP(&ymlFilePath, "file", "f", "", "Path to sshw project's YAML config file")
	f.BoolVar(&ymlDryRun, "dry-run", false, "只打印将写入的 TOML 与 diff, 不落盘、不产生备份")
	f.BoolVar(&ymlOverwrite, "overwrite", false, "覆盖已存在的同名节点 (默认跳过)")
	YMLCmd.MarkFlagRequired("file") // Mark file path parameter as required
}

// ============================================================
// 数据结构
// ============================================================

// ymlNode 迁移中间表示: 展平后的组路径 + 节点字段
type ymlNode struct {
	Group      string // 展平后的组路径, 如 "outer/inner"
	Name       string
	Alias      string
	Host       string
	User       string
	Port       int
	Password   string
	KeyPath    string
	Passphrase string
	Proxy      string // sshw 的 jump 映射而来
}

// ymlRunOptions 迁移运行参数
type ymlRunOptions struct {
	file      string
	dryRun    bool
	overwrite bool
	out       io.Writer
}

// ymlPlan 迁移计划 (写入前就已完整校验)
type ymlPlan struct {
	cfgPath     string
	existing    []byte
	final       []byte // 迁移后的完整配置内容
	fragment    string // 即将写入的 TOML 片段 (新增 + 覆盖的节点块)
	appended    []ymlNode
	overwritten []ymlNode
	skipped     []ymlNode
	hasCuts     bool // 是否对现有配置做过文本删除 (--overwrite)
	cutNodes    int
	wantNodes   int
	changed     bool
}

// sshw 中 mysshw 不支持的字段 (逐条 warn, 不静默丢弃)
var ymlUnsupportedKeys = map[string]string{
	"agentpath":       "mysshw 不支持 agentpath (SSH Agent socket 路径)",
	"callback-shells": "mysshw 不支持 callback-shells (登录后回调脚本)",
}

// ============================================================
// YAML 解析 (保留顺序 + 未知 key 检测)
// ============================================================

// parseYMLNodes 解析 sshw YAML, 返回展平后的节点列表
// warn 用于逐条上报: 不支持字段 / 未知 key / 嵌套组展平 / 非法端口等
func parseYMLNodes(data []byte, warn func(string)) ([]ymlNode, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("mysshw:: YAML parsing error: %v", err)
	}
	if len(doc.Content) == 0 {
		return nil, nil // 空文件
	}
	root := doc.Content[0]
	if root.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("mysshw:: YAML 顶层应为分组列表 (sequence), 实际为 %s", yamlKindName(root.Kind))
	}

	var out []ymlNode
	for i, item := range root.Content {
		if item.Kind != yaml.MappingNode {
			warn(fmt.Sprintf("顶层第 %d 个元素不是映射, 已跳过", i+1))
			continue
		}
		// 顶层直接是节点 (含 host 且无 children): 没有所属分组, 归入 Default
		if !ymlMappingHasChildren(item) && ymlMappingHasKey(item, "host") {
			warn(fmt.Sprintf("顶层第 %d 个元素是节点而非分组, 归入 groups = %q", i+1, "Default"))
			if n, ok := parseYMLServer(item, "Default", warn); ok {
				out = append(out, n)
			}
			continue
		}
		out = append(out, walkYMLGroup(item, "", warn)...)
	}
	return out, nil
}

// walkYMLGroup 遍历一个分组 (支持 children 嵌套组), 返回展平后的节点
func walkYMLGroup(node *yaml.Node, parentPath string, warn func(string)) []ymlNode {
	var name string
	var children *yaml.Node
	hasHost := false

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		val := node.Content[i+1]
		switch key {
		case "name":
			if s, ok := ymlScalarString(val); ok {
				name = s
			} else {
				warn("分组字段 name 不是标量, 已忽略")
			}
		case "children":
			children = val
		case "host":
			hasHost = true
		default:
			if msg, ok := ymlUnsupportedKeys[key]; ok {
				warn(fmt.Sprintf("分组 %q: %s, 已忽略 (值: %s)", ymlGroupLabel(name, parentPath), msg, ymlValuePreview(val)))
			} else {
				warn(fmt.Sprintf("分组 %q: 未知字段 %q, mysshw 不支持, 已忽略", ymlGroupLabel(name, parentPath), key))
			}
		}
	}

	groupPath := name
	if parentPath != "" {
		if name == "" {
			groupPath = parentPath
		} else {
			groupPath = parentPath + "/" + name
			warn(fmt.Sprintf("嵌套组 %q 已展平为 groups = %q (mysshw 不支持嵌套组)", groupPath, groupPath))
		}
	} else if groupPath == "" {
		groupPath = "Default"
		warn("分组缺少 name, 使用 groups = \"Default\"")
	}

	// 没有 children: 若看起来是节点 (含 host), 按节点处理; 否则告警跳过
	if children == nil {
		if hasHost {
			n, ok := parseYMLServer(node, groupPath, warn)
			if ok {
				return []ymlNode{n}
			}
			return nil
		}
		warn(fmt.Sprintf("分组 %q 没有 children, 已跳过", groupPath))
		return nil
	}
	if children.Kind != yaml.SequenceNode {
		warn(fmt.Sprintf("分组 %q 的 children 不是列表, 已跳过", groupPath))
		return nil
	}

	var out []ymlNode
	for _, child := range children.Content {
		if child.Kind != yaml.MappingNode {
			warn(fmt.Sprintf("分组 %q 中存在非映射元素, 已跳过", groupPath))
			continue
		}
		if ymlMappingHasChildren(child) {
			out = append(out, walkYMLGroup(child, groupPath, warn)...)
			continue
		}
		if n, ok := parseYMLServer(child, groupPath, warn); ok {
			out = append(out, n)
		}
	}
	return out
}

// ymlMappingHasChildren 判断一个 children 元素是否是嵌套组
func ymlMappingHasChildren(node *yaml.Node) bool {
	return ymlMappingHasKey(node, "children")
}

// ymlMappingHasKey 判断映射节点是否含指定 key
func ymlMappingHasKey(node *yaml.Node, key string) bool {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return true
		}
	}
	return false
}

// parseYMLServer 解析一个节点; 缺少 name/host 或端口非法时 warn 并跳过 (返回 false)
func parseYMLServer(node *yaml.Node, group string, warn func(string)) (ymlNode, bool) {
	out := ymlNode{Group: group}
	label := func() string {
		if out.Name != "" {
			return fmt.Sprintf("组 %q 节点 %q", group, out.Name)
		}
		return fmt.Sprintf("组 %q 的节点", group)
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		val := node.Content[i+1]
		switch key {
		case "name", "alias", "host", "user", "password", "keypath", "passphrase":
			s, ok := ymlScalarString(val)
			if !ok {
				warn(fmt.Sprintf("%s: 字段 %s 不是标量, 已忽略", label(), key))
				continue
			}
			switch key {
			case "name":
				out.Name = s
			case "alias":
				out.Alias = s
			case "host":
				out.Host = s
			case "user":
				out.User = s
			case "password":
				out.Password = s
			case "keypath":
				out.KeyPath = s
			case "passphrase":
				out.Passphrase = s
			}
		case "port":
			p, ok := parseYMLPort(val)
			if !ok {
				warn(fmt.Sprintf("%s: port 值 %s 无法解析为整数, 使用默认 22", label(), ymlValuePreview(val)))
				continue
			}
			out.Port = p
		case "jump":
			s, ok := ymlScalarString(val)
			if !ok || strings.TrimSpace(s) == "" {
				warn(fmt.Sprintf("%s: jump 不是非空标量, 已忽略", label()))
				continue
			}
			out.Proxy = s // sshw jump → mysshw proxy
		default:
			if msg, ok := ymlUnsupportedKeys[key]; ok {
				warn(fmt.Sprintf("%s: %s, 已忽略 (值: %s)", label(), msg, ymlValuePreview(val)))
			} else {
				warn(fmt.Sprintf("%s: 未知字段 %q, mysshw 不支持, 已忽略", label(), key))
			}
		}
	}

	if out.Name == "" {
		warn(fmt.Sprintf("组 %q 中存在缺少 name 的节点, 已跳过", group))
		return out, false
	}
	if out.Host == "" {
		warn(fmt.Sprintf("%s: 缺少 host, 已跳过", label()))
		return out, false
	}
	if out.Port < 0 || out.Port > 65535 {
		warn(fmt.Sprintf("%s: port %d 超出 1-65535, 已跳过该节点", label(), out.Port))
		return out, false
	}
	return out, true
}

// ymlScalarString 取标量节点的字符串值
func ymlScalarString(n *yaml.Node) (string, bool) {
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	if n.Tag == "!!null" {
		return "", true
	}
	return n.Value, true
}

// parseYMLPort 兼容 port 为整数或字符串 (如 "22")
func parseYMLPort(n *yaml.Node) (int, bool) {
	if n == nil || n.Kind != yaml.ScalarNode {
		return 0, false
	}
	if n.Tag == "!!null" {
		return 0, true
	}
	s := strings.TrimSpace(n.Value)
	if s == "" {
		return 0, true
	}
	if v, err := strconv.Atoi(s); err == nil {
		return v, true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f == float64(int(f)) {
		return int(f), true
	}
	return 0, false
}

// ymlValuePreview 生成用于告警的值预览 (单行 + 截断)
func ymlValuePreview(n *yaml.Node) string {
	if n == nil {
		return "<nil>"
	}
	s := n.Value
	if s == "" {
		s = n.Tag
	}
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if len([]rune(s)) > 40 {
		s = string([]rune(s)[:40]) + "..."
	}
	return strconv.Quote(s)
}

func ymlGroupLabel(name, parentPath string) string {
	if parentPath != "" && name != "" {
		return parentPath + "/" + name
	}
	if name != "" {
		return name
	}
	if parentPath != "" {
		return parentPath
	}
	return "<未命名>"
}

func yamlKindName(k yaml.Kind) string {
	switch k {
	case yaml.DocumentNode:
		return "document"
	case yaml.SequenceNode:
		return "sequence"
	case yaml.MappingNode:
		return "mapping"
	case yaml.ScalarNode:
		return "scalar"
	case yaml.AliasNode:
		return "alias"
	}
	return "unknown"
}

// ============================================================
// TOML 渲染
// ============================================================

// tomlQuote 把任意字符串写成 TOML 基本字符串 (双引号 + 转义)
// 用 strconv.Quote 而非手工转义: 单引号无需转义 (双引号字面量内合法),
// 反斜杠只转义一次, 双引号正确转义; 非法结果由写入前的往返校验拦截
func tomlQuote(s string) string {
	return strconv.Quote(s)
}

// convertYAMLToTOML 把展平后的节点渲染为 TOML 片段 (按组聚合, 保持首次出现顺序)
func convertYAMLToTOML(nodes []ymlNode) string {
	var order []string
	byGroup := make(map[string][]ymlNode)
	for _, n := range nodes {
		if _, ok := byGroup[n.Group]; !ok {
			order = append(order, n.Group)
		}
		byGroup[n.Group] = append(byGroup[n.Group], n)
	}

	var b strings.Builder
	for _, g := range order {
		// 组注释 (去掉换行, 避免破坏注释行)
		b.WriteString("# " + sanitizeTOMLComment(g) + "\n")
		b.WriteString("[[nodes]]\n")
		b.WriteString("groups = " + tomlQuote(g) + "\n\n")
		for _, n := range byGroup[g] {
			b.WriteString("[[nodes.ssh]]\n")
			b.WriteString("name = " + tomlQuote(n.Name) + "\n")
			if n.Alias != "" {
				b.WriteString("alias = " + tomlQuote(n.Alias) + "\n")
			}
			b.WriteString("host = " + tomlQuote(n.Host) + "\n")
			if n.User != "" {
				b.WriteString("user = " + tomlQuote(n.User) + "\n")
			}
			port := n.Port
			if port <= 0 {
				port = 22 // 默认端口
			}
			b.WriteString(fmt.Sprintf("port = %d\n", port))
			if n.Password != "" {
				b.WriteString("password = " + tomlQuote(n.Password) + "\n")
			}
			if n.KeyPath != "" {
				b.WriteString("keypath = " + tomlQuote(n.KeyPath) + "\n")
			}
			if n.Passphrase != "" {
				b.WriteString("passphrase = " + tomlQuote(n.Passphrase) + "\n")
			}
			if n.Proxy != "" {
				b.WriteString("proxy = " + tomlQuote(n.Proxy) + "\n")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// sanitizeTOMLComment 让组名可以安全地放进 # 注释
func sanitizeTOMLComment(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// ============================================================
// 现有配置扫描 (用于幂等判定与 --overwrite 文本删除)
// ============================================================

var (
	reYMLNodesHeader    = regexp.MustCompile(`^\s*\[\[nodes\]\]\s*(#.*)?$`)
	reYMLNodesSSHHeader = regexp.MustCompile(`^\s*\[\[nodes\.ssh\]\]\s*(#.*)?$`)
	reYMLTableHeader    = regexp.MustCompile(`^\s*\[\[?\s*[A-Za-z0-9_.\-"]+\s*\]\]?\s*(#.*)?$`)
	reYMLKeyValue       = regexp.MustCompile(`^\s*([A-Za-z0-9_.\-]+)\s*=\s*(.*)$`)
)

type tomlGroupBlock struct {
	groups    string
	headerIdx int
	endIdx    int
	inlineSSH bool // 组内使用 ssh = [...] 内联数组写法
}

type tomlNodeBlock struct {
	group    string
	name     string
	startIdx int
	endIdx   int
}

// scanTOMLLayout 扫描现有 TOML 文本, 定位 [[nodes]] / [[nodes.ssh]] 块的行范围
func scanTOMLLayout(lines []string) ([]tomlGroupBlock, []tomlNodeBlock) {
	var groups []tomlGroupBlock
	var nodes []tomlNodeBlock
	cur := -1     // 当前组下标
	nodeEnd := -1 // 最近一个节点块的结束行

	for i, line := range lines {
		switch {
		case reYMLNodesHeader.MatchString(line):
			if cur >= 0 && groups[cur].endIdx > i {
				groups[cur].endIdx = i
			}
			groups = append(groups, tomlGroupBlock{headerIdx: i, endIdx: len(lines)})
			cur = len(groups) - 1
			nodeEnd = -1
		case reYMLNodesSSHHeader.MatchString(line):
			end := nextTOMLTableHeader(lines, i+1)
			groupName := ""
			if cur >= 0 {
				groupName = groups[cur].groups
			}
			name, _ := findTOMLStringKey(lines[i+1:end], "name")
			nodes = append(nodes, tomlNodeBlock{group: groupName, name: name, startIdx: i, endIdx: end})
			nodeEnd = end
		case reYMLTableHeader.MatchString(line):
			// 其他表头 ([sync] 等) → 结束当前组
			if cur >= 0 && groups[cur].endIdx > i {
				groups[cur].endIdx = i
			}
			cur = -1
			nodeEnd = -1
		default:
			if cur >= 0 && i >= nodeEnd {
				if k, v, ok := parseTOMLKeyValue(line); ok {
					switch k {
					case "groups":
						if groups[cur].groups == "" {
							if s, ok := parseTOMLStringValue(v); ok {
								groups[cur].groups = s
							}
						}
					case "ssh":
						if strings.HasPrefix(strings.TrimSpace(v), "[") {
							groups[cur].inlineSSH = true
						}
					}
				}
			}
		}
	}
	return groups, nodes
}

// nextTOMLTableHeader 返回 from 之后第一个表头行下标, 没有则 len(lines)
func nextTOMLTableHeader(lines []string, from int) int {
	for i := from; i < len(lines); i++ {
		if reYMLTableHeader.MatchString(lines[i]) {
			return i
		}
	}
	return len(lines)
}

func parseTOMLKeyValue(line string) (key, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false
	}
	m := reYMLKeyValue.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// parseTOMLStringValue 解析单行 TOML 字符串值 (双引号 / 单引号), 非字符串返回 false
func parseTOMLStringValue(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	switch s[0] {
	case '"':
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				continue
			}
			if s[i] == '"' {
				v, err := strconv.Unquote(s[:i+1])
				if err != nil {
					return "", false
				}
				return v, true
			}
		}
		return "", false
	case '\'':
		if idx := strings.IndexByte(s[1:], '\''); idx >= 0 {
			return s[1 : 1+idx], true
		}
		return "", false
	}
	return "", false
}

func findTOMLStringKey(lines []string, key string) (string, bool) {
	for _, line := range lines {
		if k, v, ok := parseTOMLKeyValue(line); ok && k == key {
			if s, ok := parseTOMLStringValue(v); ok {
				return s, true
			}
		}
	}
	return "", false
}

// removeLineRanges 删除若干 [start, end) 行区间 (自动合并重叠)
func removeLineRanges(lines []string, ranges [][2]int) []string {
	if len(ranges) == 0 {
		return lines
	}
	drop := make([]bool, len(lines))
	for _, r := range ranges {
		start, end := r[0], r[1]
		if start < 0 {
			start = 0
		}
		if end > len(lines) {
			end = len(lines)
		}
		for i := start; i < end; i++ {
			drop[i] = true
		}
	}
	out := make([]string, 0, len(lines))
	for i, l := range lines {
		if !drop[i] {
			out = append(out, l)
		}
	}
	return out
}

// pruneEmptyGroups 删除覆盖后不再有节点的 [[nodes]] 组块 (空组会让 mysshw 启动失败)
func pruneEmptyGroups(lines []string, warn func(string)) []string {
	groups, nodes := scanTOMLLayout(lines)
	var ranges [][2]int
	for _, g := range groups {
		hasNode := false
		for _, nb := range nodes {
			if nb.startIdx >= g.headerIdx && nb.startIdx < g.endIdx {
				hasNode = true
				break
			}
		}
		if !hasNode && !g.inlineSSH {
			ranges = append(ranges, [2]int{g.headerIdx, g.endIdx})
			if warn != nil {
				warn(fmt.Sprintf("组 %q 覆盖后已无节点, 已移除该空组块", g.groups))
			}
		}
	}
	return removeLineRanges(lines, ranges)
}

// ============================================================
// 往返校验 / 结构校验
// ============================================================

// verifyTOMLContent 用现有解析器 (pelletier/go-toml/v2, 与 config.ReadConfigOrEmpty 同一解析器)
// 解析内容并做结构校验; 失败即不落盘
func verifyTOMLContent(data []byte) (*config.Configs, error) {
	var c config.Configs
	if err := pelletiertoml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("TOML 往返校验失败: %v", err)
	}
	if err := checkMigratedStructure(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// checkMigratedStructure 结构校验 (与 config.ValidateConfig 的节点规则一致, 但不检查密钥文件是否存在,
// 避免迁移因本机没有对方服务器的私钥而被阻断)
func checkMigratedStructure(c *config.Configs) error {
	for i, g := range c.Nodes {
		if strings.TrimSpace(g.Groups) == "" {
			return fmt.Errorf("迁移结果校验失败: 第 %d 个 [[nodes]] 缺少 groups", i+1)
		}
		if len(g.SSHNodes) == 0 {
			return fmt.Errorf("迁移结果校验失败: 组 %q 没有任何 SSH 节点", g.Groups)
		}
		for j, n := range g.SSHNodes {
			if n == nil {
				return fmt.Errorf("迁移结果校验失败: 组 %q 第 %d 个节点为空", g.Groups, j+1)
			}
			if n.Name == "" {
				return fmt.Errorf("迁移结果校验失败: 组 %q 第 %d 个节点缺少 name", g.Groups, j+1)
			}
			if n.Host == "" {
				return fmt.Errorf("迁移结果校验失败: 节点 %q (组 %q) 缺少 host", n.Name, g.Groups)
			}
			if n.Port < 0 || n.Port > 65535 {
				return fmt.Errorf("迁移结果校验失败: 节点 %q (组 %q) port 非法: %d", n.Name, g.Groups, n.Port)
			}
		}
	}
	return nil
}

// verifyPlannedNodes 往返校验: 每个计划写入的节点都必须以相同字段出现在解析结果中
func verifyPlannedNodes(c *config.Configs, planned []ymlNode) error {
	for _, p := range planned {
		var found *config.SSHNode
		for _, g := range c.Nodes {
			if g.Groups != p.Group {
				continue
			}
			for _, n := range g.SSHNodes {
				if n != nil && n.Name == p.Name {
					found = n
					break
				}
			}
			if found != nil {
				break
			}
		}
		if found == nil {
			return fmt.Errorf("往返校验失败: 节点 %q (组 %q) 未出现在解析结果中", p.Name, p.Group)
		}
		port := p.Port
		if port <= 0 {
			port = 22
		}
		if found.Host != p.Host || found.Port != port || found.User != p.User ||
			found.Alias != p.Alias || found.Password != p.Password ||
			found.KeyPath != p.KeyPath || found.Passphrase != p.Passphrase ||
			found.Proxy != p.Proxy {
			return fmt.Errorf("往返校验失败: 节点 %q (组 %q) 字段与迁移内容不一致", p.Name, p.Group)
		}
	}
	return nil
}

func countYMLNodes(c *config.Configs) int {
	n := 0
	for _, g := range c.Nodes {
		n += len(g.SSHNodes)
	}
	return n
}

// warnIfBusinessInvalid 业务规则软校验 (不阻断迁移, 例如本机不存在对方服务器的私钥)
func warnIfBusinessInvalid(c *config.Configs, warn func(string)) {
	if warn == nil {
		return
	}
	if err := config.ValidateConfig(c); err != nil {
		warn(fmt.Sprintf("配置业务校验告警 (不阻断迁移): %v", err))
	}
}

// ============================================================
// 迁移计划
// ============================================================

// resolveYMLConfigPath 解析迁移目标配置文件路径
// R1: 必须使用 config.CFG_PATH (RunE 中由 --cfg 覆盖), 不能用空串 (空串会落到当前工作目录,
//
//	随后 WriteTomlWithBackup 会对该目录做 os.Rename → Windows 必然失败 / Unix 会改名用户当前目录)
func resolveYMLConfigPath() (string, error) {
	cfgPath := strings.TrimSpace(config.CFG_PATH)
	if cfgPath == "" {
		// 空路径仍会落到当前工作目录 (R1 的原始缺陷), 回退到默认配置路径
		cfgPath = config.CFGPATH
	}
	p, err := config.GetCfgPath(cfgPath)
	if err != nil {
		return "", fmt.Errorf("mysshw:: 解析配置路径失败: %v", err)
	}
	return p, nil
}

// readYMLConfigFile 读取现有配置; 文件不存在返回 nil, nil
func readYMLConfigFile(cfgPath string) ([]byte, error) {
	data, err := ymlReadConfigFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}

// joinTOMLContent 在现有内容后追加新片段 (保证空行分隔)
func joinTOMLContent(existing, addition []byte) []byte {
	if len(existing) == 0 {
		return addition
	}
	out := make([]byte, 0, len(existing)+len(addition)+2)
	out = append(out, existing...)
	if existing[len(existing)-1] != '\n' {
		out = append(out, '\n')
	}
	out = append(out, '\n')
	out = append(out, addition...)
	return out
}

type ymlNodeKey struct {
	group string
	name  string
}

// buildYMLPlan 计算迁移计划: 幂等判定 / --overwrite 文本删除 / 往返校验 (全部在写盘前完成)
func buildYMLPlan(nodes []ymlNode, overwrite bool, warn func(string)) (*ymlPlan, error) {
	cfgPath, err := resolveYMLConfigPath()
	if err != nil {
		return nil, err
	}
	existing, err := readYMLConfigFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("mysshw:: 读取现有配置失败: %v", err)
	}
	if config.IsEncryptedFile(existing) {
		return nil, fmt.Errorf("mysshw:: 目标配置 %s 已加密 (MSEC), 请先执行 `mysshw encrypt decrypt` 再迁移", cfgPath)
	}

	existingCfg := &config.Configs{}
	if len(strings.TrimSpace(string(existing))) > 0 {
		existingCfg, err = verifyTOMLContent(existing)
		if err != nil {
			return nil, fmt.Errorf("mysshw:: 现有配置无法解析, 已中止迁移 (配置未改动): %v", err)
		}
	}

	existingIndex := make(map[ymlNodeKey]int)
	for _, g := range existingCfg.Nodes {
		for _, n := range g.SSHNodes {
			if n != nil {
				existingIndex[ymlNodeKey{g.Groups, n.Name}]++
			}
		}
	}

	plan := &ymlPlan{cfgPath: cfgPath, existing: existing}
	seen := make(map[ymlNodeKey]bool)
	var planned []ymlNode
	for _, n := range nodes {
		key := ymlNodeKey{n.Group, n.Name}
		if seen[key] {
			warn(fmt.Sprintf("组 %q 节点 %q 在 YAML 中重复出现, 仅保留第一个", n.Group, n.Name))
			continue
		}
		seen[key] = true

		if existingIndex[key] > 0 {
			if !overwrite {
				plan.skipped = append(plan.skipped, n)
				warn(fmt.Sprintf("组 %q 节点 %q 已存在, 已跳过 (使用 --overwrite 覆盖)", n.Group, n.Name))
				continue
			}
			plan.overwritten = append(plan.overwritten, n)
			planned = append(planned, n)
			continue
		}
		plan.appended = append(plan.appended, n)
		planned = append(planned, n)
	}

	if len(planned) == 0 {
		plan.final = existing
		plan.changed = false
		return plan, nil
	}

	plan.fragment = convertYAMLToTOML(planned)
	base := existing

	// --overwrite: 从现有文本中删除被覆盖节点的 [[nodes.ssh]] 块
	if len(plan.overwritten) > 0 && len(existing) > 0 {
		lines := strings.Split(string(existing), "\n")
		groups, nodeBlocks := scanTOMLLayout(lines)
		var ranges [][2]int
		for _, n := range plan.overwritten {
			matched := 0
			for _, b := range nodeBlocks {
				if b.group == n.Group && b.name == n.Name {
					ranges = append(ranges, [2]int{b.startIdx, b.endIdx})
					matched++
				}
			}
			if matched == 0 {
				for _, g := range groups {
					if g.groups == n.Group && g.inlineSSH {
						return nil, fmt.Errorf("mysshw:: 无法覆盖组 %q 中的节点 %q: 该组使用内联数组写法 (ssh = [...]), 请手工修改 (配置未改动)", n.Group, n.Name)
					}
				}
				return nil, fmt.Errorf("mysshw:: 无法定位组 %q 中节点 %q 的 TOML 块, 已中止迁移 (配置未改动)", n.Group, n.Name)
			}
			plan.cutNodes += matched
			if matched > 1 {
				warn(fmt.Sprintf("组 %q 节点 %q 在现有配置中重复 %d 次, 已全部替换", n.Group, n.Name, matched))
			}
		}
		lines = removeLineRanges(lines, ranges)
		lines = pruneEmptyGroups(lines, warn)
		base = []byte(strings.Join(lines, "\n"))
		plan.hasCuts = true
	}

	plan.final = joinTOMLContent(base, []byte(plan.fragment))

	// 写入前往返校验: 解析 + 结构 + 计划节点字段 + 节点总数
	finalCfg, err := verifyTOMLContent(plan.final)
	if err != nil {
		return nil, fmt.Errorf("mysshw:: %v (配置未改动)", err)
	}
	if err := verifyPlannedNodes(finalCfg, planned); err != nil {
		return nil, fmt.Errorf("mysshw:: %v (配置未改动)", err)
	}
	plan.wantNodes = countYMLNodes(existingCfg) - plan.cutNodes + len(planned)
	if got := countYMLNodes(finalCfg); got != plan.wantNodes {
		return nil, fmt.Errorf("mysshw:: 往返校验失败: 节点数 %d 与预期 %d 不一致 (配置未改动)", got, plan.wantNodes)
	}
	warnIfBusinessInvalid(finalCfg, warn)

	plan.changed = true
	return plan, nil
}

// ============================================================
// 写盘 + 自检
// ============================================================

// writeYMLConfig 校验 → 原子写 (含备份) → 迁移后配置解析自检
func writeYMLConfig(cfgPath string, final []byte, wantNodes int) error {
	if _, err := verifyTOMLContent(final); err != nil {
		return fmt.Errorf("mysshw:: %v (配置未改动)", err)
	}
	if err := ymlWriteConfig(cfgPath, final); err != nil {
		return fmt.Errorf("mysshw:: %v", err)
	}
	return selfCheckYMLConfig(cfgPath, wantNodes)
}

// selfCheckYMLConfig 迁移后自检: 重新读取并解析落盘结果
func selfCheckYMLConfig(cfgPath string, wantNodes int) error {
	data, err := ymlReadConfigFile(cfgPath)
	if err != nil {
		return fmt.Errorf("mysshw:: 迁移后自检失败 (读取配置): %v", err)
	}
	c, err := verifyTOMLContent(data)
	if err != nil {
		return fmt.Errorf("mysshw:: 迁移后自检失败: %v (可用同目录下的 .bak 备份回滚)", err)
	}
	if wantNodes > 0 && countYMLNodes(c) != wantNodes {
		return fmt.Errorf("mysshw:: 迁移后自检失败: 节点数 %d 与预期 %d 不一致 (可用同目录下的 .bak 备份回滚)", countYMLNodes(c), wantNodes)
	}
	return nil
}

// appendToConfigFile 把 content 追加到 config.CFG_PATH 指向的配置文件
// v26.06.13.3+ 行为: 先读全文件 → 与新内容合并 → 往返校验 → WriteTomlWithBackup 原子覆盖 (触发自动备份)
// R1 修正: 目标路径取 config.GetCfgPath(config.CFG_PATH), 不再用空串 (空串会落到当前工作目录)
func appendToConfigFile(content string) error {
	cfgPath, err := resolveYMLConfigPath()
	if err != nil {
		return err
	}
	existing, err := readYMLConfigFile(cfgPath)
	if err != nil {
		return fmt.Errorf("mysshw:: 读取现有配置失败: %v", err)
	}
	if config.IsEncryptedFile(existing) {
		return fmt.Errorf("mysshw:: 目标配置 %s 已加密 (MSEC), 请先执行 `mysshw encrypt decrypt` 再迁移", cfgPath)
	}
	merged := joinTOMLContent(existing, []byte(content))
	return writeYMLConfig(cfgPath, merged, 0)
}

// ============================================================
// 主流程
// ============================================================

// runYMLMigration 迁移主流程 (RunE 与单元测试共用)
func runYMLMigration(opts ymlRunOptions) error {
	out := opts.out
	if out == nil {
		out = os.Stdout
	}
	warn := func(msg string) { ymlWarnf("%s", msg) }

	ymlContent, err := os.ReadFile(opts.file)
	if err != nil {
		return fmt.Errorf("mysshw:: failed to read YAML file: %v", err)
	}

	nodes, err := parseYMLNodes(ymlContent, warn)
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		return fmt.Errorf("mysshw:: 未在 YAML 文件中解析到可迁移的节点")
	}

	plan, err := buildYMLPlan(nodes, opts.overwrite, warn)
	if err != nil {
		return err
	}

	if !plan.changed {
		fmt.Fprintf(out, "mysshw:: 没有需要迁移的新节点 (跳过 %d 个已存在节点), 配置未改动: %s\n",
			len(plan.skipped), plan.cfgPath)
		return nil
	}

	if opts.dryRun {
		fmt.Fprintf(out, "mysshw:: [dry-run] 目标配置文件: %s\n", plan.cfgPath)
		fmt.Fprintf(out, "mysshw:: [dry-run] 新增 %d 个节点, 覆盖 %d 个, 跳过 %d 个\n",
			len(plan.appended), len(plan.overwritten), len(plan.skipped))
		fmt.Fprintln(out, "mysshw:: [dry-run] 将写入的 TOML 片段:")
		fmt.Fprint(out, plan.fragment)
		fmt.Fprintln(out, "mysshw:: [dry-run] 与现有配置的差异:")
		fmt.Fprint(out, simpleLineDiff(string(plan.existing), string(plan.final)))
		fmt.Fprintln(out, "mysshw:: [dry-run] 未落盘、未产生备份 (去掉 --dry-run 才会写入)")
		return nil
	}

	if plan.hasCuts {
		err = writeYMLConfig(plan.cfgPath, plan.final, plan.wantNodes)
	} else {
		err = appendToConfigFile(plan.fragment)
	}
	if err != nil {
		return fmt.Errorf("mysshw:: failed to append to config file: %v", err)
	}

	fmt.Fprintf(out, "mysshw:: 迁移完成: 新增 %d 个节点, 覆盖 %d 个, 跳过 %d 个 → %s\n",
		len(plan.appended), len(plan.overwritten), len(plan.skipped), plan.cfgPath)
	fmt.Fprintln(out, "mysshw:: 配置解析自检通过。请运行 `mysshw list` 确认节点已生效 (mysshw 是命令行工具, 无需重启服务)。")
	return nil
}

// ============================================================
// 简化行级 diff (dry-run 用)
// ============================================================

const maxYMLDiffLines = 800

// simpleLineDiff 生成简化的行级 diff (LCS), 供 --dry-run 预览
func simpleLineDiff(oldText, newText string) string {
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")

	var b strings.Builder
	b.WriteString("--- 现有配置\n")
	b.WriteString("+++ 迁移后配置\n")
	if len(oldLines) > maxYMLDiffLines || len(newLines) > maxYMLDiffLines {
		b.WriteString(fmt.Sprintf("(文件较大: %d → %d 行, 跳过逐行 diff)\n", len(oldLines), len(newLines)))
		return b.String()
	}

	n, m := len(oldLines), len(newLines)
	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	i, j := 0, 0
	for i < n && j < m {
		switch {
		case oldLines[i] == newLines[j]:
			b.WriteString("  " + oldLines[i] + "\n")
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			b.WriteString("- " + oldLines[i] + "\n")
			i++
		default:
			b.WriteString("+ " + newLines[j] + "\n")
			j++
		}
	}
	for ; i < n; i++ {
		b.WriteString("- " + oldLines[i] + "\n")
	}
	for ; j < m; j++ {
		b.WriteString("+ " + newLines[j] + "\n")
	}
	return b.String()
}
