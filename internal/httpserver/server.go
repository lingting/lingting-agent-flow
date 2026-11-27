// Package httpserver 组装 AgentFlow 的本地 HTTP 服务。
//
// 服务同时提供 API 与嵌入的前端静态资源，使生产环境只需要一个可执行文件；
// 监听地址、请求分发与优雅关闭都集中在这里，进程级生命周期由 internal/server 编排。
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/httpapi"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
	"github.com/lingting/agentflow/packages/sdk-go/apiroutes"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// 服务生命周期相关的时间参数。
const (
	// defaultReadHeaderTimeout 防止慢速请求头占用连接。
	defaultReadHeaderTimeout = 10 * time.Second
	// DefaultShutdownTimeout 是未配置时优雅关闭的最长等待时间。
	DefaultShutdownTimeout = 10 * time.Second
)

// Options 是构造 HTTP 服务的输入。
type Options struct {
	// Address 是监听地址，形如 127.0.0.1:26380，必填。
	Address string
	// Roles 是角色查询服务，为空时角色接口报告服务不可用。
	//
	// 角色只在首次初始化时从配置导入，接口本身只读。
	Roles *app.RoleService
	// Projects 是项目管理服务，为空时项目接口报告服务不可用。
	//
	// 项目是任务必填的关联对象，因此它不是可选能力。
	Projects *app.ProjectService
	// Overview 是概览汇总服务，为空时概览接口报告服务不可用。
	//
	// 它只依赖存储：概览汇总只读计数，不建立 SSH / Docker 会话。
	Overview *app.OverviewService
	// Health 是健康检查服务，为空时健康检查接口报告服务不可用。
	Health *app.HealthService
	// SystemInfo 返回系统信息，为空时该接口报告服务不可用。
	SystemInfo func() app.SystemInfo
	// RuntimeConfig 是服务启动时实际生效的基础运行配置快照，为空时该接口报告服务不可用。
	RuntimeConfig *app.RuntimeConfig
	// Tasks 是任务管理服务，为空时任务接口报告服务不可用。
	Tasks *app.TaskService
	// Hosts 是执行节点服务，为空时执行节点接口报告服务不可用。
	Hosts *app.ExecutionHostService
	// Environments 是环境只读查询服务，为空时环境查询接口报告服务不可用。
	//
	// 它只读取持久化的环境与版本元数据：不建立 SSH / Docker 会话，也不会触发构建。
	Environments *app.EnvironmentQueryService
	// EnvironmentWrites 是环境同步写路径，为空时相关接口报告服务不可用。
	//
	// 它依赖 SSH 与存储：初始化工作空间、写入新版本、读取远程 Dockerfile 与日志
	// 都经由 app.EnvironmentService。
	EnvironmentWrites httpapi.EnvironmentWriter
	// EnvironmentBuilds 是后台环境构建入口，为空时构建接口报告服务不可用。
	EnvironmentBuilds httpapi.EnvironmentBuilder
	// ExecutionRecords 是执行记录查询服务，为空时执行记录接口报告服务不可用。
	ExecutionRecords *app.ExecutionRecordService
	// StepExecutor 是单步骤执行协调器，为空时步骤执行接口报告服务不可用。
	StepExecutor *app.StepExecutor
	// Validation 是确定性验证引擎，为空时验证接口报告服务不可用。
	Validation *app.ValidationService
	// StepWorkflow 是开发—验证闭环协调器，为空时闭环接口报告服务不可用。
	StepWorkflow *app.StepWorkflowService
	// Workflow 是任务级工作流编排器，为空时工作流接口报告服务不可用。
	Workflow *app.TaskWorkflowService
	// CodeInitialize 是代码初始化协调器，为空时初始化接口报告服务不可用。
	CodeInitialize *app.CodeInitializeService
	// TaskLaunch 是统一任务启动服务，为空时启动接口报告服务不可用。
	TaskLaunch *app.TaskLaunchService
	// Containers 是容器服务，提供代码保存的只读核验能力，为空时核验接口报告服务不可用。
	Containers *app.ContainerService
	// CodeSaveQueries 是代码保存记录只读查询服务，为空时列表接口报告服务不可用。
	//
	// 它只依赖存储：代码保存记录列表不需要 SSH 或 Docker，因此与 Containers 分开注入。
	CodeSaveQueries *app.CodeSaveQueryService
	// ResumeEligibility 计算任务的续跑资格，为空时该接口报告服务不可用。
	ResumeEligibility *app.ResumeEligibilityService
	// History 提供事件时间线与修复周期历史的只读查询，为空时两个接口报告服务不可用。
	History *app.HistoryQueryService
	// TaskRetry 是任务显式重试服务，为空时重试接口报告服务不可用。
	TaskRetry *app.TaskRetryService
	// TaskContainers 提供任务容器的只读查询与显式处置，为空时两个接口报告服务不可用。
	TaskContainers *app.TaskContainerDisposalService
	// PlanningSessions 是规划会话服务，为空时规划会话接口报告服务不可用。
	//
	// 它只依赖存储：读取规划会话记录不需要 SSH 或 Docker。
	PlanningSessions *app.PlanningSessionService
	// PlanningRuntime 是规划运行时服务，为空时现场核验与准备/释放接口报告服务不可用。
	//
	// 核验与恢复必须访问真实远程环境：没有远程能力时不得返回"看起来核验通过"。
	PlanningRuntime *app.PlanningRuntimeService
	// PlanningAnalysis 是两阶段分析编排服务，为空时分析接口报告服务不可用。
	//
	// 它需要规划角色调用能力：没有远程能力时不得产出"看起来成功"的分析。
	PlanningAnalysis *app.PlanningAnalysisService
	// Requirement 是方案确认与正式需求查询服务，为空时相关接口报告服务不可用。
	//
	// 它只依赖存储：确认生成正式需求与任务不接触远程资源，生成后的任务保持待执行。
	Requirement *app.RequirementService
	// ProjectExecution 是项目执行协调服务，为空时项目执行与进度接口报告服务不可用。
	//
	// 它只依赖存储与既有任务取消入口：开始项目执行不接触 SSH、Docker 或 Pi。
	ProjectExecution *app.ProjectExecutionService
	// Files 是前端静态资源文件系统，为空时使用嵌入资源。
	Files fs.FS
	// RequireWebUI 为 true 时，缺少前端构建产物将导致构造失败。
	RequireWebUI bool
	// ShutdownTimeout 是优雅关闭的最长等待时间，零值使用 DefaultShutdownTimeout。
	ShutdownTimeout time.Duration
	// Report 用于输出启动信息，为空时只写日志。
	Report func(message string)
	// Logger 是日志器，为空时使用 slog.Default。
	Logger *slog.Logger
}

// Server 是一个已组装但尚未启动的 HTTP 服务。
type Server struct {
	address         string
	http            *http.Server
	report          func(message string)
	shutdownTimeout time.Duration
}

// New 组装 API 与静态资源处理器，返回可启动的服务。
//
// 缺少前端构建产物时：RequireWebUI 为 true 直接失败；否则仍启动 API，
// 页面请求返回明确的诊断信息，而不是空白页。
func New(options Options) (*Server, error) {
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	address := options.Address
	if address == "" {
		return nil, fmt.Errorf("HTTP 服务初始化失败: 监听地址不能为空")
	}
	timeout := options.ShutdownTimeout
	if timeout <= 0 {
		timeout = DefaultShutdownTimeout
	}
	// 事件流是长连接：必须有一个由本服务关闭的连接级信号，否则 Shutdown 会一直
	// 等到连接自身超时。信号在 Shutdown 开始时关闭，推送循环据此立即结束。
	streamShutdown := make(chan struct{})
	deps := httpapi.Deps{
		Shutdown:          streamShutdown,
		Roles:             options.Roles,
		Projects:          options.Projects,
		Overview:          options.Overview,
		Health:            options.Health,
		SystemInfo:        options.SystemInfo,
		RuntimeConfig:     options.RuntimeConfig,
		Tasks:             options.Tasks,
		Hosts:             options.Hosts,
		Environments:      options.Environments,
		EnvironmentWrites: options.EnvironmentWrites,
		EnvironmentBuilds: options.EnvironmentBuilds,
		ExecutionRecords:  options.ExecutionRecords,
		StepExecutor:      options.StepExecutor,
		Validation:        options.Validation,
		StepWorkflow:      options.StepWorkflow,
		Workflow:          options.Workflow,
		CodeInitialize:    options.CodeInitialize,
		TaskLaunch:        options.TaskLaunch,
		Containers:        options.Containers,
		CodeSaveQueries:   options.CodeSaveQueries,
		ResumeEligibility: options.ResumeEligibility,
		History:           options.History,
		TaskRetry:         options.TaskRetry,
		TaskContainers:    options.TaskContainers,
		PlanningSessions:  options.PlanningSessions,
		PlanningRuntime:   options.PlanningRuntime,
		PlanningAnalysis:  options.PlanningAnalysis,
		Requirement:       options.Requirement,
		ProjectExecution:  options.ProjectExecution,
		Logger:            logger,
	}
	// 生成的路由注册由 httpapi.NewHandler 挂到同一个 ServeMux 上：404、405 与请求标识
	// 只有一份实现。
	handlers := httpapi.NewHandlers(deps)

	deps.MountRoutes = func(mux *http.ServeMux) {
		apiroutes.Register(mux, handlers, apikit.Options{
			Logger:   logger,
			Shutdown: streamShutdown,
			Errors:   httpapi.NewErrorTable(),
		})
	}
	api := httpapi.NewHandler(deps)
	web, err := buildWebHandler(options.Files, options.RequireWebUI, logger)
	if err != nil {
		return nil, err
	}
	report := options.Report
	if report == nil {
		report = func(message string) {
			logger.Info(message)
		}
	}
	server := &http.Server{
		Addr:              address,
		Handler:           routes(api, web),
		ReadHeaderTimeout: defaultReadHeaderTimeout,
	}
	// Shutdown 开始时不等待长连接自然结束，而是先通知它们收尾。
	var closeStreams sync.Once
	server.RegisterOnShutdown(func() {
		closeStreams.Do(func() {
			close(streamShutdown)
		})
	})
	return &Server{
		address:         address,
		report:          report,
		shutdownTimeout: timeout,
		http:            server,
	}, nil
}

// Run 启动服务并阻塞直到 ctx 取消或服务出错。
//
// 返回 nil 表示按 ctx 正常关闭；返回错误表示监听失败或服务异常退出。
func (s *Server) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("HTTP 服务监听失败: %s: %w", s.address, err)
	}
	return s.Serve(ctx, listener)
}

// Serve 在已建立的监听器上提供服务，供测试注入随机端口。
//
// ctx 取消后停止接收新连接，并在超时窗口内等待进行中的请求结束。
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		s.report("AgentFlow 服务已启动: http://" + listener.Addr().String())
		err := s.http.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serveErr <- err
	}()
	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("HTTP 服务异常退出: %w", err)
		}
		return nil
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.shutdownTimeout)
	defer cancel()
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		// 关闭失败时立即断开连接，避免进程无法退出。
		_ = s.http.Close()
		return fmt.Errorf("HTTP 服务关闭失败: %w", err)
	}
	if err := <-serveErr; err != nil {
		return fmt.Errorf("HTTP 服务异常退出: %w", err)
	}
	s.report("AgentFlow 服务已关闭")
	return nil
}

// Addr 返回服务的监听地址配置。
func (s *Server) Addr() string {
	return s.address
}

// Handler 返回服务使用的根处理器，供测试直接调用而无需监听端口。
func (s *Server) Handler() http.Handler {
	return s.http.Handler
}
