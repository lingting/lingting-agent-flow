package httpapi

// Handlers 是按资源聚合的类型化 Handler 集合。
//
// 生成的路由注册代码显式接收该聚合：既不使用 init()，也不使用 blank import 收集，
// 装配点只有 internal/httpserver 一处。字段名由 Handler 接收者名去掉 Handler 后缀推导，
// 因此一个 Handler 类型只能对应一条依赖可用性文案。
type Handlers struct {
	// Role 处理角色配置的查询与更新。
	Role *RoleHandler
	// Project 处理项目管理接口。
	Project *ProjectHandler
	// Host 处理执行节点管理接口。
	Host *HostHandler
	// Task 处理任务管理接口。
	Task *TaskHandler
	// TaskLaunch 处理统一任务启动。
	TaskLaunch *TaskLaunchHandler
	// TaskRetry 处理任务显式重试与重试资格。
	TaskRetry *TaskRetryHandler
	// CodeSave 处理代码保存记录的只读列表。
	CodeSave *CodeSaveHandler
	// CodeSaveVerify 处理代码保存的只读核验。
	CodeSaveVerify *CodeSaveVerifyHandler
	// ResumeEligibility 处理任务续跑资格查询。
	ResumeEligibility *ResumeEligibilityHandler
	// TaskContainer 处理任务容器的只读查询与显式处置。
	TaskContainer *TaskContainerHandler
	// StepExecution 处理步骤执行。
	StepExecution *StepExecutionHandler
	// StepWorkflow 处理单步骤开发—验证闭环。
	StepWorkflow *StepWorkflowHandler
	// Validation 处理确定性验证。
	Validation *ValidationHandler
	// CodeInitialize 处理代码初始化。
	CodeInitialize *CodeInitializeHandler
	// Workflow 处理任务级工作流与计划生成。
	Workflow *WorkflowHandler
	// EventStream 处理任务事件的只读实时流。
	EventStream *EventStreamHandler
	// Health 处理健康检查。
	//
	// 整体状态为 ok 时 200，否则 503：两种状态的载荷相同。
	Health *HealthHandler
	// SystemInfo 处理构建信息只读查询。
	SystemInfo *SystemInfoHandler
	// Settings 处理基础运行配置只读查询。
	Settings *SettingsHandler
	// Overview 处理概览汇总的四条只读计数接口。
	Overview *OverviewHandler
	// History 处理事件时间线与修复周期历史的只读查询。
	History *HistoryHandler
	// ExecutionRecord 处理执行记录的只读查询。
	ExecutionRecord *ExecutionRecordHandler
	// EnvironmentQuery 处理环境与版本元数据的只读查询。
	EnvironmentQuery *EnvironmentQueryHandler
	// EnvironmentWrite 处理环境初始化、版本追加与远程内容读取。
	EnvironmentWrite *EnvironmentWriteHandler
	// EnvironmentBuild 处理后台环境构建受理。
	EnvironmentBuild *EnvironmentBuildHandler
	// PlanningSession 处理规划会话业务。
	PlanningSession *PlanningSessionHandler
	// PlanningAnalysis 处理两阶段分析的显式触发与重试。
	PlanningAnalysis *PlanningAnalysisHandler
	// PlanningRuntime 处理规划运行时现场核验与准备/释放。
	PlanningRuntime *PlanningRuntimeHandler
	// Requirement 处理方案确认与正式需求查询、删除。
	Requirement *RequirementHandler
	// ProjectExecution 处理项目执行动作与只读投影。
	ProjectExecution *ProjectExecutionHandler
	// RequirementProgress 处理需求进度只读查询。
	RequirementProgress *RequirementProgressHandler
}

// NewHandlers 构造类型化 Handler 集合。
//
// 依赖缺失时仍然返回处理器：请求会由路由运行时的前置检查给出 503，而不是 404 或
// 伪造的空结果。
func NewHandlers(deps Deps) Handlers {
	return Handlers{
		Role:              newRoleHandler(deps.Roles),
		Project:           &ProjectHandler{projects: deps.Projects},
		Host:              &HostHandler{hosts: deps.Hosts},
		Task:              &TaskHandler{tasks: deps.Tasks},
		TaskLaunch:        &TaskLaunchHandler{launch: deps.TaskLaunch},
		TaskRetry:         &TaskRetryHandler{service: deps.TaskRetry},
		CodeSave:          &CodeSaveHandler{queries: deps.CodeSaveQueries},
		CodeSaveVerify:    &CodeSaveVerifyHandler{containers: deps.Containers},
		ResumeEligibility: &ResumeEligibilityHandler{eligibility: deps.ResumeEligibility},
		TaskContainer:     &TaskContainerHandler{service: deps.TaskContainers},
		StepExecution:     &StepExecutionHandler{executor: deps.StepExecutor},
		StepWorkflow:      &StepWorkflowHandler{workflow: deps.StepWorkflow},
		Validation:        &ValidationHandler{service: deps.Validation},
		CodeInitialize:    &CodeInitializeHandler{service: deps.CodeInitialize},
		Workflow:          &WorkflowHandler{workflow: deps.Workflow},
		EventStream:       &EventStreamHandler{history: deps.History},
		Health:            &HealthHandler{health: deps.Health},
		SystemInfo:        &SystemInfoHandler{systemInfo: deps.SystemInfo},
		Settings:          &SettingsHandler{config: deps.RuntimeConfig},
		Overview:          &OverviewHandler{overview: deps.Overview},
		History:           &HistoryHandler{history: deps.History},
		ExecutionRecord:   &ExecutionRecordHandler{records: deps.ExecutionRecords},
		EnvironmentQuery: &EnvironmentQueryHandler{
			queries: deps.Environments,
			builds:  deps.EnvironmentBuilds,
		},
		EnvironmentWrite: &EnvironmentWriteHandler{writer: deps.EnvironmentWrites},
		EnvironmentBuild: &EnvironmentBuildHandler{
			writer: deps.EnvironmentWrites,
			builds: deps.EnvironmentBuilds,
		},
		PlanningSession:     &PlanningSessionHandler{sessions: deps.PlanningSessions},
		PlanningAnalysis:    &PlanningAnalysisHandler{sessions: deps.PlanningSessions, analysis: deps.PlanningAnalysis},
		PlanningRuntime:     &PlanningRuntimeHandler{sessions: deps.PlanningSessions, runtime: deps.PlanningRuntime},
		Requirement:         &RequirementHandler{service: deps.Requirement},
		ProjectExecution:    &ProjectExecutionHandler{execution: deps.ProjectExecution},
		RequirementProgress: &RequirementProgressHandler{requirements: deps.Requirement},
	}
}
