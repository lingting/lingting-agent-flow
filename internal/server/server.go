// Package server 是 AgentFlow 完整应用服务的统一生命周期编排。
//
// 它按依赖顺序加载配置、初始化日志与数据库、启动后台服务，再启动 HTTP 服务；退出
// 信号或任一组件故障时按逆序清理：HTTP 服务 → 后台服务 → 数据库。
//
// 依赖方向：server → app / httpserver / lifecycle / config / storage，不反向依赖 CLI。
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/config"
	"github.com/lingting/agentflow/internal/httpserver"
	"github.com/lingting/agentflow/internal/lifecycle"
	"github.com/lingting/agentflow/internal/logging"
	"github.com/lingting/agentflow/internal/storage"
)

// ErrStartup 表示启动阶段失败，已启动的组件已按逆序清理。
var ErrStartup = errors.New("server: 启动失败")

// Service 是后台服务契约，等价于 lifecycle.Service。
//
// 上层只需让后台服务实现 Name、Start、Stop 三个方法，即可通过 Options.Services
// 注册进统一生命周期。
type Service = lifecycle.Service

// ConfigLoader 加载并校验配置，失败时服务不启动任何组件。
type ConfigLoader func(ctx context.Context) (*config.Config, error)

// StoreOpener 打开数据库并确认或初始化 Schema，失败时服务不启动任何组件。
//
// 它以函数注入而不是直接调用 app.App：命令层持有 App 实例，服务层只需要"打开
// 数据库"这一项能力，测试也可以注入可控的失败与替身。
type StoreOpener func(ctx context.Context, cfg *config.Config) (storage.Store, error)

// Options 是构造统一服务实例的输入。
type Options struct {
	// Address 覆盖配置表中的监听地址，为空时使用配置表取值。
	//
	// 它只作用于本次运行，不写回配置表。
	Address string
	// OpenStore 打开数据库，必填。
	OpenStore StoreOpener
	// SystemInfo 返回系统信息，必填。
	SystemInfo func() app.SystemInfo
	// Tasks 是任务管理服务；为空时由数据库自动构造一个只读配置的管理服务。
	//
	// 管理接口不涉及执行器，因此这里构造的服务没有工作流引擎：任务只会被创建、
	// 查询、取消与删除，不会被推进执行。
	Tasks *app.TaskService
	// Services 是按依赖顺序排列的后台服务，可留空。
	Services []Service
	// Hosts 是执行节点服务，为空时由已打开的数据库自动构造。
	//
	// 执行节点接口与后台环境预检都依赖它；构造后由 Server 接入统一生命周期，
	// 因此后台校验服务不需要单独启动。
	Hosts *app.ExecutionHostService
	// Projects 是项目管理服务，为空时由已打开的数据库自动构造。
	//
	// 项目是任务必填的关联对象：没有项目服务时项目接口返回 503，任务创建也会
	// 因为找不到项目而失败，因此它不像可选能力那样允许缺席。
	Projects *app.ProjectService
	// SSH 是 SSH 服务，用于构造执行节点环境预检能力；为空时跳过自动构造。
	SSH *app.SSHService
	// SSHFactory 在数据库打开后构造 SSH 服务。
	//
	// SSH 服务需要数据库与配置（known_hosts 路径、超时），因此不能在构造 Server
	// 时创建。工厂返回错误时启动失败，已启动组件按逆序清理。
	SSHFactory func(store storage.Store, cfg *config.Config) (*app.SSHService, error)
	// ValidationFactory 在数据库打开后构造确定性验证引擎。
	//
	// 验证引擎需要容器能力与检查输出目录，因此不能在构造 Server 时创建。工厂返回
	// 错误时启动失败；返回 nil 表示本次运行不提供验证接口，此时接口返回 503。
	ValidationFactory func(store storage.Store, cfg *config.Config) (*app.ValidationService, error)
	// CodeInitializeFactory 在数据库打开后构造代码初始化协调器。
	//
	// 代码初始化需要容器能力（SSH、Docker）与容器内命令执行，因此不能在构造 Server
	// 时创建。工厂返回错误时启动失败；返回 nil 表示本次运行不提供初始化接口，
	// 此时接口返回 503 而不是伪造"代码已就绪"。
	CodeInitializeFactory func(
		store storage.Store,
		cfg *config.Config,
	) (*app.CodeInitializeService, error)
	// TaskWorkflowFactory 在数据库打开后构造任务级工作流编排器。
	//
	// 编排器需要单步骤闭环服务（依赖容器能力）与代码保存能力，因此不能在构造
	// Server 时创建。工厂返回错误时启动失败；返回 nil 表示本次运行不提供工作流
	// 接口，此时接口返回 503 而不是伪造编排能力。
	TaskWorkflowFactory func(
		store storage.Store,
		cfg *config.Config,
		steps *app.StepWorkflowService,
		coordination *app.TaskExecutionCoordinator,
	) (*app.TaskWorkflowService, error)
	// TaskSchedulerFactory 在数据库打开后构造任务调度器。
	//
	// 调度器依赖数据库、任务执行协调器、统一启动服务与项目级执行约束，因此必须在它们
	// 之后构造；返回 nil 表示本次运行不提供自动调度，此时 queued 任务只能由用户显式启动。
	TaskSchedulerFactory func(
		store storage.Store,
		cfg *config.Config,
		coordination *app.TaskExecutionCoordinator,
		launch *app.TaskLaunchService,
		projects *app.ProjectExecutionService,
	) (*app.TaskScheduler, error)
	// TaskLaunchFactory 在数据库打开后构造统一任务启动服务。
	//
	// 启动服务复用已有的环境准备、计划生成与工作流编排能力，因此必须在它们之后
	// 构造。工厂返回错误时启动失败；返回 nil 表示本次运行不提供统一启动接口，
	// 此时接口返回 503 而不是伪造启动能力。
	TaskLaunchFactory func(
		store storage.Store,
		cfg *config.Config,
		workflow *app.TaskWorkflowService,
		steps *app.StepWorkflowService,
		coordination *app.TaskExecutionCoordinator,
		buildLocks *app.EnvironmentBuildLocks,
	) (*app.TaskLaunchService, error)
	// StepExecutorFactory 在数据库打开后构造单步骤执行协调器。
	//
	// 协调器需要容器能力与容器内 Agent 执行能力（SSH、Docker），因此不能在构造
	// Server 时创建。工厂返回错误时启动失败；返回 nil 表示本次运行不提供执行接口，
	// 此时接口返回 503 而不是伪造执行。
	StepExecutorFactory func(
		store storage.Store,
		cfg *config.Config,
		coordination *app.TaskExecutionCoordinator,
	) (*app.StepExecutor, error)
	// RequireWebUI 为 true 时缺少前端构建产物将导致启动失败。
	//
	// 正式发布构建应当置为 true；开发时先启动后端再构建前端属于正常流程，
	// 此时页面由 Vite+ 提供，后端缺少产物只给出诊断页。
	RequireWebUI bool
	// Logger 是日志器，必填。
	Logger *slog.Logger
	// Report 输出面向用户的启动与关闭信息，为空时只写日志。
	Report func(message string)
}

// Server 是一次完整的应用服务运行实例。
type Server struct {
	address    string
	openStore  StoreOpener
	sshFactory func(store storage.Store, cfg *config.Config) (*app.SSHService, error)
	// stepExecutorFactory 在数据库打开后构造单步骤执行协调器。
	stepExecutorFactory func(
		store storage.Store,
		cfg *config.Config,
		coordination *app.TaskExecutionCoordinator,
	) (*app.StepExecutor, error)
	// taskWorkflowFactory 在数据库打开后构造任务级工作流编排器。
	taskWorkflowFactory func(
		store storage.Store,
		cfg *config.Config,
		steps *app.StepWorkflowService,
		coordination *app.TaskExecutionCoordinator,
	) (*app.TaskWorkflowService, error)
	// taskLaunchFactory 在数据库打开后构造统一任务启动服务。
	taskLaunchFactory func(
		store storage.Store,
		cfg *config.Config,
		workflow *app.TaskWorkflowService,
		steps *app.StepWorkflowService,
		coordination *app.TaskExecutionCoordinator,
		buildLocks *app.EnvironmentBuildLocks,
	) (*app.TaskLaunchService, error)
	// taskSchedulerFactory 在数据库打开后构造任务调度器。
	//
	// projects 是项目级执行约束（项目执行权与同项目顺序），为空表示不启用项目闸门：
	// 调度器只按全局并发与任务准入分派，不判定项目归属。
	taskSchedulerFactory func(
		store storage.Store,
		cfg *config.Config,
		coordination *app.TaskExecutionCoordinator,
		launch *app.TaskLaunchService,
		projects *app.ProjectExecutionService,
	) (*app.TaskScheduler, error)
	// validationFactory 在数据库打开后构造确定性验证引擎。
	validationFactory func(store storage.Store, cfg *config.Config) (*app.ValidationService, error)
	// codeInitializeFactory 在数据库打开后构造代码初始化协调器。
	codeInitializeFactory func(
		store storage.Store,
		cfg *config.Config,
	) (*app.CodeInitializeService, error)
	systemInfo func() app.SystemInfo
	tasks      *app.TaskService
	services   []Service
	hosts      *app.ExecutionHostService
	// projects 是项目管理服务，由已打开的数据库构造。
	projects   *app.ProjectService
	ssh        *app.SSHService
	validation *app.HostValidationService
	// sessions 是所有 Agent 调用共享的会话服务。
	sessions *app.SessionService
	// roleQuery 是角色只读查询服务，由已打开的数据库构造。
	roleQuery *app.RoleService
	// executionRecords 是执行记录只读查询服务，由已打开的数据库构造。
	executionRecords *app.ExecutionRecordService
	// codeSaveQueries 是代码保存记录只读查询服务，由已打开的数据库构造。
	//
	// 它只依赖存储，因此不需要 SSH 或 Docker：列表查询不会产生远程副作用。
	codeSaveQueries *app.CodeSaveQueryService
	// environments 是环境只读查询服务，由已打开的数据库构造。
	//
	// 它只读持久化元数据，因此不需要 SSH 或 Docker：环境查询接口不会产生远程副作用。
	environments *app.EnvironmentQueryService
	// environmentService 是环境写路径，为空时不提供环境写接口。
	//
	// 它复用 app.EnvironmentService：远程 SSH 会话、版本目录、构建与日志读取都由
	// 该服务承担，Server 只负责装配与生命周期注册。
	environmentService *app.EnvironmentService
	// environmentBuilds 是环境后台构建管理器，为空时不提供构建接口。
	//
	// 它注册进统一生命周期：停止时取消并收敛在途构建，启动时把遗留的 building
	// 记录收敛为 uncertain。
	environmentBuilds *app.EnvironmentBuildManager
	// stepExecutor 是单步骤执行协调器，为空时不提供执行接口。
	stepExecutor *app.StepExecutor
	// validationEngine 是确定性验证引擎，为空时不提供验证接口。
	validationEngine *app.ValidationService
	// stepWorkflow 是单步骤开发—验证闭环协调器，为空时不提供闭环接口。
	stepWorkflow *app.StepWorkflowService
	// taskWorkflow 是任务级工作流编排器，为空时不提供工作流接口。
	taskWorkflow *app.TaskWorkflowService
	// taskLaunch 是统一任务启动服务，为空时不提供启动接口。
	taskLaunch *app.TaskLaunchService
	// coordination 是任务执行的进程内协调器，为调度、启动、重试、步骤执行与工作流
	// 编排提供同一份执行权登记。
	coordination *app.TaskExecutionCoordinator
	// buildLocks 是环境构建的进程内互斥集合，由环境写路径与任务启动共用。
	buildLocks *app.EnvironmentBuildLocks
	// lock 是服务端进程锁，覆盖整个 Server 运行期。
	lock *ProcessLock
	// scheduler 是有界并发任务调度器，为空时不自动领取 queued 任务。
	scheduler *app.TaskScheduler
	// projectExecution 是项目执行协调服务，为空时不提供项目执行接口。
	//
	// 它只协调项目执行权与项目内顺序，不实现第二套任务执行流程。
	projectExecution *app.ProjectExecutionService
	// projectExecutionKeeper 续租并收敛项目执行权，为空时不注册后台续租。
	projectExecutionKeeper *app.ProjectExecutionKeeper
	// containerRecovery 收敛状态不明的容器记录并报告孤儿容器。
	//
	// 它只做只读观测与条件写入，不创建、启动、删除或接管容器。
	containerRecovery *app.ContainerRecoveryService
	// codeFetchRecovery 收敛进程退出后仍处于活动状态的尝试级代码获取记录。
	//
	// 它在残留收敛之后、编排器之前启动：先把没有执行者的代码获取现场收敛为
	// uncertain，编排器与启动流程才不会在未知现场上重放 Clone。
	codeFetchRecovery *app.CodeFetchRecoveryService
	// residue 收敛进程退出后残留在活动状态的 Attempt / Session / ValidationRun。
	//
	// 它必须在下层服务（步骤执行、验证引擎）之后启动、在上层编排器之前启动：
	// 先把"没有执行者"的残留收敛掉，编排器与启动恢复才能读到可信的现场。
	residue *app.ExecutionResidueService
	// codeSaveRecovery 在启动时扫描仍有未决 Git 副作用的代码保存记录。
	//
	// 它只读记录并追加事件，不重放 commit / push / merge，也不推进任务状态。
	codeSaveRecovery *app.CodeSaveRecoveryService
	// codeInitialize 是代码初始化协调器，为空时不提供初始化接口。
	codeInitialize *app.CodeInitializeService
	// containerService 提供代码保存的只读核验能力，为空时核验接口返回 503。
	containerService *app.ContainerService
	// planningSessions 是规划会话业务编排服务，由已打开的数据库构造。
	//
	// 它只依赖存储：会话创建、消息与 Revision 追加都在同一事务内完成，不接触远程资源。
	planningSessions *app.PlanningSessionService
	// requirements 是正式需求确认与查询服务，由已打开的数据库构造。
	//
	// 它只依赖存储：确认在单个事务内生成需求、任务与顺序，并把规划会话推进为 confirmed。
	requirements *app.RequirementService
	// planningRuntime 是规划运行环境服务，复用上面的 containerService。
	//
	// 容器服务缺失时保持为空：规划运行环境不可用，不退化成任何本机执行路径。
	planningRuntime *app.PlanningRuntimeService
	// planningAnalysis 是两阶段分析编排服务，复用规划 Agent 与规划会话能力。
	planningAnalysis *app.PlanningAnalysisService
	// planningAgent 是规划角色 Pi 调用入口，注册进统一生命周期。
	//
	// 它复用同一份存储、角色服务、容器服务与本机 Session 根目录；为空表示规划 Agent
	// 能力不可用（SSH 或容器服务缺失），此时不伪造调用入口。
	planningAgent *app.PlanningAgentService
	// planningAnalysisRecovery 收敛上一次进程中断遗留的规划分析占用。
	//
	// 它只处理"状态是 analyzing 且仍有占用"的会话：状态迁移与占用释放共用同一事务，
	// 条件不成立时整体回滚，因此不覆盖其他执行者已经推进的事实，也不释放别人的占用。
	planningAnalysisRecovery *app.PlanningAnalysisRecoveryService
	// taskContainers 提供任务容器的只读查询与显式处置。
	//
	// 查询部分只依赖存储；处置部分在容器服务缺失时返回服务不可用，不会伪造结论。
	taskContainers *app.TaskContainerDisposalService
	// resumeEligibility 计算任务续跑资格，为空时该接口返回 503。
	resumeEligibility *app.ResumeEligibilityService
	// historyQueries 提供事件时间线与修复周期历史的只读查询。
	historyQueries *app.HistoryQueryService
	// taskRetry 是任务显式重试服务，为空时不提供重试接口。
	taskRetry  *app.TaskRetryService
	requireWeb bool
	logger     *slog.Logger
	report     func(message string)
	manager    *lifecycle.Manager

	boundAddr string
	// addressOverride 是命令行显式给出的监听地址，只作用于本次运行。
	addressOverride string
	cfg             *config.Config
	store           storage.Store
	web             *httpserver.Server
	serveErr        chan error
	cancel          context.CancelFunc
	shutdownTimeout time.Duration

	// addrMu 保护 address 与 boundAddr：HTTP 服务在 Run 的 goroutine 里写入实际
	// 监听地址，而 Addr 会被外部（测试、日志、健康检查）并发读取。没有它时
	// `go test -race` 会报 Run 与 Addr 之间的数据竞争。
	addrMu sync.RWMutex

	stopOnce sync.Once
	stopErr  error
}

// OpenedStore 返回已打开的数据库，未启动或已关闭时返回 nil。
//
// 只用于测试断言关闭顺序：生产代码不通过它访问数据库。
func (s *Server) OpenedStore() storage.Store {
	return s.store
}

// New 校验启动参数，不接触任何外部资源。
func New(options Options) (*Server, error) {
	if options.Logger == nil {
		return nil, fmt.Errorf("服务初始化失败: 日志器不能为空")
	}
	if options.OpenStore == nil {
		return nil, fmt.Errorf("服务初始化失败: 数据库打开器不能为空")
	}
	if options.SystemInfo == nil {
		return nil, fmt.Errorf("服务初始化失败: 系统信息提供者不能为空")
	}
	report := options.Report
	if report == nil {
		report = func(message string) {
			options.Logger.Info(message)
		}
	}
	return &Server{
		address:               options.Address,
		addressOverride:       options.Address,
		openStore:             options.OpenStore,
		sshFactory:            options.SSHFactory,
		stepExecutorFactory:   options.StepExecutorFactory,
		taskWorkflowFactory:   options.TaskWorkflowFactory,
		taskLaunchFactory:     options.TaskLaunchFactory,
		taskSchedulerFactory:  options.TaskSchedulerFactory,
		validationFactory:     options.ValidationFactory,
		codeInitializeFactory: options.CodeInitializeFactory,
		systemInfo:            options.SystemInfo,
		tasks:                 options.Tasks,
		services:              options.Services,
		hosts:                 options.Hosts,
		projects:              options.Projects,
		ssh:                   options.SSH,
		requireWeb:            options.RequireWebUI,
		logger:                options.Logger,
		report:                report,
		manager:               lifecycle.New(lifecycle.Options{Logger: options.Logger}),
	}, nil
}

// Run 执行完整的启动、运行与关闭流程。
//
// 启动顺序固定为：加载并校验配置 → 规范化数据库路径并确定锁文件路径 → 取得独占文件锁 →
// 启动组件 → 运行。同一份服务端数据目录只允许一个进程运行：第二个进程在这里立即失败，
// 不会打开数据库，也不会启动任何后台服务。
//
// 返回值语义：ctx 取消导致的正常关闭返回 nil；配置错误、启动失败、锁被占用或运行期
// 组件故障返回错误。任何返回路径上已启动的组件都会按逆序停止，最后释放文件锁，不留监听
// 端口与后台 goroutine。
func (s *Server) Run(ctx context.Context, load ConfigLoader) error {
	if load == nil {
		return fmt.Errorf("%w: 缺少配置加载器", ErrStartup)
	}
	// 启动提示先于任何可能耗时的步骤输出：配置加载与文件锁在慢速磁盘上可能明显延迟，
	// 用户不应在第一条日志出现之前误以为进程卡死。
	s.report("正在启动 AgentFlow 服务…")
	cfg, err := load(ctx)
	if err != nil {
		return errors.Join(ErrStartup, err)
	}
	s.cfg = cfg
	s.shutdownTimeout = cfg.Server.ShutdownTimeout()
	s.addrMu.Lock()
	s.address = resolveAddress(cfg, s.address)
	s.addrMu.Unlock()

	if err := s.acquireProcessLock(cfg); err != nil {
		return errors.Join(ErrStartup, err)
	}
	// 锁覆盖整个运行期：只在 HTTP 关闭、后台服务收敛与数据库关闭之后才释放。
	defer func() {
		if releaseErr := s.releaseProcessLock(); releaseErr != nil {
			s.logger.Warn("释放服务端进程锁失败", slog.String("error", releaseErr.Error()))
		}
	}()

	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	defer cancel()

	if err := s.startup(runCtx); err != nil {
		return errors.Join(ErrStartup, err, s.Stop(context.WithoutCancel(ctx)))
	}
	return s.wait(ctx, runCtx)
}

// acquireProcessLock 取得服务端进程锁。
//
// 锁文件由规范化后的数据库路径确定，父目录在取得锁之前创建：锁被占用时立即返回错误，
// 调用方不会打开数据库，也不会构造任何后台服务。
//
// 取得锁之后把配置中的数据库路径替换为规范化路径：锁身份与真正打开的 SQLite 文件必须
// 是同一份文件，否则符号链接别名会让两个服务端锁住不同锁文件、却写同一个数据库。
func (s *Server) acquireProcessLock(cfg *config.Config) error {
	lock, err := NewProcessLock(cfg.Storage.DatabasePath)
	if err != nil {
		return err
	}
	// 先输出锁文件位置再尝试获取：锁被占用时用户能立刻看到是哪个锁文件阻止了启动。
	s.report(fmt.Sprintf("正在获取服务端进程锁: %s", lock.Path()))
	if err := lock.TryAcquire(); err != nil {
		return err
	}
	cfg.Storage.DatabasePath = lock.DatabasePath()
	s.lock = lock
	s.report(fmt.Sprintf("已取得服务端进程锁: %s", lock.Path()))
	return nil
}

// releaseProcessLock 释放服务端进程锁，返回释放失败的错误。
//
// 它不删除锁文件：只释放操作系统文件锁并关闭句柄。
func (s *Server) releaseProcessLock() error {
	if s.lock == nil {
		return nil
	}
	if err := s.lock.Release(); err != nil {
		return err
	}
	s.lock = nil
	return nil
}

// startup 按依赖顺序启动组件，失败时由 Run 负责逆序清理。
func (s *Server) startup(ctx context.Context) error {
	if err := s.openDatabase(ctx); err != nil {
		return err
	}
	if err := s.startServices(ctx); err != nil {
		return err
	}
	return s.startHTTP(ctx)
}

// openDatabase 打开数据库；数据库是必需组件，失败时不再启动后续组件。
func (s *Server) openDatabase(ctx context.Context) error {
	store, err := s.openStore(ctx, s.cfg)
	if err != nil {
		return fmt.Errorf("初始化数据库失败: %w", err)
	}
	// 配置表在数据库内：数据库打开后才能读取生效配置，因此这里用同一份存储读出配置并
	// 替换 s.cfg。它只补齐缺项与校验，不改变数据目录与数据库路径（两者在打开数据库前已确定）。
	stored, err := s.loadStoredConfig(ctx, store)
	if err != nil {
		return errors.Join(fmt.Errorf("读取运行配置失败: %w", err), store.Close())
	}
	s.cfg = stored
	s.store = store
	// 进程内协调器与构建互斥集合只有一份：所有可能推进任务的入口与所有可能构建同一
	// 环境的服务都必须注入同一个实例，否则互斥会退化成各自为战。
	s.coordination = app.NewTaskExecutionCoordinator()
	s.buildLocks = app.NewEnvironmentBuildLocks()
	// 角色初始化必须早于任何业务服务：全新数据库的 roles 为空时，创建任务会因
	// 找不到角色直接失败。这里复用存储层的原子初始化，只在空表时导入。
	if err := s.seedRoles(ctx, store); err != nil {
		return err
	}
	root := config.SessionDir(s.cfg.DataDir)
	if root == "" {
		return fmt.Errorf("初始化 Session 目录失败: 无法从配置确定 Session 根目录")
	}
	s.sessions, err = app.NewSessionService(store, root, s.logger)
	if err != nil {
		return fmt.Errorf("初始化会话服务失败: %w", err)
	}
	if s.ssh == nil && s.sshFactory != nil {
		sshService, err := s.sshFactory(store, s.cfg)
		if err != nil {
			return fmt.Errorf("初始化 SSH 服务失败: %w", err)
		}
		s.ssh = sshService
	}
	if s.stepExecutorFactory != nil && s.sessions != nil {
		executor, err := s.stepExecutorFactory(store, s.cfg, s.coordination)
		if err != nil {
			return fmt.Errorf("初始化步骤执行协调器失败: %w", err)
		}
		s.stepExecutor = executor
	}
	if s.validationFactory != nil {
		engine, engineErr := s.validationFactory(store, s.cfg)
		if engineErr != nil {
			return fmt.Errorf("初始化验证引擎失败: %w", engineErr)
		}
		s.validationEngine = engine
	}
	if s.stepExecutor != nil && s.validationEngine != nil {
		// 闭环协调器只是把两个已有服务串起来：开发使用 StepExecutor，验证使用
		// ValidationService，两者共享同一任务容器工作区与同一份执行权登记。
		workflow, workflowErr := app.NewStepWorkflowService(app.StepWorkflowOptions{
			Steps:        s.stepExecutor,
			Validation:   s.validationEngine,
			Store:        s.store,
			Cycles:       s.store,
			Coordination: s.coordination,
			Logger:       s.logger,
		})
		if workflowErr != nil {
			return fmt.Errorf("初始化步骤闭环协调器失败: %w", workflowErr)
		}
		s.stepWorkflow = workflow
	}
	if s.taskWorkflowFactory != nil && s.stepWorkflow != nil {
		// 任务级编排器复用同一份单步骤闭环服务：它不重复实现 Developer 与 Validator，
		// 也不自行创建 Attempt 与 Session。
		orchestrator, workflowErr := s.taskWorkflowFactory(
			store,
			s.cfg,
			s.stepWorkflow,
			s.coordination,
		)
		if workflowErr != nil {
			return fmt.Errorf("初始化任务级工作流编排器失败: %w", workflowErr)
		}
		s.taskWorkflow = orchestrator
	}
	if s.stepExecutor != nil {
		// 残留收敛依赖已打开的数据库：它在步骤执行与验证引擎之后构造，
		// 因此可以在两者启动之后、编排器启动之前收敛它们的残留。
		residue, residueErr := app.NewExecutionResidueService(app.ExecutionResidueOptions{
			Store:        store,
			Coordination: s.coordination,
			Logger:       s.logger,
		})
		if residueErr != nil {
			return fmt.Errorf("初始化残留收敛服务失败: %w", residueErr)
		}
		s.residue = residue
	}
	// 容器残留收敛只依赖已打开的数据库与容器观测能力：它找出状态不明与孤儿
	// 容器，只读观测后条件写入，不做任何破坏性处置。
	observation, observationErr := s.containerObservation()
	s.containerService = observation
	if observation != nil {
		// 续跑资格查询复用同一份容器核验能力：它只读判定，不推进任何状态。
		eligibility, eligibilityErr := app.NewResumeEligibilityService(
			app.ResumeEligibilityOptions{Store: store, Containers: observation},
		)
		if eligibilityErr != nil {
			return fmt.Errorf("初始化续跑资格服务失败: %w", eligibilityErr)
		}
		s.resumeEligibility = eligibility
	}
	if observationErr != nil {
		return fmt.Errorf("初始化容器残留收敛服务失败: %w", observationErr)
	}
	containerRecovery, containerErr := app.NewContainerRecoveryService(app.ContainerRecoveryOptions{
		Store:      store,
		Containers: observation,
		Logger:     s.logger,
	})
	if containerErr != nil {
		return fmt.Errorf("初始化容器残留收敛服务失败: %w", containerErr)
	}
	s.containerRecovery = containerRecovery
	// 任务容器的查询与显式处置：查询只依赖存储，处置复用容器服务（可能为空）。
	// 缺少 SSH 能力时容器服务为空，此时列表仍可读、处置接口返回服务不可用，
	// 而不是伪造"已处置"或退化成只读猜测。
	taskContainers, disposalErr := app.NewTaskContainerDisposalService(
		app.TaskContainerDisposalOptions{
			Store:      store,
			Containers: observation,
			Logger:     s.logger,
		},
	)
	if disposalErr != nil {
		return fmt.Errorf("初始化任务容器处置服务失败: %w", disposalErr)
	}
	s.taskContainers = taskContainers
	// 尝试级代码获取残留收敛只依赖已打开的数据库：启动时把没有执行者的
	// pending / running 记录收敛为 uncertain，不重放任何容器内 Git 操作。
	codeFetchRecovery, fetchErr := app.NewCodeFetchRecoveryService(app.CodeFetchRecoveryOptions{
		Store:        store,
		Coordination: s.coordination,
		Logger:       s.logger,
	})
	if fetchErr != nil {
		return fmt.Errorf("初始化代码获取残留收敛服务失败: %w", fetchErr)
	}
	s.codeFetchRecovery = codeFetchRecovery
	// 代码保存恢复扫描只依赖已打开的数据库：它在编排器构造之后建立，启动时
	// 找出仍有未决 Git 副作用的记录并写入事件，不重放任何外部操作。
	codeSaveRecovery, recoveryErr := app.NewCodeSaveRecoveryService(app.CodeSaveRecoveryOptions{
		Store:  store,
		Logger: s.logger,
	})
	if recoveryErr != nil {
		return fmt.Errorf("初始化代码保存恢复扫描服务失败: %w", recoveryErr)
	}
	s.codeSaveRecovery = codeSaveRecovery
	if s.taskLaunchFactory != nil && s.taskWorkflow != nil {
		// 统一启动服务只串联既有能力：环境准备、计划生成与工作流编排都在它们
		// 各自的服务里实现，启动服务不重复实现任何一步。
		launcher, launchErr := s.taskLaunchFactory(
			store,
			s.cfg,
			s.taskWorkflow,
			s.stepWorkflow,
			s.coordination,
			s.buildLocks,
		)
		if launchErr != nil {
			return fmt.Errorf("初始化任务启动服务失败: %w", launchErr)
		}
		s.taskLaunch = launcher
	}
	// 项目执行协调服务在调度器之前构造：调度器需要它作为项目闸门，而它需要调度器
	// 只是"触发一次扫描"，因此扫描入口在调度器构造完成后绑定。
	if s.projectExecution == nil {
		tasks, taskErr := s.taskService()
		if taskErr != nil {
			return taskErr
		}
		// 复用同一实例：HTTP 侧的任务管理接口与项目停止入口共用同一份服务。
		s.tasks = tasks
		projectExecution, projectErr := app.NewProjectExecutionService(
			app.ProjectExecutionServiceOptions{
				Store:    store,
				Canceler: tasks,
				Logger:   s.logger,
			},
		)
		if projectErr != nil {
			return fmt.Errorf("初始化项目执行服务失败: %w", projectErr)
		}
		s.projectExecution = projectExecution
	}
	if s.projectExecutionKeeper == nil && s.projectExecution != nil {
		// 续租与收敛由独立后台服务承担：它只续租 / 释放执行权，不领取任何任务。
		keeper, keeperErr := app.NewProjectExecutionKeeper(app.ProjectExecutionKeeperOptions{
			Service: s.projectExecution,
			Logger:  s.logger,
		})
		if keeperErr != nil {
			return fmt.Errorf("初始化项目执行续租服务失败: %w", keeperErr)
		}
		s.projectExecutionKeeper = keeper
	}
	if s.taskSchedulerFactory != nil && s.taskLaunch != nil {
		// 调度器在启动服务之后构造：它只调用既有启动流程，不重复实现任何阶段。
		scheduler, schedulerErr := s.taskSchedulerFactory(
			store,
			s.cfg,
			s.coordination,
			s.taskLaunch,
			s.projectExecution,
		)
		if schedulerErr != nil {
			return fmt.Errorf("初始化任务调度器失败: %w", schedulerErr)
		}
		s.scheduler = scheduler
		if s.projectExecution != nil {
			// 扫描入口在调度器构造完成后绑定：开始项目执行只请求"现在扫描一次"。
			s.projectExecution.AttachScanTrigger(scheduler)
		}
	}
	// 显式重试复用统一启动流程：它只负责重开任务与取得执行权，不实现第二套启动逻辑。
	if s.taskLaunch != nil {
		retry, retryErr := app.NewTaskRetryService(app.TaskRetryOptions{
			Store:        store,
			Coordination: s.coordination,
			Launch:       s.taskLaunch,
			Logger:       s.logger,
		})
		if retryErr != nil {
			return fmt.Errorf("初始化任务重试服务失败: %w", retryErr)
		}
		s.taskRetry = retry
	}
	if s.codeInitializeFactory != nil {
		initializer, initErr := s.codeInitializeFactory(store, s.cfg)
		if initErr != nil {
			return fmt.Errorf("初始化代码初始化服务失败: %w", initErr)
		}
		s.codeInitialize = initializer
	}
	s.logger.DebugContext(ctx, "数据库已就绪", slog.String("path", s.cfg.Storage.DatabasePath))
	return nil
}

// loadStoredConfig 从数据库配置表读出生效配置。
//
// 表为空时用内置默认值构造并落库：空库首次启动因此与原先的默认行为一致。配置内容损坏时
// 返回错误，不静默退回默认值——否则用户会以为自己的配置生效了。
//
// 命令行的显式覆盖（--address）不写进配置表：配置表只保存配置项本身，覆盖只作用于本次运行。
func (s *Server) loadStoredConfig(ctx context.Context, store storage.Store) (*config.Config, error) {
	stored, err := store.GetAppConfig(ctx)
	switch {
	case errors.Is(err, storage.ErrNotFound):
		cfg := config.Default(s.cfg.DataDir)
		if validateErr := cfg.Validate(); validateErr != nil {
			return nil, validateErr
		}
		encoded, encodeErr := config.Encode(cfg)
		if encodeErr != nil {
			return nil, encodeErr
		}
		if _, saveErr := store.SaveAppConfig(ctx, storage.AppConfig{Config: encoded}); saveErr != nil {
			return nil, saveErr
		}
		s.report("已在数据库中写入内置默认运行配置")
		s.applyRuntimeOverrides(cfg)
		return cfg, nil
	case err != nil:
		return nil, err
	}
	cfg, err := config.Load(stored.Config, s.cfg.DataDir)
	if err != nil {
		return nil, err
	}
	s.applyRuntimeOverrides(cfg)
	return cfg, nil
}

// applyRuntimeOverrides 把命令行显式给出的启动参数叠加到配置上。
//
// 它只影响本次运行，不写回配置表：--address 表达"这一次监听哪里"，与配置项本身无关。
func (s *Server) applyRuntimeOverrides(cfg *config.Config) {
	if cfg == nil || s.addressOverride == "" {
		return
	}
	host, port, err := net.SplitHostPort(s.addressOverride)
	if err != nil {
		// 地址解析失败由监听阶段如实报错，这里不覆盖配置值，避免把非法输入写进生效配置。
		return
	}
	parsed, convErr := strconv.Atoi(port)
	if convErr != nil {
		return
	}
	cfg.Server.Host = host
	cfg.Server.Port = parsed
}

// seedRoles 按固定角色标识补齐缺失的角色。
//
// 角色定义随代码内置（domain.DefaultRoles），语义由存储层的 RoleSeeder 保证：检查与
// 写入在同一事务内完成，已有角色（含用户修改过的配置与禁用状态）不会被覆盖，重复启动
// 不会重复导入。普通启动不做任何角色同步，因此重启不会用默认值覆盖用户配置。
//
// 存储不支持角色初始化时直接失败：让服务带着不完整的角色集合进入可用状态，只会在用户
// 创建任务或打开设置页时才暴露问题。
func (s *Server) seedRoles(ctx context.Context, store storage.Store) error {
	seeder, ok := store.(storage.RoleSeeder)
	if !ok {
		return fmt.Errorf("初始化角色失败: 存储不支持角色初始化")
	}
	created, err := seeder.SeedRoles(ctx, app.RoleSeeds())
	if err != nil {
		return fmt.Errorf("初始化角色失败: %w", err)
	}
	if created > 0 {
		s.report(fmt.Sprintf("已补齐 %d 个缺失的固定角色", created))
	}
	return nil
}

// startServices 构造执行节点服务与后台校验服务，并按注册顺序启动。
//
// 环境预检作为后台服务注册进统一生命周期：由这里启动与停止，不在 HTTP Handler
// 内创建不受管理的长期 goroutine。
func (s *Server) startServices(ctx context.Context) error {
	// 角色查询服务只读已持久化的角色记录：角色导入发生在 openDatabase 阶段，
	// 因此这里读到的一定是本次启动之后数据库中的真实状态。
	roles, err := s.roleService()
	if err != nil {
		return err
	}
	s.roleQuery = roles
	// 三个规划服务在存储、角色配置与容器服务就绪后一次装配完成：规划会话只依赖存储，
	// 规划运行时与规划 Agent 复用当前 Server 已有的容器服务，不另建 SSH / Docker 调用链。
	if err := s.planningServices(); err != nil {
		return err
	}
	records, err := s.executionRecordService()
	if err != nil {
		return err
	}
	s.executionRecords = records
	// 事件时间线与修复周期历史同样只依赖已打开的数据库：它们只读已经持久化的
	// 事实，不建立 SSH / Docker 会话，也不推进任何状态。
	history, err := historyQueryService(s.store)
	if err != nil {
		return err
	}
	s.historyQueries = history
	// 代码保存记录列表只读持久化记录：它不核验容器、不执行 Git，也不建立 SSH 会话，
	// 因此不能复用 ContainerService（它强制要求 SSH 依赖）。
	codeSaves, codeSavesErr := codeSaveQueryService(s.store)
	if codeSavesErr != nil {
		return codeSavesErr
	}
	s.codeSaveQueries = codeSaves
	// 环境只读查询只依赖已打开的数据库：环境与版本元数据都在 SQLite 中，
	// 读取它们不需要 SSH 或 Docker，也不会触发构建或初始化。
	environments, err := s.environmentQueryService()
	if err != nil {
		return err
	}
	s.environments = environments
	// 环境写路径复用已有 app.EnvironmentService：它需要 SSH 服务与存储，因此只在
	// 两者都可用时装配；缺少 SSH 能力时写接口返回 503，而不是退化成本机执行。
	if err := s.environmentManagement(); err != nil {
		return err
	}
	hosts, err := s.hostService()
	if err != nil {
		return err
	}
	services := append([]Service(nil), s.services...)
	if hosts != nil {
		validation, validationErr := s.hostValidationService(hosts)
		if validationErr != nil {
			return validationErr
		}
		if validation != nil {
			services = append(services, validation)
		}
	}
	if s.stepExecutor != nil {
		// 步骤执行协调器同样注册进统一生命周期：Server 停止时取消在途执行并等待
		// 收敛，使中断状态能被写入数据库，而不是留下 running 残留。
		services = append(services, s.stepExecutor)
	}
	if s.validationEngine != nil {
		// 验证引擎也注册进统一生命周期：停止时取消在途验证并等待远程命令中断，
		// 使验证记录收敛为失败终态，而不是留下 running 残留。
		services = append(services, s.validationEngine)
	}
	if s.stepWorkflow != nil {
		// 闭环协调器依赖步骤执行与验证引擎，注册顺序因此在下层服务之后。
		services = append(services, s.stepWorkflow)
	}
	if s.containerRecovery != nil {
		// 容器残留收敛放在步骤执行之前：容器状态不明时，任何依赖容器的执行都不应
		// 在"可能已经不存在的容器"上开始。
		services = append(services, s.containerRecovery)
	}
	if s.residue != nil {
		// 残留收敛必须在下层服务启动之后、编排器启动之前执行：先把没有执行者的
		// Attempt / Session / ValidationRun 收敛掉，编排器才能读到可信现场。
		services = append(services, s.residue)
	}
	if s.codeFetchRecovery != nil {
		// 代码获取残留同样必须在编排器之前收敛：残留记录会阻止同一 Attempt 再次
		// 初始化，若编排器先启动，用户会在无法解释的冲突里反复重试。
		services = append(services, s.codeFetchRecovery)
	}
	if s.planningAnalysisRecovery != nil {
		// 它与其他残留收敛服务一起在 HTTP 开始接收请求之前完成收敛：把上一次进程
		// 中断留下的分析占用收敛为 failed，因此任何新的规划分析调用都不会读到
		// "analyzing 且无人推进"的现场。它依赖 Server 已取得的独占进程锁。
		services = append(services, s.planningAnalysisRecovery)
	}
	if s.taskWorkflow != nil {
		// 任务级编排器注册在最后：它依赖单步骤闭环，停止顺序因此自动反过来，
		// 先停止新工作流请求，再让下层服务收敛在途工作。
		services = append(services, s.taskWorkflow)
	}
	if s.taskLaunch != nil {
		// 统一启动服务注册在编排器之后：它依赖编排器，停止顺序因此反过来，
		// 先停止新的启动请求，再让下层服务收敛在途工作。
		services = append(services, s.taskLaunch)
	}
	if s.projectExecutionKeeper != nil {
		// 续租服务注册在调度器之前：停止顺序因此反转为"先停止调度分派，再停止续租"，
		// 否则续租先停会让仍可能被分派的项目执行权提前到期。
		services = append(services, s.projectExecutionKeeper)
	}
	if s.scheduler != nil {
		// 调度器注册在最后：它依赖数据库、任务执行协调器与统一启动服务，因此启动
		// 顺序自然排在恢复与前置收敛之后，停止顺序反转为"先停止新分派"。
		services = append(services, s.scheduler)
	}
	if s.codeSaveRecovery != nil {
		// 代码保存恢复扫描放在最后注册：它只读记录并追加事件，因此不需要在下层
		// 服务收敛之前运行，也不会阻止任何在途工作完成。
		services = append(services, s.codeSaveRecovery)
	}
	if s.environmentBuilds != nil {
		// 环境构建管理器注册在最后：停止顺序因此反转为最先执行，先取消并收敛在途
		// 构建，再让编排器与调度器停止，避免它们在停止过程中又发起新的构建。
		services = append(services, s.environmentBuilds)
	}
	if s.planningAgent != nil {
		// 规划 Agent 注册在最后：停止顺序因此反转为最先执行，先在停止边界上拒绝新的
		// 规划调用并等待在途调用连同 Session 归档一起收敛，再让其他后台服务停止。
		//
		// 它依赖的存储、容器服务与角色服务都不是 lifecycle 服务：数据库由 Server 在
		// manager.Stop 之后关闭，因此规划调用的收敛发生在数据库关闭之前。
		services = append(services, s.planningAgent)
	}
	if len(services) == 0 {
		return nil
	}
	if err := s.manager.Register(services...); err != nil {
		return err
	}
	return s.manager.Start(ctx)
}

// loggerWrapper 把 slog 日志器适配为应用层日志器。
//
// server 层只持有 slog.Logger；应用服务需要 logging.Logger 才能记录结构化日志。
// 包装后两者共用同一个 handler，输出目标与级别一致，不会产生第二套日志格式。
func (s *Server) loggerWrapper() *logging.Logger {
	return logging.FromSlog(s.logger)
}

// roleService 构造角色只读查询服务。
//
// 未打开数据库时返回 nil：角色接口随后返回 503，而不是伪造空列表。
func (s *Server) roleService() (*app.RoleService, error) {
	if s.store == nil {
		return nil, nil
	}
	roles, err := app.NewRoleService(s.store)
	if err != nil {
		return nil, fmt.Errorf("初始化角色查询服务失败: %w", err)
	}
	return roles, nil
}

// executionRecordService 构造执行记录只读查询服务。
//
// 未打开数据库时返回 nil：执行记录接口随后返回 503，而不是伪造空结果。
func (s *Server) executionRecordService() (*app.ExecutionRecordService, error) {
	if s.store == nil {
		return nil, nil
	}
	records, err := app.NewExecutionRecordService(s.store)
	if err != nil {
		return nil, fmt.Errorf("初始化执行记录服务失败: %w", err)
	}
	return records, nil
}

// historyQueryService 构造事件时间线与修复周期历史查询服务。
//
// 未打开数据库时返回 nil：两个历史接口随后返回 503，而不是伪造空结果。
func historyQueryService(store storage.Store) (*app.HistoryQueryService, error) {
	if store == nil {
		return nil, nil
	}
	history, err := app.NewHistoryQueryService(store)
	if err != nil {
		return nil, fmt.Errorf("初始化历史查询服务失败: %w", err)
	}
	return history, nil
}

// codeSaveQueryService 构造代码保存记录只读查询服务。
//
// 只需要存储能力：该查询不建立 SSH / Docker 会话、不核验容器、不执行 Git 命令，
// 因此不能复用强制要求 SSH 依赖的 ContainerService。
//
// 未打开数据库时返回 nil：列表接口随后返回 503，而不是伪造空列表。
func codeSaveQueryService(store storage.Store) (*app.CodeSaveQueryService, error) {
	if store == nil {
		return nil, nil
	}
	queries, err := app.NewCodeSaveQueryService(app.CodeSaveQueryOptions{Store: store})
	if err != nil {
		return nil, fmt.Errorf("初始化代码保存记录查询服务失败: %w", err)
	}
	return queries, nil
}

// environmentQueryService 构造环境只读查询服务。
//
// 未打开数据库时返回 nil：环境查询接口随后返回 503，而不是伪造空列表。
// 该服务只需要存储能力，因此不构造 SSH 或 Docker 依赖。
func (s *Server) environmentQueryService() (*app.EnvironmentQueryService, error) {
	if s.store == nil {
		return nil, nil
	}
	environments, err := app.NewEnvironmentQueryService(s.store)
	if err != nil {
		return nil, fmt.Errorf("初始化环境查询服务失败: %w", err)
	}
	return environments, nil
}

// environmentManagement 装配环境写路径与后台构建管理器。
//
// 两者都复用已有应用服务：写路径是 app.EnvironmentService（唯一建立 SSH 会话、
// 写入版本目录与执行 Docker 构建的实现），构建管理器只负责受理、去重与收敛，
// 不拼接任何 Docker 命令。SSH 服务缺失时两者保持为空，HTTP 写接口返回 503。
func (s *Server) environmentManagement() error {
	if s.store == nil || s.ssh == nil {
		return nil
	}
	service, err := app.NewEnvironmentService(app.DockerServiceOptions{
		SSH:        s.ssh,
		Store:      s.store,
		Logger:     s.loggerWrapper(),
		BuildLocks: s.buildLocks,
	})
	if err != nil {
		return fmt.Errorf("初始化环境服务失败: %w", err)
	}
	s.environmentService = service
	builds, err := app.NewEnvironmentBuildManager(app.EnvironmentBuildManagerOptions{
		Store:  s.store,
		Runner: service,
		Logger: s.logger,
	})
	if err != nil {
		return fmt.Errorf("初始化环境构建管理器失败: %w", err)
	}
	s.environmentBuilds = builds
	return nil
}

// hostService 返回执行节点服务。
//
// 未显式注入时用已打开的数据库构造，并接入后台校验服务与同步校验器，
// 使新增与修改节点后能自动触发预检。
func (s *Server) hostService() (*app.ExecutionHostService, error) {
	if s.hosts != nil {
		return s.hosts, nil
	}
	if s.store == nil {
		return nil, nil
	}
	hosts, err := app.NewExecutionHostService(s.store, s.loggerWrapper())
	if err != nil {
		return nil, fmt.Errorf("初始化执行节点服务失败: %w", err)
	}
	// SSH 服务负责新增节点时确认主机密钥；缺失时勾选信任会明确失败，
	// 其余管理能力不受影响。
	if s.ssh != nil {
		hosts.WithSSH(s.ssh)
	}
	s.hosts = hosts
	return hosts, nil
}

// projectService 返回项目管理服务。
//
// 未显式注入时用已打开的数据库构造：项目只依赖存储，不建立 SSH / Docker 会话，
// 也不会触发任何远程操作。
func (s *Server) projectService() (*app.ProjectService, error) {
	if s.projects != nil {
		return s.projects, nil
	}
	if s.store == nil {
		return nil, nil
	}
	projects, err := app.NewProjectService(app.ProjectServiceOptions{
		Store:  s.store,
		Logger: s.logger,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化项目服务失败: %w", err)
	}
	s.projects = projects
	return projects, nil
}

// containerObservation 返回容器残留收敛使用的只读观测能力。
//
// 缺少 SSH 能力或数据库时返回 nil：收敛服务仍会报告残留，但不改变任何记录，
// 而不是退化成"用本地登记记录推断远程状态"。
func (s *Server) containerObservation() (*app.ContainerService, error) {
	if s.store == nil || s.ssh == nil {
		return nil, nil
	}
	return app.NewContainerService(app.DockerServiceOptions{
		SSH:    s.ssh,
		Store:  s.store,
		Logger: s.loggerWrapper(),
	})
}

// planningServices 装配规划会话、规划运行时与规划 Agent 三个服务。
//
// 依赖顺序固定：规划会话只依赖已打开的数据库；规划运行时复用当前 Server 的容器服务；
// 规划 Agent 再复用前两者与角色服务。SSH 或容器服务不可用时规划运行时与规划 Agent
// 保持为空：规划能力整体不可用，既不伪造运行环境，也不影响原有任务执行路径。
//
// 本机 Session 根目录取自本次启动实际生效的配置（与 SessionService 使用同一来源），
// 不从请求、默认值或重新读取的配置表生成。
func (s *Server) planningServices() error {
	if s.store == nil {
		return nil
	}
	if s.planningSessions == nil {
		sessions, err := app.NewPlanningSessionService(app.PlanningSessionServiceOptions{
			Store: s.store,
		})
		if err != nil {
			return fmt.Errorf("初始化规划会话服务失败: %w", err)
		}
		s.planningSessions = sessions
	}
	// 需求确认、查询与删除只依赖存储与进程内任务执行协调器：确认生成正式需求与任务、
	// 删除需求与关联任务都不接触 SSH、Docker 或 Pi，因此容器能力缺失时仍可装配
	// （生成后的任务保持 queued，不会自动开始执行）。
	//
	// 协调器必须是 s.coordination 这同一实例：删除需求要先取得全部关联任务的执行权，
	// 与 TaskLaunch / Scheduler / 步骤执行互斥；各自新建锁表会让互斥失效。
	if s.requirements == nil {
		requirements, err := app.NewRequirementService(app.RequirementServiceOptions{
			Store:        s.store,
			Coordination: s.coordination,
		})
		if err != nil {
			return fmt.Errorf("初始化需求服务失败: %w", err)
		}
		s.requirements = requirements
	}
	// 分析占用恢复只依赖存储：它把上一次进程中断留下的 analyzing 占用收敛为 failed，
	// 不接触容器或 Session 文件，因此在容器能力缺失时同样需要装配。
	analysisRecovery, err := app.NewPlanningAnalysisRecoveryService(
		app.PlanningAnalysisRecoveryOptions{
			Store:  s.store,
			Logger: s.logger,
		},
	)
	if err != nil {
		return fmt.Errorf("初始化规划分析占用恢复服务失败: %w", err)
	}
	s.planningAnalysisRecovery = analysisRecovery
	if s.containerService == nil || s.roleQuery == nil {
		return nil
	}
	// 规划会话协调器由两个服务共用：RunRole、Prepare 与 Release 必须串行同一会话，
	// 否则一个入口准备容器时另一个入口可以执行 Pi 或释放资源。
	sessionCoordination := app.NewPlanningSessionCoordinator()
	runtime, err := app.NewPlanningRuntimeService(app.PlanningRuntimeServiceOptions{
		Store:        s.store,
		Containers:   s.containerService,
		Coordination: sessionCoordination,
	})
	if err != nil {
		return fmt.Errorf("初始化规划运行时服务失败: %w", err)
	}
	s.planningRuntime = runtime
	agent, err := app.NewPlanningAgentService(app.PlanningAgentServiceOptions{
		Store:        s.store,
		Roles:        s.roleQuery,
		Containers:   s.containerService,
		Runtime:      runtime,
		Coordination: sessionCoordination,
		SessionRoot:  config.SessionDir(s.cfg.DataDir),
	})
	if err != nil {
		return fmt.Errorf("初始化规划 Agent 服务失败: %w", err)
	}
	s.planningAgent = agent
	// 两阶段分析复用上面的调用入口：它只负责编排顺序、结构化校验与事务持久化，
	// 不重新实现容器准备、角色配置或 Pi 执行。
	analysis, err := app.NewPlanningAnalysisService(app.PlanningAnalysisServiceOptions{
		Store:  s.store,
		Agent:  agent,
		Logger: s.logger,
	})
	if err != nil {
		return fmt.Errorf("初始化规划分析服务失败: %w", err)
	}
	s.planningAnalysis = analysis
	return nil
}

// hostValidationService 构造后台环境预检服务并接入执行节点服务。
// SSH 服务缺失时无法执行预检，此时返回 nil：执行节点接口仍然可用，
// 新增节点会停留在 checking，直到通过 CLI 或配置修正后重新校验。
func (s *Server) hostValidationService(
	hosts *app.ExecutionHostService,
) (*app.HostValidationService, error) {
	if s.ssh == nil || s.store == nil {
		return nil, nil
	}
	validator, err := app.NewHostValidator(app.HostValidationOptions{
		SSH:    s.ssh,
		Store:  s.store,
		Logger: s.loggerWrapper(),
	})
	if err != nil {
		return nil, fmt.Errorf("初始化执行节点校验器失败: %w", err)
	}
	validation, err := app.NewHostValidationService(app.HostValidationServiceOptions{
		Validator: validator,
		Store:     s.store,
		Logger:    s.loggerWrapper(),
	})
	if err != nil {
		return nil, fmt.Errorf("初始化校验服务失败: %w", err)
	}
	hosts.WithValidation(validation, validator)
	s.validation = validation
	return validation, nil
}

// taskService 返回任务管理服务。
//
// 未显式注入时用已打开的数据库构造一个不含工作流引擎的服务：管理接口只负责
// 创建、查询、取消与删除任务，不推进执行，也不接触 Docker、SSH 或 Pi。
func (s *Server) taskService() (*app.TaskService, error) {
	if s.tasks != nil {
		return s.tasks, nil
	}
	tasks, err := app.NewTaskService(app.TaskServiceOptions{
		Store:  s.store,
		Logger: s.logger,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化任务服务失败: %w", err)
	}
	return tasks, nil
}

// startHTTP 组装并启动 HTTP 服务；监听失败时不进入运行阶段。
func (s *Server) startHTTP(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tasks, err := s.taskService()
	if err != nil {
		return err
	}
	// 项目服务在启动阶段构造：构造失败说明数据库不可用，此时不进入运行阶段，
	// 也不允许以"没有项目服务"的形态对外提供任务创建能力。
	if _, projectErr := s.projectService(); projectErr != nil {
		return projectErr
	}
	// 概览汇总只依赖已打开的数据库：它只做只读计数，不接触 SSH、Docker 或 Pi，
	// 因此在这些能力缺失时仍然要装配，否则概览页会整体变成"服务不可用"。
	overview, err := app.NewOverviewService(s.store)
	if err != nil {
		return fmt.Errorf("初始化概览汇总服务失败: %w", err)
	}
	// 基础运行配置快照只在启动阶段生成一次：它绑定已从配置表读出并完成 --address 覆盖的
	// 真实配置，HTTP 请求期间不重新读取配置表，也不重新计算 Session 目录。
	runtimeConfig := app.NewRuntimeConfig(s.cfg, s.address)
	web, err := httpserver.New(httpserver.Options{
		Address:           s.address,
		RuntimeConfig:     runtimeConfig,
		Roles:             s.roleQuery,
		Projects:          s.projects,
		Overview:          overview,
		Health:            app.NewHealthService(s.store),
		SystemInfo:        s.systemInfo,
		Tasks:             tasks,
		Hosts:             s.hosts,
		Environments:      s.environments,
		EnvironmentWrites: s.environmentService,
		EnvironmentBuilds: s.environmentBuilds,
		ExecutionRecords:  s.executionRecords,
		StepExecutor:      s.stepExecutor,
		Validation:        s.validationEngine,
		StepWorkflow:      s.stepWorkflow,
		Workflow:          s.taskWorkflow,
		TaskLaunch:        s.taskLaunch,
		Containers:        s.containerService,
		CodeSaveQueries:   s.codeSaveQueries,
		ResumeEligibility: s.resumeEligibility,
		History:           s.historyQueries,
		TaskRetry:         s.taskRetry,
		TaskContainers:    s.taskContainers,
		// 规划会话只读诊断与规划运行时核验/准备/释放：全部复用已装配的生产服务，
		// HTTP 层不另建规划容器管理器、Session 管理器或恢复逻辑。
		PlanningSessions: s.planningSessions,
		PlanningRuntime:  s.planningRuntime,
		PlanningAnalysis: s.planningAnalysis,
		Requirement:      s.requirements,
		ProjectExecution: s.projectExecution,
		CodeInitialize:   s.codeInitialize,
		RequireWebUI:     s.requireWeb,
		ShutdownTimeout:  s.shutdownTimeout,
		Report:           s.report,
		Logger:           s.logger,
	})
	if err != nil {
		return err
	}
	// 先建立监听再进入运行阶段：端口占用等错误必须在启动阶段就暴露。
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("HTTP 服务监听失败: %s: %w", s.address, err)
	}
	s.web = web
	s.addrMu.Lock()
	s.boundAddr = listener.Addr().String()
	s.addrMu.Unlock()
	s.serveErr = make(chan error, 1)
	go func() {
		s.serveErr <- web.Serve(ctx, listener)
	}()
	return nil
}

// wait 等待退出信号、HTTP 服务退出或后台服务故障。
func (s *Server) wait(ctx, runCtx context.Context) error {
	select {
	case <-ctx.Done():
		return s.Stop(context.WithoutCancel(ctx))
	case <-runCtx.Done():
		// 运行上下文被 Stop 主动取消：清理由 Stop 完成，这里返回同一结果。
		return s.Stop(context.WithoutCancel(ctx))
	case err := <-s.serveErr:
		// HTTP 服务已经自行退出：清理时不再重复等待它，只清理后台服务与数据库。
		s.serveErr = nil
		s.web = nil
		if err == nil {
			return s.Stop(context.WithoutCancel(ctx))
		}
		return errors.Join(err, s.Stop(context.WithoutCancel(ctx)))
	case fault := <-s.manager.Faults():
		s.logger.ErrorContext(
			runCtx,
			"后台服务异常，开始关闭",
			slog.String("service", fault.Name),
			slog.String("error", fault.Err.Error()),
		)
		return errors.Join(fault, s.Stop(context.WithoutCancel(ctx)))
	}
}

// Stop 按逆序停止 HTTP 服务、后台服务与数据库。
//
// 重复调用返回第一次的结果，不会重复停止组件，也不会 panic。
func (s *Server) Stop(ctx context.Context) error {
	s.stopOnce.Do(func() {
		s.stopErr = s.shutdown(ctx)
	})
	return s.stopErr
}

// shutdown 执行实际的逆序清理。
func (s *Server) shutdown(ctx context.Context) error {
	var failures []error
	if s.cancel != nil {
		s.cancel()
	}
	if s.serveErr != nil {
		if err := s.waitServe(); err != nil {
			failures = append(failures, err)
		}
		s.serveErr = nil
		s.web = nil
	}
	if err := s.manager.Stop(ctx); err != nil {
		failures = append(failures, err)
	}
	if s.store != nil {
		if err := s.store.Close(); err != nil {
			failures = append(failures, fmt.Errorf("关闭数据库失败: %w", err))
		}
		s.store = nil
	}
	return errors.Join(failures...)
}

// waitServe 等待 HTTP 服务退出，超时视为关闭失败。
func (s *Server) waitServe() error {
	select {
	case err := <-s.serveErr:
		if err != nil {
			return fmt.Errorf("HTTP 服务退出失败: %w", err)
		}
		return nil
	case <-time.After(s.shutdownTimeout):
		return fmt.Errorf("等待 HTTP 服务退出超时")
	}
}

// Addr 返回实际监听地址，未启动时返回配置值。
//
// 配置端口为 0 时实际端口由系统分配，这里返回真实地址，便于测试与日志定位。
func (s *Server) Addr() string {
	s.addrMu.RLock()
	defer s.addrMu.RUnlock()
	if s.boundAddr != "" {
		return s.boundAddr
	}
	return s.address
}

// resolveAddress 计算最终监听地址：命令行参数优先于配置表。
func resolveAddress(cfg *config.Config, override string) string {
	if override != "" {
		return override
	}
	return cfg.Server.Address()
}
