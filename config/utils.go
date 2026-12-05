package config

import (
	"fmt"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strings"
)

// homeDirProvider 返回当前用户家目录 (包级变量, 便于测试 mock 失败路径)
//
// 取值方式与 ssh/hostkey.go::currentHomeDir 保持一致 (os/user.Current),
// 注意 Windows 上 os/user.Current() 不读取 HOME 环境变量。
var homeDirProvider = func() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

// ExpandHomeDir 展开路径开头的 ~ 与 $HOME 为当前用户家目录。
//
// R3: 加载期 (config.ValidateConfig) 与连接期 (ssh/client.go::expandHomeDir)
// 必须对 keypath 做同样的展开, 否则 sshw 迁移过来的
// `keypath = "~/.ssh/id_rsa"` 会在配置校验阶段直接报 "key file not found",
// 导致 mysshw 根本无法启动。
//
// 规则 (与 ssh 包现有实现保持一致):
//   - "~"              → 家目录
//   - "~/x" / "~\x"    → filepath.Join(家目录, x)  (分隔符先统一为 /)
//   - "$HOME"          → 家目录
//   - "$HOME/x"        → filepath.Join(家目录, x)
//   - "~user/x"、"$HOMEx" 等前缀后不跟路径分隔符 → 原样返回 (不展开)
//   - 其他 (绝对路径 / 相对路径 / 空串)          → 原样返回
//
// 仅在家目录无法确定 (os/user.Current 失败或返回空家目录) 时返回 error;
// 不需要展开的路径永远不返回 error。
func ExpandHomeDir(p string) (string, error) {
	prefixLen := 0
	switch {
	case strings.HasPrefix(p, "~"):
		prefixLen = 1
	case strings.HasPrefix(p, "$HOME"):
		prefixLen = len("$HOME")
	default:
		// 无 ~ / $HOME 前缀: 绝对路径、相对路径、空串都原样返回
		return p, nil
	}

	// 前缀必须独占整个路径, 或后面紧跟路径分隔符, 才做展开
	// (~username/path、$HOMEusername/path 保持原样, 与连接期行为一致)
	if len(p) > prefixLen && p[prefixLen] != '/' && p[prefixLen] != '\\' {
		return p, nil
	}

	homeDir, err := homeDirProvider()
	if err != nil {
		return "", fmt.Errorf("mysshw:: %v", err)
	}
	if strings.TrimSpace(homeDir) == "" {
		return "", fmt.Errorf("mysshw:: cannot determine home directory for path %q", p)
	}

	// 前缀独占整个路径: 直接返回家目录
	if len(p) == prefixLen {
		return homeDir, nil
	}

	// 规范化路径分隔符, 然后交给 filepath.Join 处理系统特定分隔符
	rel := strings.ReplaceAll(p[prefixLen+1:], "\\", "/")
	return filepath.Join(homeDir, rel), nil
}

// isCfgPath checks if the given path is a valid configuration path
func isCfgPath(cfgPath string) (dir, file, ext string) {
	// 兼容Windows路径格式，将反斜杠替换为正斜杠
	cfgPath = strings.ReplaceAll(cfgPath, "\\", "/")

	_cfgDir, _cfgFile := path.Split(cfgPath)
	_cfgDir = path.Clean(_cfgDir)
	_cfgExt := filepath.Ext(cfgPath)

	if cfgPath != CFGPATH {
		if strings.HasSuffix(strings.ToLower(_cfgFile), ".toml") {
			_cfgFile = _cfgFile[:(len(_cfgFile) - len(_cfgExt))]
		}
	} else {
		// 获取实际的家目录路径
		u, err := user.Current()
		if err != nil {
			_cfgDir = "$HOME"
		} else {
			_cfgDir = u.HomeDir
		}
		_cfgFile = ".mysshw"
		_cfgExt = CFG_EXT_TYPE
	}

	// 确保目录路径以斜杠结尾
	if !strings.HasSuffix(_cfgDir, "/") {
		_cfgDir += "/"
	}

	return _cfgDir, _cfgFile, _cfgExt
}

// isAllowedConfigFileName 判断配置文件名是否被接受
//
// R4: 放宽 --cfg 文件名约束 —— 允许任意 .toml 文件名 (大小写不敏感),
// 使 readme.zh.md 里的 `--cfg /path/to/custom/config.toml` 示例真正可用。
// 历史行为保持不变: 以 mysshw 结尾的无扩展名文件 (如 ~/.mysshw) 继续可用;
// 非 .toml 且不以 mysshw 结尾的名字 (如 config.yaml、foo.txt) 仍然拒绝。
func isAllowedConfigFileName(name string) bool {
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".toml") {
		return true
	}
	// 兼容历史命名: mysshw / .mysshw / mysshw.toml
	return strings.HasSuffix(lower, "mysshw")
}

// GetCfgPath 获取配置文件路径
func GetCfgPath(cfgPath string) (string, error) {
	return getConfigPath(cfgPath)
}

// getConfigPath 展开配置文件路径 (~ / $HOME / 相对路径 → 绝对路径)
// 纯函数: 不修改全局状态, 调用方需自行更新 CFG_PATH (如需)
func getConfigPath(cfgPath string) (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}

	// 兼容Windows路径格式，将反斜杠替换为正斜杠
	cfgPath = strings.ReplaceAll(cfgPath, "\\", "/")

	_cfgDir, _cfgFile := path.Split(cfgPath)

	// 处理家目录路径
	var _cfgPath string
	switch {
	case _cfgDir == "~/":
		_cfgPath = u.HomeDir
	case strings.HasPrefix(_cfgDir, "/"):
		// 绝对路径 (Unix)
		_cfgPath = _cfgDir
	case strings.Contains(_cfgDir, ":/"):
		// Windows 绝对路径 (如 D:/mydata/)
		_cfgPath = _cfgDir
	default:
		// 相对路径
		currentDir, _ := os.Getwd()
		_cfgPath = path.Join(currentDir, _cfgDir)
	}

	return path.Join(_cfgPath, _cfgFile), nil
}
