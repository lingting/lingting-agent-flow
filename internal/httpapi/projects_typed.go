package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathProject 是单个项目路径。
const PathProject = PathProjects + "/" + matchProjectID

// ProjectHandler 提供项目管理的类型化接口。
//
// 它只做协议转换：凭据剥离、字段校验与逻辑删除全部由 app.ProjectService 承担。
type ProjectHandler struct {
	// projects 为空时这些路径任何方法都先返回 503。
	projects *app.ProjectService
}

// List 处理项目集合查询。
//
// @api GET PathProjects
func (h *ProjectHandler) List(ctx context.Context) (apikit.Success[ProjectListResponse], error) {
	projects, err := h.projects.List(ctx)
	if err != nil {
		return apikit.Success[ProjectListResponse]{}, err
	}
	records := make([]ProjectResponse, 0, len(projects))
	for _, project := range projects {
		records = append(records, projectResponse(project))
	}
	return apikit.NewSuccess(ProjectListResponse{Records: records, Total: len(records)}), nil
}

// Create 处理项目创建。
//
// @api POST PathProjects
//
// 客户端不能指定创建时间、更新时间或删除标记：这些字段一律由服务端写入。
func (h *ProjectHandler) Create(
	ctx context.Context,
	body apikit.Body[CreateProjectRequest],
) (apikit.Created[ProjectResponse], error) {
	request := body.Value()
	project, err := h.projects.Create(ctx, app.CreateProjectRequest{
		ID:                 request.ID,
		Name:               request.Name,
		RepositoryURL:      request.RepositoryURL,
		BaseBranch:         request.BaseBranch,
		Environment:        request.Environment,
		EnvironmentVersion: request.EnvironmentVersion,
		Caches:             request.Caches,
		WorkDir:            request.WorkDir,
		DefaultHostID:      request.DefaultHostID,
	})
	if err != nil {
		return apikit.Created[ProjectResponse]{}, err
	}
	return apikit.NewCreated(projectResponse(project)), nil
}

// Detail 处理单个项目查询。
//
// @api GET PathProject
func (h *ProjectHandler) Detail(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.Success[ProjectResponse], error) {
	project, err := h.projects.Get(ctx, projectID.Value())
	if err != nil {
		return apikit.Success[ProjectResponse]{}, err
	}
	return apikit.NewSuccess(projectResponse(project)), nil
}

// Update 处理项目整体更新。
//
// @api PUT PathProject
//
// 与执行节点不同，这里不做"nil 表示不修改"的部分更新：项目配置是一个整体。
func (h *ProjectHandler) Update(
	ctx context.Context,
	projectID apikit.Path[string],
	body apikit.Body[UpdateProjectRequest],
) (apikit.Success[ProjectResponse], error) {
	request := body.Value()
	project, err := h.projects.Update(ctx, projectID.Value(), app.UpdateProjectRequest{
		Name:               request.Name,
		RepositoryURL:      request.RepositoryURL,
		BaseBranch:         request.BaseBranch,
		Environment:        request.Environment,
		EnvironmentVersion: request.EnvironmentVersion,
		Caches:             request.Caches,
		WorkDir:            request.WorkDir,
		DefaultHostID:      request.DefaultHostID,
	})
	if err != nil {
		return apikit.Success[ProjectResponse]{}, err
	}
	return apikit.NewSuccess(projectResponse(project)), nil
}

// Delete 处理项目逻辑删除。
//
// @api DELETE PathProject
//
// 删除是逻辑删除；成功时返回 204，历史任务配置不会因此改变。
func (h *ProjectHandler) Delete(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.NoContent, error) {
	if err := h.projects.Delete(ctx, projectID.Value()); err != nil {
		return apikit.NoContent{}, err
	}
	return apikit.NoContent{}, nil
}

// Availability 报告项目接口的依赖可用性。
func (h *ProjectHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.projects != nil,
		Message:   "项目服务未初始化",
	}
}
