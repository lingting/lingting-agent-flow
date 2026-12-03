package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/internal/logging"
	"github.com/lingting/agentflow/internal/sshclient"
	"github.com/lingting/agentflow/internal/storage"
)

// Connector 建立一次已认证的 SSH 连接。
//
// 生产实现由 SSHService 自己完成：主机密钥校验、私钥认证与 known_hosts 读取都在
// sshclient.Dialer 内。只有单元测试注入受控替身，使"停止容器、复核实际状态、同步远程
// 登记清单"这类本地可核验的行为可以在不连接真实主机的情况下被验证。替身只替换连接
// 建立过程，其余远程操作仍然经过同一个 sshclient.Client 与 docker.Runner，不存在
// 第二条 SSH 或 Docker 调用链。
type Connector func(ctx context.Context, host domain.ExecutionHost) (*SSHConnection, error)

// SSHOptions 是构造 SSH 服务的参数。
type SSHOptions struct {
	// KnownHostsPath 是只读 known_hosts 文件路径，为空时使用用户默认 known_hosts。
	KnownHostsPath string
	// ConnectTimeout 是 TCP 连接与认证的超时时间，零值使用默认值。
	ConnectTimeout time.Duration
	// Connector 是连接入口的测试缝隙；生产装配始终留空。
	//
	// 它有两种合法用途：单元测试注入受控替身，以及集成测试在真实连接外面包一层可控的
	// 生命周期封装（例如模拟链路中断）。无论哪种用途，连接归属仍以数据库中的执行节点为准，
	// 替身不能把连接指向另一个节点。
	Connector Connector
}

// SSHService 提供已认证的 SSH 连接、远程命令执行与文件传输能力。
//
// 认证只使用节点配置中的无口令私钥：本服务不接收、不保存、不记录任何凭据内容，
// 私钥文件只被读取。主机密钥校验的来源有两种：执行节点记录中已确认信任的指纹
// （勾选「信任该机器」或 host trust 写入）与只读 known_hosts；前者存在时它是该节点的
// 唯一判定依据。本服务不会创建或修改 known_hosts。
type SSHService struct {
	store     storage.Store
	dialer    *sshclient.Dialer
	hostKeys  *sshclient.KnownHostsStore
	logger    *logging.Logger
	connector Connector
}

// NewSSHService 构造 SSH 服务。
func NewSSHService(
	store storage.Store,
	logger *logging.Logger,
	options SSHOptions,
) (*SSHService, error) {
	if store == nil {
		return nil, fmt.Errorf("SSH 服务初始化失败: 存储不能为空")
	}
	hostKeys, err := sshclient.NewKnownHostsStore(sshclient.KnownHostsOptions{
		TrustedPaths: knownHostsSources(options.KnownHostsPath),
	})
	if err != nil {
		return nil, fmt.Errorf("SSH 服务初始化失败: %w", err)
	}
	dialer, err := sshclient.NewDialer(sshclient.DialOptions{
		HostKeys:       hostKeys,
		ConnectTimeout: options.ConnectTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("SSH 服务初始化失败: %w", err)
	}
	return &SSHService{
		store:     store,
		dialer:    dialer,
		hostKeys:  hostKeys,
		logger:    logger,
		connector: options.Connector,
	}, nil
}

// KnownHostsPaths 返回参与主机密钥校验的只读 known_hosts 文件路径。
//
// 这些文件只读，本服务从不写入。没有节点信任记录的节点依赖它判定主机密钥；已显式信任
// 的节点以节点记录为准，不需要用户再维护 known_hosts。
func (s *SSHService) KnownHostsPaths() []string {
	if s == nil || s.hostKeys == nil {
		return nil
	}
	return s.hostKeys.TrustedPaths()
}

// knownHostsSources 返回参与校验的只读 known_hosts 文件列表。
//
// 优先使用显式配置；未配置时复用用户 OpenSSH 的 known_hosts，
// 使已经信任过的主机无需在 AgentFlow 中重复确认。
func knownHostsSources(configured string) []string {
	trimmed := strings.TrimSpace(configured)
	if trimmed != "" {
		return []string{trimmed}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, ".ssh", "known_hosts"),
		filepath.Join(home, ".ssh", "known_hosts2"),
	}
}

// trustedHostKey 返回执行节点记录中已信任的主机密钥。
//
// 记录为空表示该节点没有显式信任记录，此时连接退回 known_hosts 判定。
func trustedHostKey(host domain.ExecutionHost) sshclient.TrustedHostKey {
	return sshclient.TrustedHostKey{
		Algorithm:   host.HostKeyAlgorithm,
		Fingerprint: host.HostKeyFingerprint,
	}
}

// trustedHostKeyOption 把节点信任记录转换为一次连接的主机密钥信任来源。
func trustedHostKeyOption(host domain.ExecutionHost) sshclient.DialOption {
	return sshclient.WithTrustedHostKey(host.HostKeyAlgorithm, host.HostKeyFingerprint)
}

// TestConnectionOptions 约束一次连接测试。
type TestConnectionOptions struct {
	// CheckWorkspace 表示连接成功后同时解析并检查远程工作空间。
	CheckWorkspace bool
	// CreateWorkspace 表示检查工作空间时按需创建目录。
	CreateWorkspace bool
}

// ConnectionResult 是一次 SSH 连接测试的完整结果。
type ConnectionResult struct {
	// Host 是被测试的执行节点配置。
	Host domain.ExecutionHost
	// Authenticated 表示是否完成主机密钥验证与身份认证。
	Authenticated bool
	// RemoteUser 是远程返回的登录用户名，仅认证成功后填充。
	RemoteUser string
	// Home 是远程登录用户的 Home 目录。
	Home string
	// Workspace 是远程工作空间解析结果。
	Workspace *sshclient.Workspace
	// HostKey 是服务端提供的主机密钥信息。
	HostKey sshclient.HostKeyInfo
	// HostKeyVerdict 是主机密钥校验结论。
	HostKeyVerdict sshclient.HostKeyVerdict
	// Code 是结果类别，成功时为 CodeOK。
	Code sshclient.ErrorCode
	// Detail 是可读说明，不包含凭据内容。
	Detail string
	// Duration 是本次测试耗时。
	Duration time.Duration
}

// Succeeded 判断连接测试是否完成认证。
func (r ConnectionResult) Succeeded() bool {
	return r.Authenticated && r.Code == sshclient.CodeOK
}

// TestConnection 测试完整的 SSH 身份认证连接。
//
// 该方法区分 TCP 不可达、SSH 握手失败、主机密钥不可信与认证失败四类问题，
// 并把结果类别写入节点的最近连接记录。连接失败时仍返回结果，便于调用方
// 展示指纹或失败原因。
func (s *SSHService) TestConnection(
	ctx context.Context,
	id string,
	options TestConnectionOptions,
) (ConnectionResult, error) {
	host, err := s.loadHost(ctx, id)
	if err != nil {
		return ConnectionResult{}, err
	}
	result := ConnectionResult{Host: host}
	if !host.Enabled {
		result.Code = sshclient.CodeInvalidConfig
		result.Detail = "节点已禁用，请先启用该节点"
		return result, fmt.Errorf("测试 SSH 连接失败: %s", result.Detail)
	}
	endpoint, authConfig, err := endpointFor(host)
	if err != nil {
		result.Code = sshclient.CodeInvalidConfig
		result.Detail = err.Error()
		return result, fmt.Errorf("测试 SSH 连接失败: %w", err)
	}
	dialResult, dialErr := s.dialer.Dial(ctx, endpoint, authConfig, trustedHostKeyOption(host))
	result.HostKey = dialResult.HostKey
	result.HostKeyVerdict = dialResult.HostKeyVerdict
	result.Duration = dialResult.Duration
	if dialErr != nil {
		result.Code = sshclient.ErrorCodeOf(dialErr)
		result.Detail = dialErr.Error()
		s.recordResult(ctx, host, domain.ConnectStatusFailed, result.Code.String())
		return result, fmt.Errorf("测试 SSH 连接失败: %w", dialErr)
	}
	client := dialResult.Client
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			s.debug(ctx, "关闭 SSH 连接失败", slog.String("error", closeErr.Error()))
		}
	}()
	result.Authenticated = true
	result.Code = sshclient.CodeOK
	result.Detail = "SSH 认证成功"
	if err := s.inspectSession(ctx, client, &result, options); err != nil {
		s.recordResult(ctx, host, domain.ConnectStatusSuccess, "")
		return result, err
	}
	s.recordResult(ctx, host, domain.ConnectStatusSuccess, "")
	return result, nil
}

// inspectSession 在已认证连接上收集远程用户、Home 与工作空间信息。
func (s *SSHService) inspectSession(
	ctx context.Context,
	client sshclient.Client,
	result *ConnectionResult,
	options TestConnectionOptions,
) error {
	if user, err := s.remoteUser(ctx, client); err == nil {
		result.RemoteUser = user
	}
	home, err := sshclient.ResolveHome(ctx, client, 0)
	if err != nil {
		return fmt.Errorf("SSH 认证成功，但解析远程 Home 目录失败: %w", err)
	}
	result.Home = home
	if !options.CheckWorkspace {
		return nil
	}
	workspace, err := sshclient.EnsureWorkspace(
		ctx,
		client,
		result.Host.WorkspaceRoot,
		options.CreateWorkspace,
	)
	result.Workspace = &workspace
	if err != nil {
		return fmt.Errorf("SSH 认证成功，但远程工作空间不可用: %w", err)
	}
	return nil
}

// remoteUser 通过固定命令取得远程登录用户名。
func (s *SSHService) remoteUser(ctx context.Context, client sshclient.Client) (string, error) {
	command, err := sshclient.ShellCommand("id", "-un")
	if err != nil {
		return "", err
	}
	runResult, err := client.Run(ctx, command, sshclient.RunOptions{})
	if err != nil {
		return "", err
	}
	if !runResult.Succeeded() {
		return "", fmt.Errorf("远程命令退出码 %d", runResult.ExitCode)
	}
	return strings.TrimSpace(runResult.Stdout), nil
}

// recordResult 把最近一次连接测试结果写入数据库。
//
// 写入失败只记录日志，不影响已经完成的连接测试结论。
func (s *SSHService) recordResult(
	ctx context.Context,
	host domain.ExecutionHost,
	status domain.ConnectStatus,
	errorCode string,
) {
	if err := host.RecordConnectResult(status, errorCode, time.Now()); err != nil {
		s.debug(ctx, "构造连接结果失败", slog.String("error", err.Error()))
		return
	}
	if err := s.store.UpdateExecutionHost(ctx, host); err != nil {
		s.debug(ctx, "记录连接结果失败", slog.String("error", err.Error()))
		return
	}
	s.debug(
		ctx,
		"执行节点连接结果已记录",
		slog.String("id", host.ID.String()),
		slog.String("status", status.String()),
		slog.String("error_code", host.LastConnectError),
	)
}

// HostKeyProbe 是一次主机密钥探测的结果。
type HostKeyProbe struct {
	// Host 是被探测的执行节点配置。
	Host domain.ExecutionHost
	// Info 是服务端提供的主机密钥信息。
	Info sshclient.HostKeyInfo
	// Verdict 是当前校验结论。
	Verdict sshclient.HostKeyVerdict
	// Trusted 是已信任记录中的主机密钥信息。
	Trusted []sshclient.HostKeyInfo
}

// ProbeHostKeyFor 在写库之前探测一个尚未保存的执行节点配置。
//
// 该入口供「新增节点时勾选信任该机器」使用：节点还没有记录，无法按 ID 探测，
// 因此这里直接用给定的连接目标做一次不认证的握手。它同样执行主机密钥校验：
// known_hosts 判定为吊销时返回错误，其余结论（含不一致）通过返回值交给调用方判断，
// 不存在跳过校验的分支。
func (s *SSHService) ProbeHostKeyFor(
	ctx context.Context,
	host domain.ExecutionHost,
) (sshclient.HostKeyInfo, sshclient.HostKeyVerdict, error) {
	endpoint, _, err := endpointFor(host)
	if err != nil {
		return sshclient.HostKeyInfo{}, "", fmt.Errorf("探测主机密钥失败: %w", err)
	}
	info, probeErr := s.dialer.ProbeHostKey(ctx, endpoint)
	if probeErr != nil {
		switch sshclient.ErrorCodeOf(probeErr) {
		case sshclient.CodeHostKeyUnknown,
			sshclient.CodeHostKeyMismatch,
			sshclient.CodeHostKeyRevoked:
		default:
			return info, "", fmt.Errorf("探测主机密钥失败: %w", probeErr)
		}
		if info.Fingerprint == "" {
			return info, "", fmt.Errorf("探测主机密钥失败: %w", probeErr)
		}
	}
	check, checkErr := sshclient.CheckHostKey(
		s.hostKeys,
		sshclient.TrustedHostKey{},
		endpoint.Host,
		endpoint.Port,
		info.PublicKey(),
	)
	if checkErr != nil {
		return info, check.Verdict, fmt.Errorf("探测主机密钥失败: %w", checkErr)
	}
	return info, check.Verdict, nil
}

// ProbeHostKey 探测远程主机的主机密钥与当前信任状态。
//
// 该操作只完成 SSH 握手并取得主机密钥，不执行身份认证，
// 因此不会要求任何凭据。
func (s *SSHService) ProbeHostKey(ctx context.Context, id string) (HostKeyProbe, error) {
	host, err := s.loadHost(ctx, id)
	if err != nil {
		return HostKeyProbe{}, err
	}
	endpoint, _, err := endpointFor(host)
	if err != nil {
		return HostKeyProbe{}, fmt.Errorf("探测主机密钥失败: %w", err)
	}
	// 探测本身不传信任来源：它要如实取得服务端当前提供的密钥，判定在下面按节点的
	// 信任记录与 known_hosts 统一计算。
	info, probeErr := s.dialer.ProbeHostKey(ctx, endpoint)
	// 主机密钥未知或不一致时握手会被拒绝，但此时已经取得服务端实际密钥；
	// 这正是需要向用户展示指纹并请求确认的场景，因此不能直接返回错误。
	if probeErr != nil {
		code := sshclient.ErrorCodeOf(probeErr)
		switch code {
		case sshclient.CodeHostKeyUnknown,
			sshclient.CodeHostKeyMismatch,
			sshclient.CodeHostKeyRevoked:
		default:
			return HostKeyProbe{Host: host, Info: info}, fmt.Errorf(
				"探测主机密钥失败: %w",
				probeErr,
			)
		}
		if info.Fingerprint == "" {
			return HostKeyProbe{Host: host, Info: info}, fmt.Errorf(
				"探测主机密钥失败: %w",
				probeErr,
			)
		}
	}
	// 判定按节点自己的信任记录与 known_hosts 统一计算：节点已信任的指纹优先，
	// 没有信任记录时退回 known_hosts。
	check, checkErr := sshclient.CheckHostKey(
		s.hostKeys,
		trustedHostKey(host),
		endpoint.Host,
		endpoint.Port,
		info.PublicKey(),
	)
	probe := HostKeyProbe{
		Host:    host,
		Info:    info,
		Verdict: check.Verdict,
		Trusted: check.Trusted,
	}
	if checkErr != nil {
		return probe, fmt.Errorf("探测主机密钥失败: %w", checkErr)
	}
	return probe, nil
}

// TrustHostKey 在用户确认后把已核验的主机密钥记录到执行节点。
//
// 该方法会重新探测服务端主机密钥，只有指纹与用户确认的指纹一致时才写入节点记录，
// 避免信任一个与用户核验结果不同的密钥。
//
// 已信任过的主机密钥可以覆盖：服务端密钥合法更换后，用户核验新指纹并再次确认信任即替换
// 节点记录，不需要删除重建节点。覆盖不会绕过核验——用户给出的指纹必须与服务端当前
// 提供的指纹一致；known_hosts 中被标记吊销（@revoked）的密钥仍然拒绝。
//
// 它只写数据库，不写 known_hosts：known_hosts 全程只读。
func (s *SSHService) TrustHostKey(
	ctx context.Context,
	id string,
	fingerprint string,
) (domain.ExecutionHost, error) {
	expected := strings.TrimSpace(fingerprint)
	if expected == "" {
		return domain.ExecutionHost{}, fmt.Errorf("记录主机密钥失败: 必须给出已核验的指纹")
	}
	probe, err := s.ProbeHostKey(ctx, id)
	if err != nil {
		return domain.ExecutionHost{}, err
	}
	if probe.Info.Fingerprint != expected {
		return domain.ExecutionHost{}, fmt.Errorf(
			"记录主机密钥失败: 服务端当前指纹 %s 与已核验指纹 %s 不一致，请重新核验",
			probe.Info.Fingerprint,
			expected,
		)
	}
	host := probe.Host
	if err := host.TrustHostKey(probe.Info.Algorithm, probe.Info.Fingerprint, time.Now()); err != nil {
		return domain.ExecutionHost{}, fmt.Errorf("记录主机密钥失败: %w", err)
	}
	if err := s.store.UpdateExecutionHost(ctx, host); err != nil {
		return domain.ExecutionHost{}, fmt.Errorf("记录主机密钥失败: %w", err)
	}
	s.debug(
		ctx,
		"主机密钥已记录信任",
		slog.String("id", host.ID.String()),
		slog.String("algorithm", probe.Info.Algorithm),
		slog.String("fingerprint", probe.Info.Fingerprint),
	)
	reloaded, err := s.store.GetExecutionHost(ctx, host.ID)
	if err != nil {
		return domain.ExecutionHost{}, fmt.Errorf("记录主机密钥失败: %w", err)
	}
	return *reloaded, nil
}

// SSHConnection 是一条已认证的连接及其归属的执行节点。
type SSHConnection struct {
	// Host 是连接对应的执行节点配置。
	Host domain.ExecutionHost
	// Client 是已认证连接，调用方必须在使用结束后调用 Close。
	Client sshclient.Client
	// Home 是远程登录用户的 Home 目录。
	Home string
	// HostKey 是服务端提供的主机密钥信息。
	HostKey sshclient.HostKeyInfo
}

// Close 关闭连接，重复调用返回 nil。
func (c *SSHConnection) Close() error {
	if c == nil || c.Client == nil {
		return nil
	}
	return c.Client.Close()
}

// Connect 建立经过主机密钥验证与身份认证的连接。
func (s *SSHService) Connect(
	ctx context.Context,
	id string,
) (*SSHConnection, error) {
	host, err := s.loadHost(ctx, id)
	if err != nil {
		return nil, err
	}
	if !host.Enabled {
		return nil, fmt.Errorf("连接执行节点失败: 节点 %s 已禁用", host.ID)
	}
	if s.connector != nil {
		// 连接入口由测试提供时必须返回已建立的连接与远程 Home 目录，节点归属仍以数据库
		// 记录为准，实现不能把连接指向另一个节点。
		connection, connectErr := s.connector(ctx, host)
		if connectErr != nil {
			return nil, fmt.Errorf("连接执行节点失败: %w", connectErr)
		}
		if connection == nil || connection.Client == nil {
			return nil, fmt.Errorf("连接执行节点失败: 连接替身没有返回已建立的连接")
		}
		if strings.TrimSpace(connection.Home) == "" {
			return nil, fmt.Errorf("连接执行节点失败: 连接替身没有返回远程 Home 目录")
		}
		connection.Host = host
		return connection, nil
	}
	endpoint, authConfig, err := endpointFor(host)
	if err != nil {
		return nil, fmt.Errorf("连接执行节点失败: %w", err)
	}
	dialResult, dialErr := s.dialer.Dial(ctx, endpoint, authConfig, trustedHostKeyOption(host))
	if dialErr != nil {
		s.recordResult(ctx, host, domain.ConnectStatusFailed, sshclient.ErrorCodeOf(dialErr).String())
		return nil, fmt.Errorf("连接执行节点失败: %w", dialErr)
	}
	connection := &SSHConnection{
		Host:    host,
		Client:  dialResult.Client,
		HostKey: dialResult.HostKey,
	}
	home, err := sshclient.ResolveHome(ctx, connection.Client, 0)
	if err != nil {
		_ = connection.Close()
		s.recordResult(ctx, host, domain.ConnectStatusFailed, sshclient.CodeOK.String())
		return nil, err
	}
	connection.Home = home
	s.recordResult(ctx, host, domain.ConnectStatusSuccess, "")
	return connection, nil
}

// WorkspaceResult 是远程工作空间检查结果。
type WorkspaceResult struct {
	// Host 是被检查的执行节点配置。
	Host domain.ExecutionHost
	// Workspace 是解析与检查结果。
	Workspace sshclient.Workspace
}

// EnsureWorkspace 连接执行节点并检查远程工作空间可访问性。
//
// create 为 true 时按需创建工作空间目录；目录只在解析出的工作空间路径内创建，
// 不会切换到其他系统目录。
func (s *SSHService) EnsureWorkspace(
	ctx context.Context,
	id string,
	create bool,
) (WorkspaceResult, error) {
	connection, err := s.Connect(ctx, id)
	if err != nil {
		return WorkspaceResult{}, err
	}
	defer func() {
		if closeErr := connection.Close(); closeErr != nil {
			s.debug(ctx, "关闭 SSH 连接失败", slog.String("error", closeErr.Error()))
		}
	}()
	workspace, err := sshclient.EnsureWorkspace(
		ctx,
		connection.Client,
		connection.Host.WorkspaceRoot,
		create,
	)
	result := WorkspaceResult{Host: connection.Host, Workspace: workspace}
	if err != nil {
		return result, fmt.Errorf("检查远程工作空间失败: %w", err)
	}
	return result, nil
}

// TransferOptions 约束一次文件传输。
type TransferOptions struct {
	// Overwrite 允许覆盖已存在的目标文件。
	Overwrite bool
	// CreateParent 表示自动创建目标文件的父目录。
	CreateParent bool
	// MaxDownloadBytes 限制下载允许的远程文件大小，零值表示不限制。
	MaxDownloadBytes int64
}

// UploadFile 通过 SFTP 上传本机文件到远程路径。
//
// 该能力用于后续远程环境准备与配置文件同步，不代表项目代码同步已经开始。
func (s *SSHService) UploadFile(
	ctx context.Context,
	id, localPath, remotePath string,
	options TransferOptions,
) error {
	return s.withTransfer(ctx, id, func(transfer sshclient.FileTransfer) error {
		return transfer.Upload(ctx, localPath, remotePath, sshclient.UploadOptions{
			Overwrite:    options.Overwrite,
			CreateParent: options.CreateParent,
		})
	})
}

// DownloadFile 通过 SFTP 下载远程文件到本机路径。
func (s *SSHService) DownloadFile(
	ctx context.Context,
	id, remotePath, localPath string,
	options TransferOptions,
) error {
	return s.withTransfer(ctx, id, func(transfer sshclient.FileTransfer) error {
		return transfer.Download(ctx, remotePath, localPath, sshclient.DownloadOptions{
			Overwrite:    options.Overwrite,
			CreateParent: options.CreateParent,
			MaxBytes:     options.MaxDownloadBytes,
		})
	})
}

// withTransfer 建立连接并执行一次 SFTP 操作。
func (s *SSHService) withTransfer(
	ctx context.Context,
	id string,
	run func(transfer sshclient.FileTransfer) error,
) error {
	connection, err := s.Connect(ctx, id)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := connection.Close(); closeErr != nil {
			s.debug(ctx, "关闭 SSH 连接失败", slog.String("error", closeErr.Error()))
		}
	}()
	transfer, err := connection.Client.SFTP()
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := transfer.Close(); closeErr != nil {
			s.debug(ctx, "关闭 SFTP 通道失败", slog.String("error", closeErr.Error()))
		}
	}()
	return run(transfer)
}

// Host 返回指定执行节点的配置。
//
// 该方法供命令层在连接前读取认证方式，以便按正确的方式收集凭据。
func (s *SSHService) Host(ctx context.Context, id string) (domain.ExecutionHost, error) {
	return s.loadHost(ctx, id)
}

// loadHost 读取执行节点配置。
func (s *SSHService) loadHost(ctx context.Context, id string) (domain.ExecutionHost, error) {
	host, err := s.store.GetExecutionHost(ctx, domain.ID(strings.TrimSpace(id)))
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return domain.ExecutionHost{}, fmt.Errorf("查询执行节点失败: %w", err)
		}
		return domain.ExecutionHost{}, fmt.Errorf("查询执行节点失败: %w", err)
	}
	return *host, nil
}

// endpointFor 把执行节点配置转换为连接目标与认证配置。
func endpointFor(host domain.ExecutionHost) (sshclient.Endpoint, sshclient.AuthConfig, error) {
	endpoint := sshclient.Endpoint{Host: host.Host, Port: host.Port, Username: host.Username}
	method, err := toSSHAuthMethod(host.AuthMethod)
	if err != nil {
		return endpoint, sshclient.AuthConfig{}, err
	}
	authConfig := sshclient.AuthConfig{
		Method:         method,
		PrivateKeyPath: host.PrivateKeyPath,
	}
	if err := authConfig.Validate(); err != nil {
		return endpoint, authConfig, err
	}
	return endpoint, authConfig, nil
}

// toSSHAuthMethod 把领域层的认证方式转换为 SSH 客户端的认证方式。
//
// 本版本只支持私钥认证：其他取值一律返回明确错误，而不是回落到某个默认方式。
func toSSHAuthMethod(method domain.AuthMethod) (sshclient.AuthMethod, error) {
	if method != domain.AuthMethodPrivateKey {
		return "", fmt.Errorf(
			"不支持的认证方式 %q（本版本只支持 %s）",
			method,
			domain.AuthMethodPrivateKey,
		)
	}
	return sshclient.AuthMethodPrivateKey, nil
}

// debug 输出调试日志；未配置日志器时忽略。
func (s *SSHService) debug(ctx context.Context, message string, attrs ...slog.Attr) {
	if s == nil || s.logger == nil {
		return
	}
	s.logger.Slog().LogAttrs(ctx, slog.LevelDebug, message, attrs...)
}
