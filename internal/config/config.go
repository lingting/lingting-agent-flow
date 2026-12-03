// Package config 定义 AgentFlow 的运行配置结构与校验规则。
//
// 运行配置的唯一来源是数据库中的 app_config 表：本包只提供结构、内置默认值与校验，
// 不读取任何配置文件。配置项集合以 JSON 形式保存在表内，因此新增配置项不需要迁移。
//
// 数据主目录与数据库路径不属于配置项：它们在打开数据库之前就必须确定，由命令行参数
// （--data-dir）或环境变量（AGENTFLOW_HOME）决定，见 DataDir。
package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/logging"
)

// HTTP 服务默认监听地址与端口。
//
// 默认端口按构建类型区分：本地开发构建与前端开发服务器（26381）分开，正式发布构建再用另一个
// 端口，避免同一台机器上的开发服务与已发布服务争用同一端口。
const (
	// DefaultServerHost 是未配置监听地址时使用的回环地址。
	DefaultServerHost = "127.0.0.1"
	// DefaultServerPort 是本地开发构建（未注入正式版本号）的默认监听端口。
	DefaultServerPort = 26380
	// ReleaseServerPort 是正式发布构建的默认监听端口。
	ReleaseServerPort = 26382
	// DefaultShutdownTimeout 是未配置优雅关闭超时时使用的等待时间。
	DefaultShutdownTimeout = 10 * time.Second

	// DefaultAppName 是未配置应用名时使用的名称。
	DefaultAppName = "agentflow"
	// HomeEnv 是指定数据主目录的环境变量名：测试环境用它替换默认位置。
	HomeEnv = "AGENTFLOW_HOME"
	// DefaultHomeDirName 是未设置 AGENTFLOW_HOME 时相对用户主目录的数据主目录。
	DefaultHomeDirName = ".lingting/agentflow"
	// DefaultDatabaseFileName 是数据主目录下的数据库文件名。
	DefaultDatabaseFileName = "agentflow.db"
	// DefaultMaxConcurrentTasks 是未配置并发上限时使用的并发数。
	DefaultMaxConcurrentTasks = 3
)

// ServerPortFor 返回给定构建类型下未配置监听端口时使用的默认端口。
func ServerPortFor(isRelease bool) int {
	if isRelease {
		return ReleaseServerPort
	}
	return DefaultServerPort
}

// DataDir 返回数据主目录：数据库、Session 与后台日志都落在它下面。
//
// 优先级固定为：explicit（--data-dir）> AGENTFLOW_HOME > <用户主目录>/.lingting/agentflow。
// 相对值按当前工作目录解析为绝对路径，使同一份数据目录不受启动目录影响。
func DataDir(explicit string) (string, error) {
	if value := strings.TrimSpace(explicit); value != "" {
		absolute, err := filepath.Abs(value)
		if err != nil {
			return "", fmt.Errorf("config: 解析数据目录失败: %q: %w", value, err)
		}
		return absolute, nil
	}
	if value := strings.TrimSpace(os.Getenv(HomeEnv)); value != "" {
		absolute, err := filepath.Abs(value)
		if err != nil {
			return "", fmt.Errorf("config: 解析 %s 失败: %q: %w", HomeEnv, value, err)
		}
		return absolute, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("config: 解析用户主目录失败（可用 %s 指定数据目录）: %w", HomeEnv, err)
	}
	return filepath.Join(home, filepath.FromSlash(DefaultHomeDirName)), nil
}

// DatabasePath 返回数据主目录下的数据库文件路径。
//
// 数据库路径不是配置项：配置表本身存在于数据库内，无法再决定数据库位置。
func DatabasePath(dataDir string) string {
	return filepath.Join(dataDir, DefaultDatabaseFileName)
}

// SessionDir 返回数据主目录下的 Session 持久化根目录。
//
// Session 文件与数据库放在同一个数据目录下，避免散落在系统临时目录。
func SessionDir(dataDir string) string {
	return filepath.Join(dataDir, "sessions")
}

// Default 返回内置默认配置，使程序可以在空数据库上启动。
//
// 只填有内置默认值的字段，其余字段保持零值：监听端口、优雅关闭超时与 SSH 超时的零值都有
// 各自的默认语义，不在这里重复展开，避免第二份默认值来源。
func Default(dataDir string) *Config {
	cfg := &Config{
		DataDir: dataDir,
		App: AppConfig{
			Name:     DefaultAppName,
			LogLevel: logging.DefaultLevel,
		},
		Scheduler: SchedulerConfig{MaxConcurrentTasks: DefaultMaxConcurrentTasks},
	}
	cfg.Storage.DatabasePath = DatabasePath(dataDir)
	return cfg
}

// document 是配置表的 JSON 结构，用指针区分「未配置」与「配置为零值」。
//
// 未配置的字段由内置默认值补齐；显式写出的零值仍然按零值校验（例如并发上限必须大于 0），
// 不会被静默替换成默认值。
type document struct {
	App       *appDocument       `json:"app"`
	Server    *serverDocument    `json:"server"`
	Scheduler *schedulerDocument `json:"scheduler"`
	SSH       *sshDocument       `json:"ssh"`
}

// appDocument 是配置表中 app 段的取值。
type appDocument struct {
	Name     *string `json:"name"`
	LogLevel *string `json:"log_level"`
}

// serverDocument 是配置表中 server 段的取值。
type serverDocument struct {
	Host                   *string `json:"host"`
	Port                   *int    `json:"port"`
	ShutdownTimeoutSeconds *int    `json:"shutdown_timeout_seconds"`
}

// schedulerDocument 是配置表中 scheduler 段的取值。
type schedulerDocument struct {
	MaxConcurrentTasks *int `json:"max_concurrent_tasks"`
	MaxRetriesPerStep  *int `json:"max_retries_per_step"`
}

// sshDocument 是配置表中 ssh 段的取值。
type sshDocument struct {
	KnownHostsPath        *string `json:"known_hosts_path"`
	ConnectTimeoutSeconds *int    `json:"connect_timeout_seconds"`
}

// Load 从配置表的 JSON 原文构造生效配置。
//
// 数据目录与数据库路径由 dataDir 决定，与 JSON 内容无关；未出现的配置项使用内置默认值。
// 不认识的配置项被忽略但不会丢弃——调用方不重写已有记录，因此未知字段原样保留在数据库中。
func Load(raw []byte, dataDir string) (*Config, error) {
	cfg := Default(dataDir)
	if len(raw) == 0 {
		return nil, fmt.Errorf("config: 配置表内容为空")
	}
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("config: 解析配置表失败: %w", err)
	}
	doc.apply(cfg)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.resolvePaths()
	return cfg, nil
}

// Encode 把配置编码为配置表的 JSON 原文。
//
// 只编码写入配置表的字段：数据目录、数据库路径与运行时派生值不落库。
func Encode(cfg *Config) ([]byte, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config: 配置为空")
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("config: 编码配置失败: %w", err)
	}
	return data, nil
}

// apply 把配置表中的取值覆盖到配置上，未出现的字段保持内置默认值。
func (d document) apply(cfg *Config) {
	if d.App != nil {
		if d.App.Name != nil {
			cfg.App.Name = *d.App.Name
		}
		if d.App.LogLevel != nil {
			cfg.App.LogLevel = *d.App.LogLevel
		}
	}
	if d.Server != nil {
		if d.Server.Host != nil {
			cfg.Server.Host = *d.Server.Host
		}
		if d.Server.Port != nil {
			cfg.Server.Port = *d.Server.Port
		}
		if d.Server.ShutdownTimeoutSeconds != nil {
			cfg.Server.ShutdownTimeoutSeconds = *d.Server.ShutdownTimeoutSeconds
		}
	}
	if d.Scheduler != nil {
		if d.Scheduler.MaxConcurrentTasks != nil {
			cfg.Scheduler.MaxConcurrentTasks = *d.Scheduler.MaxConcurrentTasks
		}
		if d.Scheduler.MaxRetriesPerStep != nil {
			cfg.Scheduler.MaxRetriesPerStep = *d.Scheduler.MaxRetriesPerStep
		}
	}
	if d.SSH != nil {
		if d.SSH.KnownHostsPath != nil {
			cfg.SSH.KnownHostsPath = *d.SSH.KnownHostsPath
		}
		if d.SSH.ConnectTimeoutSeconds != nil {
			cfg.SSH.ConnectTimeoutSeconds = *d.SSH.ConnectTimeoutSeconds
		}
	}
}

// resolvePaths 把配置中的相对路径按数据主目录解析为绝对路径。
//
// 相对路径不按进程工作目录解析：这样无论从哪个目录启动服务，数据都落在同一个数据主目录下。
// 绝对路径保持原样，空值保持为空（各字段的零值语义由使用方决定）。
func (c *Config) resolvePaths() {
	c.SSH.KnownHostsPath = resolvePath(c.DataDir, c.SSH.KnownHostsPath)
}

// resolvePath 按数据主目录解析单个配置路径。
func resolvePath(dataDir, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(dataDir, value)
}

// Config 是生效的运行配置。
type Config struct {
	// DataDir 是数据主目录，由 --data-dir 或 AGENTFLOW_HOME 决定，不写入配置表。
	DataDir string `json:"-"`

	App       AppConfig       `json:"app"`
	Server    ServerConfig    `json:"server"`
	Scheduler SchedulerConfig `json:"scheduler"`
	SSH       SSHConfig       `json:"ssh"`

	// Storage 保存由数据目录派生的数据库路径，不写入配置表。
	Storage StorageConfig `json:"-"`
}

// AppConfig 描述应用自身的标识与日志设置。
type AppConfig struct {
	Name     string `json:"name"`
	LogLevel string `json:"log_level"`
}

// ServerConfig 描述本地 HTTP 服务的监听设置。
//
// 默认只监听回环地址：Web 页面与 API 同源，未实现远程访问认证前不对外开放网卡。
type ServerConfig struct {
	// Host 是监听地址，为空时使用 DefaultServerHost。
	Host string `json:"host"`
	// Port 是监听端口，必须大于 0；端口是否被占用由启动阶段判断。
	Port int `json:"port"`
	// ShutdownTimeoutSeconds 是优雅关闭的最长等待秒数，零值使用默认值。
	ShutdownTimeoutSeconds int `json:"shutdown_timeout_seconds"`
}

// StorageConfig 描述持久化位置。
//
// 它只保存由数据目录派生的数据库路径，不写入配置表，也不接受用户配置。
type StorageConfig struct {
	// DatabasePath 是数据库文件路径，固定为 <数据主目录>/agentflow.db。
	DatabasePath string
}

// SchedulerConfig 描述调度与重试上限。
type SchedulerConfig struct {
	MaxConcurrentTasks int `json:"max_concurrent_tasks"`
	MaxRetriesPerStep  int `json:"max_retries_per_step"`
}

// SSHConfig 描述 SSH 连接层的非机密配置。
//
// 这里只保存文件路径与超时，不保存任何凭据：密码与私钥口令只能在连接时
// 通过内存中的凭据提供器传入。
type SSHConfig struct {
	// KnownHostsPath 是只读 known_hosts 文件路径，相对路径按数据主目录解析。
	//
	// 为空时复用本机用户 OpenSSH 的 known_hosts；该文件只读取，不会被修改。
	KnownHostsPath string `json:"known_hosts_path"`
	// ConnectTimeoutSeconds 是 TCP 连接与 SSH 认证的超时秒数，零值使用默认值。
	ConnectTimeoutSeconds int `json:"connect_timeout_seconds"`
}

// ValidationError 汇总一份配置中的全部校验问题。
type ValidationError struct {
	// Source 是配置来源说明。
	Source string
	// Issues 是全部校验问题，每项以配置字段路径开头。
	Issues []string
}

// Error 实现 error 接口。
func (e *ValidationError) Error() string {
	var builder strings.Builder
	builder.WriteString("配置校验失败: ")
	builder.WriteString(e.Source)
	for _, issue := range e.Issues {
		builder.WriteString("\n  - ")
		builder.WriteString(issue)
	}
	return builder.String()
}

// issues 收集校验问题，使一次校验可以报告全部问题。
type issues struct {
	list []string
}

// add 记录一条校验问题。
func (i *issues) add(field, reason string) {
	i.list = append(i.list, field+": "+reason)
}

// empty 判断是否没有收集到问题。
func (i *issues) empty() bool {
	return len(i.list) == 0
}

// Validate 校验整份配置，返回汇总后的 ValidationError。
func (c *Config) Validate() error {
	var problems issues
	c.App.validate(&problems)
	c.Server.validate(&problems)
	c.Storage.validate(&problems)
	c.Scheduler.validate(&problems)
	c.SSH.validate(&problems)
	if problems.empty() {
		return nil
	}
	return &ValidationError{Source: "app_config", Issues: problems.list}
}

// validate 校验应用基础配置。
func (a AppConfig) validate(problems *issues) {
	if strings.TrimSpace(a.Name) == "" {
		problems.add("app.name", "不能为空")
	}
	if strings.TrimSpace(a.LogLevel) == "" {
		problems.add("app.log_level", "不能为空")
		return
	}
	if _, err := logging.ParseLevel(a.LogLevel); err != nil {
		problems.add("app.log_level", err.Error())
	}
}

// validate 校验 HTTP 服务监听设置。
//
// 端口 0 表示使用默认端口，因此只在负值时报告问题；监听地址只在启动阶段解析。
func (s ServerConfig) validate(problems *issues) {
	if s.Port < 0 || s.Port > 65535 {
		problems.add("server.port", "必须在 0 到 65535 之间")
	}
	if strings.ContainsAny(s.Host, " \t\r\n") {
		problems.add("server.host", "不能包含空白字符")
	}
	if s.ShutdownTimeoutSeconds < 0 {
		problems.add("server.shutdown_timeout_seconds", "不得为负数")
	}
}

// Address 返回用于监听的 host:port，未配置的字段使用默认值。
func (s ServerConfig) Address() string {
	host := strings.TrimSpace(s.Host)
	if host == "" {
		host = DefaultServerHost
	}
	port := s.Port
	if port <= 0 {
		port = DefaultServerPort
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// ShutdownTimeout 返回优雅关闭的最长等待时间，未配置时使用默认值。
func (s ServerConfig) ShutdownTimeout() time.Duration {
	if s.ShutdownTimeoutSeconds <= 0 {
		return DefaultShutdownTimeout
	}
	return time.Duration(s.ShutdownTimeoutSeconds) * time.Second
}

// validate 校验持久化路径。
func (s StorageConfig) validate(problems *issues) {
	if strings.TrimSpace(s.DatabasePath) == "" {
		problems.add("storage.database_path", "不能为空")
	}
}

// validate 校验调度上限。
func (s SchedulerConfig) validate(problems *issues) {
	if s.MaxConcurrentTasks <= 0 {
		problems.add("scheduler.max_concurrent_tasks", "必须大于 0")
	}
	if s.MaxRetriesPerStep < 0 {
		problems.add("scheduler.max_retries_per_step", "不得为负数")
	}
}

// validate 校验 SSH 连接层配置。
//
// 这里只检查路径与超时的书写形式；known_hosts 文件是否存在由连接阶段判断，
// 因此允许首次使用时尚未创建该文件。
func (s SSHConfig) validate(problems *issues) {
	if value := s.KnownHostsPath; value != "" {
		for _, char := range value {
			if char == 0 || char == '\n' || char == '\r' {
				problems.add("ssh.known_hosts_path", "不能包含控制字符")
				break
			}
		}
	}
	if s.ConnectTimeoutSeconds < 0 {
		problems.add("ssh.connect_timeout_seconds", "不得为负数")
	}
}
