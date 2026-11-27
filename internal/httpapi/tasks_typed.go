package httpapi

import (
	"context"
	"errors"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/internal/storage"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 任务管理路径。
const (
	// PathTask 是单个任务路径。
	PathTask = PathTasks + "/" + matchTaskID
	// PathTaskCancel 是任务取消路径。
	PathTaskCancel = PathTask + "/" + cancelSegment
)

// TaskPageQuery 是任务列表的分页与筛选参数。
//
// 字段是指针，用来区分"未提供"与"提供了 0"：前者取默认值，后者按参数错误拒绝。
type TaskPageQuery struct {
	// Current 是页号，缺省为 1。
	Current *int `query:"current"`
	// Size 是页大小，缺省为服务端默认页大小。
	Size *int `query:"size"`
	// Statuses 是状态筛选，支持重复参数与逗号分隔两种写法。
	Statuses []string `query:"status"`
}

// TaskHandler 提供任务管理的类型化接口。
//
// 它只做协议转换：名称与描述由需求承载，收尾结论与状态判定全部由 app 与 domain 决定。
type TaskHandler struct {
	// tasks 为空时这些路径任何方法都先返回 503。
	tasks *app.TaskService
}

// List 处理任务集合查询。
//
// @api GET PathTasks
func (h *TaskHandler) List(
	ctx context.Context,
	query apikit.Query[TaskPageQuery],
) (apikit.Success[TaskListResponse], error) {
	request, err := taskPageRequest(query.Value())
	if err != nil {
		return apikit.Success[TaskListResponse]{}, err
	}
	page, err := h.tasks.ListTasksForAPI(ctx, request)
	if err != nil {
		return apikit.Success[TaskListResponse]{}, err
	}
	responses, err := h.taskResponses(ctx, page.Tasks)
	if err != nil {
		return apikit.Success[TaskListResponse]{}, err
	}
	return apikit.NewSuccess(TaskListResponse{
		Records: responses,
		Total:   page.Total,
		Current: request.Current,
		Size:    request.Size,
	}), nil
}

// Create 处理任务创建。
//
// @api POST PathTasks
//
// 名称与描述必填；客户端不能指定状态、创建时间、开始时间或完成时间。
func (h *TaskHandler) Create(
	ctx context.Context,
	body apikit.Body[CreateTaskRequest],
) (apikit.Created[TaskResponse], error) {
	request, err := body.Value().toAppRequest()
	if err != nil {
		return apikit.Created[TaskResponse]{}, err
	}
	task, err := h.tasks.CreateTaskFromAPI(ctx, request)
	if err != nil {
		return apikit.Created[TaskResponse]{}, err
	}
	name, description, err := h.taskNameAndDescription(ctx, task)
	if err != nil {
		return apikit.Created[TaskResponse]{}, err
	}
	closeouts, err := h.tasks.TaskCloseoutViews(ctx, []domain.Task{task})
	if err != nil {
		return apikit.Created[TaskResponse]{}, err
	}
	return apikit.NewCreated(taskResponseWithCloseout(task, name, description, closeouts[task.ID])), nil
}

// Detail 处理单个任务查询。
//
// @api GET PathTask
func (h *TaskHandler) Detail(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[TaskResponse], error) {
	task, err := h.tasks.GetTaskForAPI(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[TaskResponse]{}, err
	}
	response, err := h.taskResponseWithDerivedCloseout(ctx, task)
	if err != nil {
		return apikit.Success[TaskResponse]{}, err
	}
	return apikit.NewSuccess(response), nil
}

// Delete 处理任务逻辑删除。
//
// @api DELETE PathTask
//
// 删除是逻辑删除，只标记 deleted_at；成功时返回 204，不返回响应体。
func (h *TaskHandler) Delete(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.NoContent, error) {
	if err := h.tasks.DeleteTask(ctx, taskID.Value()); err != nil {
		return apikit.NoContent{}, err
	}
	return apikit.NoContent{}, nil
}

// Cancel 处理任务取消。
//
// @api POST PathTaskCancel
func (h *TaskHandler) Cancel(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[TaskResponse], error) {
	task, err := h.tasks.CancelTaskForAPI(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[TaskResponse]{}, err
	}
	response, err := h.taskResponseWithDerivedCloseout(ctx, task)
	if err != nil {
		return apikit.Success[TaskResponse]{}, err
	}
	return apikit.NewSuccess(response), nil
}

// Availability 报告任务管理接口的依赖可用性。
func (h *TaskHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.tasks != nil,
		Message:   "任务服务未初始化",
	}
}

// taskResponseWithDerivedCloseout 读取执行记录后转换单个任务表示。
func (h *TaskHandler) taskResponseWithDerivedCloseout(
	ctx context.Context,
	task domain.Task,
) (TaskResponse, error) {
	name, description, err := h.taskNameAndDescription(ctx, task)
	if err != nil {
		return TaskResponse{}, err
	}
	closeouts, err := h.tasks.TaskCloseoutViews(ctx, []domain.Task{task})
	if err != nil {
		return TaskResponse{}, err
	}
	return taskResponseWithCloseout(task, name, description, closeouts[task.ID]), nil
}

// taskNameAndDescription 读取任务对应需求的标题与描述。
//
// 名称与描述由需求承载，任务只保存需求标识；读取失败时返回内部错误，
// 不会用任务标识冒充名称。
func (h *TaskHandler) taskNameAndDescription(
	ctx context.Context,
	task domain.Task,
) (string, string, error) {
	requirement, err := h.tasks.Requirement(ctx, task.RequirementID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return "", "", errors.Join(app.ErrTaskNotFound, err)
		}
		return "", "", err
	}
	return requirement.Title, requirement.Description, nil
}

// taskResponses 批量转换任务表示。
func (h *TaskHandler) taskResponses(
	ctx context.Context,
	tasks []domain.Task,
) ([]TaskResponse, error) {
	closeouts, err := h.tasks.TaskCloseoutViews(ctx, tasks)
	if err != nil {
		return nil, err
	}
	responses := make([]TaskResponse, 0, len(tasks))
	for _, task := range tasks {
		name, description, err := h.taskNameAndDescription(ctx, task)
		if err != nil {
			return nil, err
		}
		responses = append(
			responses,
			taskResponseWithCloseout(task, name, description, closeouts[task.ID]),
		)
	}
	return responses, nil
}

// taskPageRequest 把查询参数转换为应用层分页请求。
//
// 缺省值属于接口语义（`current` 缺省为 1、`size` 缺省为服务端默认页大小），因此在这里
// 补齐；范围校验与文案同样留在这里：适配层只负责"能不能解析成整数"。
func taskPageRequest(query TaskPageQuery) (app.TaskPageRequest, error) {
	request := app.TaskPageRequest{
		Current: 1,
		Size:    app.DefaultTaskPageSize,
	}
	if query.Current != nil {
		if *query.Current <= 0 {
			return app.TaskPageRequest{}, errors.Join(
				app.ErrTaskInvalidInput,
				errors.New("分页参数 current 必须是大于 0 的整数"),
			)
		}
		request.Current = *query.Current
	}
	if query.Size != nil {
		if *query.Size <= 0 {
			return app.TaskPageRequest{}, errors.Join(
				app.ErrTaskInvalidInput,
				errors.New("分页参数 size 必须是大于 0 的整数"),
			)
		}
		request.Size = *query.Size
	}
	for _, status := range query.Statuses {
		request.Statuses = append(request.Statuses, domain.TaskStatus(status))
	}
	return request, nil
}
