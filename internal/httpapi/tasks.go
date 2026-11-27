package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
)

// 任务管理接口路径。
const (
	// PathTasks 是任务集合路径。
	PathTasks = APIPrefix + "/tasks"
	// cancelSegment 是取消动作的子路径段。
	cancelSegment = "cancel"
)

// maxTaskRequestBytes 是任务请求体的最大字节数。
//
// 任务描述有长度上限，请求体限制防止超大请求占用内存。
const maxTaskRequestBytes = 64 << 10

// TaskResponse 是任务的对外表示。
//
// 只暴露管理 API 需要的字段：执行期内部字段（执行权登记、幂等键、容器关联等）不对外
// 输出，避免把尚未稳定的执行模型固化进管理接口。
type TaskResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
	// StatusTerminal 表示任务是否处于终态，前端据此区分"已结束执行"与"可重试"。
	StatusTerminal bool `json:"status_terminal"`
	// StatusFinished 表示任务是否已停止执行，前端据此决定取消与删除是否可用。
	//
	// 它与 StatusTerminal 的差别在 failed：失败任务可以显式重试，因此不是终态，
	// 但它的执行已经停止，管理接口允许删除、拒绝再次取消。
	StatusFinished bool `json:"status_finished"`
	// FinalResult 是任务的最终结论。
	//
	// 它与 Status 不同：状态表达"处在哪个业务阶段"，结论表达"这次执行的结果是什么"。
	// 两者都可能为空，缺失时不得由状态推断结论。
	FinalResult string `json:"final_result,omitempty"`
	// Closeout 是派生的收尾闭环结论：confirmed / pending / unconfirmed /
	// inconsistent / cancelled。
	//
	// 它解决的是一个真实问题：任务状态可能是 completed（成功终态的写入先于执行记录
	// 的收尾写入），而执行记录仍是 recovery_required。此时调用方不能把该任务当作
	// 确定成功，必须依据这个字段判断。
	Closeout string `json:"closeout"`
	// CloseoutSummary 是收尾闭环结论的可读说明。
	CloseoutSummary string `json:"closeout_summary,omitempty"`
	// ProjectID 是关联项目标识；历史任务可能为空字符串。
	ProjectID         string     `json:"project_id"`
	CancelRequested   bool       `json:"cancel_requested"`
	CancelRequestedAt *time.Time `json:"cancel_requested_at,omitempty"`
	// Error 是失败原因摘要，只在存在时输出。
	Error      string     `json:"error,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// TaskListResponse 是任务列表的分页响应。
type TaskListResponse struct {
	// Records 是当前页的任务。
	Records []TaskResponse `json:"records"`
	// Total 是满足筛选条件的总记录数。
	Total int `json:"total"`
	// Current 是当前页号。
	Current int `json:"current"`
	// Size 是页大小。
	Size int `json:"size"`
}

// CreateTaskRequest 是创建任务的请求体。
//
// 名称与描述必填；其余字段沿用执行型配置，与 CLI 的建任务参数一致。
// 客户端不能指定状态、创建时间、开始时间或完成时间。
type CreateTaskRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// ProjectID 是关联项目标识，必填；标识必须指向真实存在且未删除的项目。
	ProjectID string `json:"project_id"`
	Priority  string `json:"priority"`
	HostID    string `json:"host_id"`
	// RepositoryURL 是仓库地址。
	RepositoryURL string `json:"repository_url"`
	// BaseBranch 是基础分支。
	BaseBranch         string   `json:"base_branch"`
	Environment        string   `json:"environment"`
	EnvironmentVersion string   `json:"environment_version"`
	Caches             []string `json:"caches"`
	WorkDir            string   `json:"work_dir"`
	// Commands 是必需验证命令，形式为「名称=可执行文件 参数...」。
	Commands []string `json:"commands"`
	// AcceptanceCriteria 是任务级验收条件。
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// MaxAttempts 是尝试次数上限。
	MaxAttempts       int  `json:"max_attempts"`
	RetryTimeout      bool `json:"retry_timeout"`
	RetryVerification bool `json:"retry_verification"`
	RetryNetwork      bool `json:"retry_network"`
	RetryWaitSeconds  int  `json:"retry_wait_seconds"`
	// MergeAfterPush 表示推送成功后合并基础分支，默认关闭。
	MergeAfterPush             bool   `json:"merge_after_push"`
	PlannerRoleID              string `json:"planner_role_id"`
	DeveloperRoleID            string `json:"developer_role_id"`
	ValidatorRoleID            string `json:"validator_role_id"`
	MaxPlanSteps               int    `json:"max_plan_steps"`
	AgentTimeoutSeconds        int    `json:"agent_timeout_seconds"`
	VerificationTimeoutSeconds int    `json:"verification_timeout_seconds"`
	// IdempotencyKey 是幂等键，重复提交不会创建第二个任务。
	IdempotencyKey string `json:"idempotency_key"`
}

// taskResponse 把领域任务转换为对外表示。
func taskResponse(task domain.Task, name, description string) TaskResponse {
	return taskResponseWithCloseout(task, name, description, domain.TaskCloseoutUnconfirmed)
}

// taskResponseWithCloseout 把领域任务与派生的收尾结论一起转换为对外表示。
func taskResponseWithCloseout(
	task domain.Task,
	name, description string,
	closeout domain.TaskCloseoutState,
) TaskResponse {
	return TaskResponse{
		ID:                task.ID.String(),
		Name:              name,
		Description:       description,
		Status:            string(task.Status),
		StatusTerminal:    task.Status.IsTerminal(),
		StatusFinished:    task.Status.IsFinished(),
		FinalResult:       string(task.FinalResult),
		Closeout:          closeout.String(),
		CloseoutSummary:   closeout.Summary(),
		ProjectID:         task.Config.ProjectID,
		CancelRequested:   task.CancelRequested,
		CancelRequestedAt: task.CancelRequestedAt,
		Error:             task.FailureSummary,
		CreatedAt:         task.CreatedAt,
		UpdatedAt:         task.UpdatedAt,
		StartedAt:         task.StartedAt,
		FinishedAt:        task.FinishedAt,
	}
}

// toAppRequest 把请求体转换为应用层请求。
//
// 只做字段搬运与格式转换：名称、描述、项目标识的合法性由应用层统一校验。
func (b CreateTaskRequest) toAppRequest() (app.CreateTaskFromAPIRequest, error) {
	commands, err := parseVerificationCommands(b.Commands)
	if err != nil {
		return app.CreateTaskFromAPIRequest{}, err
	}
	return app.CreateTaskFromAPIRequest{
		Name:               b.Name,
		Description:        b.Description,
		ProjectID:          b.ProjectID,
		Priority:           domain.Priority(strings.TrimSpace(b.Priority)),
		HostID:             b.HostID,
		RepositoryURL:      b.RepositoryURL,
		BaseBranch:         b.BaseBranch,
		Environment:        b.Environment,
		EnvironmentVersion: b.EnvironmentVersion,
		Caches:             b.Caches,
		WorkDir:            b.WorkDir,
		Verification: domain.VerificationSpec{
			Commands:           commands,
			AcceptanceCriteria: b.AcceptanceCriteria,
		},
		Retry: domain.RetryConfig{
			MaxAttempts:       b.MaxAttempts,
			RetryTimeout:      b.RetryTimeout,
			RetryVerification: b.RetryVerification,
			RetryNetwork:      b.RetryNetwork,
			WaitSeconds:       b.RetryWaitSeconds,
		},
		MergeAfterPush:             b.MergeAfterPush,
		PlannerRoleID:              b.PlannerRoleID,
		DeveloperRoleID:            b.DeveloperRoleID,
		ValidatorRoleID:            b.ValidatorRoleID,
		MaxPlanSteps:               b.MaxPlanSteps,
		AgentTimeoutSeconds:        b.AgentTimeoutSeconds,
		VerificationTimeoutSeconds: b.VerificationTimeoutSeconds,
		IdempotencyKey:             b.IdempotencyKey,
	}, nil
}

// parseVerificationCommands 解析「名称=可执行文件 参数...」形式的命令声明。
//
// 命令与参数逐项传给容器执行层，不经过 shell 解释。
func parseVerificationCommands(raw []string) ([]domain.VerificationCommand, error) {
	commands := make([]domain.VerificationCommand, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			return nil, errors.Join(app.ErrTaskInvalidInput, errors.New("验证命令不能为空"))
		}
		name, body, ok := strings.Cut(trimmed, "=")
		if !ok {
			return nil, errors.Join(
				app.ErrTaskInvalidInput,
				errors.New("验证命令缺少名称，请使用「名称=可执行文件 参数...」形式: "+trimmed),
			)
		}
		fields := strings.Fields(body)
		if len(fields) == 0 {
			return nil, errors.Join(
				app.ErrTaskInvalidInput,
				errors.New("验证命令缺少可执行文件: "+trimmed),
			)
		}
		commands = append(commands, domain.VerificationCommand{
			Name:     strings.TrimSpace(name),
			Command:  fields[0],
			Args:     fields[1:],
			Required: true,
		})
	}
	return commands, nil
}

// decodeJSONBodyWithLimit 解析请求体 JSON，并把请求体大小限制在 limit 字节内。
//
// 未知字段一律拒绝：请求体只允许包含调用方确实可以修改的字段。
func decodeJSONBodyWithLimit(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	target any,
	limit int64,
) bool {
	limited := http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(limited)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		message := "请求体不是合法的 JSON"
		if errors.Is(err, io.EOF) {
			message = "请求体不能为空"
		}
		writeError(w, r, logger, http.StatusBadRequest, CodeInvalidRequest, message)
		return false
	}
	// 请求体只能包含一个 JSON 对象，多余内容视为格式错误。
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(
			w,
			r,
			logger,
			http.StatusBadRequest,
			CodeInvalidRequest,
			"请求体只能包含一个 JSON 对象",
		)
		return false
	}
	return true
}
