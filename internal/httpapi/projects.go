package httpapi

import (
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/domain"
)

// 项目接口路径。
const (
	// PathProjects 是项目集合路径。
	PathProjects = APIPrefix + "/projects"
)

// ProjectResponse 是项目的对外表示。
//
// 项目只包含非机密元数据：仓库地址在写入前已经剥离凭据，响应里也不会出现 Token、
// 私钥或密码。
type ProjectResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// RepositoryURL 是已脱敏的仓库地址。
	RepositoryURL string `json:"repository_url"`
	// BaseBranch 是规范化后的基础分支名。
	BaseBranch string `json:"base_branch"`
	// Environment 是语言环境名称。
	Environment string `json:"environment"`
	// EnvironmentVersion 是锁定的环境版本标签，缺省表示使用当前可用版本。
	EnvironmentVersion string `json:"environment_version,omitempty"`
	// Caches 是允许挂载的缓存类型。
	Caches []string `json:"caches"`
	// WorkDir 是生效的容器内项目工作目录。
	WorkDir string `json:"work_dir"`
	// DefaultHostID 是项目默认执行节点标识；null 表示没有默认执行节点。
	//
	// 未设置与"某个真实节点标识"必须可区分，因此这里使用指针而不是空字符串；
	// 该字段只是配置偏好，不代表节点当前可用或已通过环境预检。
	DefaultHostID *string `json:"default_host_id"`
	// CreatedAt 是项目创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 是项目最后更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// ProjectListResponse 是项目列表响应。
//
// 项目数量有限，不需要分页；响应固定使用 records 包装，与角色、执行节点列表一致。
type ProjectListResponse struct {
	Records []ProjectResponse `json:"records"`
	Total   int               `json:"total"`
}

// CreateProjectRequest 是新增项目的请求体。
//
// 客户端不能指定创建时间、更新时间或删除标记：这些字段一律由服务端写入。
type CreateProjectRequest struct {
	// ID 是项目标识，必填；它同时是缓存共享范围键与远程管理工作目录名。
	ID string `json:"id"`
	// Name 是项目名称，必填。
	Name string `json:"name"`
	// RepositoryURL 是仓库地址，必填；内嵌凭据的地址被拒绝。
	RepositoryURL string `json:"repository_url"`
	// BaseBranch 是基础分支，必填。
	BaseBranch string `json:"base_branch"`
	// Environment 是语言环境名称，必填。
	Environment string `json:"environment"`
	// EnvironmentVersion 是锁定的环境版本标签，可空。
	EnvironmentVersion string `json:"environment_version"`
	// Caches 是允许挂载的缓存类型。
	Caches []string `json:"caches"`
	// WorkDir 是容器内项目工作目录，空值使用默认目录。
	WorkDir string `json:"work_dir"`
	// DefaultHostID 是默认执行节点标识，可空；省略或空字符串表示不设置默认节点。
	//
	// 给出时必须指向存在且未被逻辑删除的执行节点，否则返回 400；服务端不会把不存在
	// 的标识写进项目配置，也不会替调用方挑选一个节点。
	DefaultHostID string `json:"default_host_id"`
}

// UpdateProjectRequest 是修改项目的请求体。
//
// 与执行节点不同，这里不做"nil 表示不修改"的部分更新：项目配置是一个整体，部分
// 更新会让调用方难以判断某次修改后缓存与目录到底是什么。标识不在请求体中，项目
// 标识不可修改。
type UpdateProjectRequest struct {
	Name               string   `json:"name"`
	RepositoryURL      string   `json:"repository_url"`
	BaseBranch         string   `json:"base_branch"`
	Environment        string   `json:"environment"`
	EnvironmentVersion string   `json:"environment_version"`
	Caches             []string `json:"caches"`
	WorkDir            string   `json:"work_dir"`
	// DefaultHostID 是默认执行节点标识。
	//
	// 更新是整体替换：省略该字段与传空字符串都表示清除默认节点，服务端不会保留
	// 更新前的旧节点。给出新的节点标识时必须指向存在且未被逻辑删除的执行节点；
	// 与项目当前已保存的取值相同则原样保留，使节点下线后项目仍可编辑其它配置。
	DefaultHostID string `json:"default_host_id"`
}

// projectResponse 把领域项目转换为对外表示。
func projectResponse(project domain.Project) ProjectResponse {
	caches := project.Caches
	if caches == nil {
		caches = []string{}
	}
	return ProjectResponse{
		ID:                 project.ID,
		Name:               project.Name,
		RepositoryURL:      project.RepositoryURL,
		BaseBranch:         project.NormalizedBaseBranch(),
		Environment:        project.Environment.Name,
		EnvironmentVersion: project.EnvironmentVersion,
		Caches:             caches,
		WorkDir:            project.EffectiveWorkDir(),
		// 没有默认执行节点时输出 null：客户端必须能区分"未设置"与某个真实节点标识。
		DefaultHostID: optionalTrimmed(project.DefaultHostID),
		CreatedAt:     project.CreatedAt,
		UpdatedAt:     project.UpdatedAt,
	}
}

// optionalTrimmed 把可空文本转换为 JSON 可表达的指针：空白视为未设置。
//
// 用于必须区分"没有值"与"某个真实取值"的字段，避免用空字符串冒充真实标识。
func optionalTrimmed(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
