package httpapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/docker"
	"github.com/lingting/agentflow/internal/domain"
)

// 环境接口路径。
//
// 路径形状与执行节点接口保持一致：集合路径 + 单资源子路径。环境引用由两个路径段
// （type 与 name）表达，不使用 domain.EnvironmentRef.Label() 的 "type/name" 单段形式：
// 斜杠在 URL 中是路径分隔符，把它当作单一路径段会依赖隐式的转义解码规则。
const (
	// PathEnvironments 是环境集合路径。
	PathEnvironments = APIPrefix + "/environments"
	// environmentInitSegment 是环境工作空间初始化的子路径段。
	environmentInitSegment = "init"
	// environmentVersionsSegment 是版本集合的子路径段。
	environmentVersionsSegment = "versions"
	// environmentBuildSegment 是触发构建的子路径段。
	environmentBuildSegment = "build"
	// environmentDockerfileSegment 是 Dockerfile 读取的子路径段。
	environmentDockerfileSegment = "dockerfile"
	// environmentBuildLogSegment 是构建日志读取的子路径段。
	environmentBuildLogSegment = "build-log"
	// environmentBuildStatusSegment 是构建状态查询的子路径段。
	environmentBuildStatusSegment = "build-status"
)

// EnvironmentWriter 是环境写路径的同步能力集合。
//
// 由 app.EnvironmentService 实现：初始化工作空间、写入不可覆盖的新版本、读取远程
// Dockerfile 与构建日志都由该服务承担。HTTP 层只做协议转换，不建立 SSH 连接、
// 不拼接远程路径、也不调用 Docker。
type EnvironmentWriter interface {
	// Init 初始化远程环境工作空间。
	Init(ctx context.Context, options app.InitOptions) (app.InitResult, error)
	// CreateVersion 写入一个新的不可覆盖的环境版本。
	CreateVersion(
		ctx context.Context,
		request app.CreateVersionRequest,
	) (domain.EnvironmentVersion, error)
	// ReadDockerfile 读取指定版本的 Dockerfile 正文。
	ReadDockerfile(
		ctx context.Context,
		request app.ReadDockerfileRequest,
	) (app.DockerfileContent, error)
	// ReadBuildLog 读取指定版本的构建日志正文。
	ReadBuildLog(ctx context.Context, request app.ReadBuildLogRequest) (app.BuildLog, error)
}

// EnvironmentBuilder 是受理后台环境构建的最小能力。
//
// 由 app.EnvironmentBuildManager 实现：受理后构建在后台执行，响应只表达"已受理"，
// 不代表镜像已经构建成功。
type EnvironmentBuilder interface {
	// Submit 受理一次后台构建。
	Submit(ctx context.Context, request app.BuildRequest) (app.EnvironmentBuildTask, error)
	// Status 报告指定环境当前是否有在途构建。
	Status(
		hostID domain.ID,
		ref domain.EnvironmentRef,
	) (app.EnvironmentBuildTask, bool)
}

// EnvironmentVersionResponse 是环境版本的对外表示。
//
// 只暴露选择与诊断所需的事实：构建状态直接取 domain.BuildStatus 的真实取值，
// Usable 由服务端按与创建容器相同的规则计算，前端不需要（也不允许）从 image_ref
// 或版本号推断可用性。Dockerfile 正文、远程路径与凭据都不出现在响应里。
type EnvironmentVersionResponse struct {
	// Version 是版本标签，例如 v0001。
	Version string `json:"version"`
	// Number 是递增版本号。
	Number int `json:"number"`
	// BuildStatus 是真实构建状态：pending / building / succeeded / failed / uncertain。
	BuildStatus string `json:"build_status"`
	// Usable 表示该版本当前是否可以用于创建容器。
	//
	// 判定依据是构建成功且已记录实际镜像 ID，与任务启动时的准入规则一致。
	Usable bool `json:"usable"`
	// ImageRef 是创建版本时确定的镜像引用，供容器创建使用。
	ImageRef string `json:"image_ref"`
	// ImageID 是构建成功后核实的实际镜像 ID，未构建成功时为空。
	ImageID string `json:"image_id,omitempty"`
	// ParentVersion 是依赖的父基础环境版本标签，基础环境为空。
	ParentVersion string `json:"parent_version,omitempty"`
	// ErrorSummary 是构建失败的可诊断摘要，不包含凭据内容。
	ErrorSummary string `json:"error_summary,omitempty"`
	// CreatedAt 是版本创建时间。
	CreatedAt time.Time `json:"created_at"`
	// BuiltAt 是构建完成时间，未构建成功时为空。
	BuiltAt *time.Time `json:"built_at,omitempty"`
}

// EnvironmentResponse 是单个环境的对外表示。
type EnvironmentResponse struct {
	// Type 是环境类型：base 或 language。
	Type string `json:"type"`
	// Name 是环境名称；基础环境固定为 base。
	Name string `json:"name"`
	// CurrentVersion 是当前可用版本标签，没有可用版本时为空。
	//
	// 它取最后一个构建成功且已核实镜像 ID 的版本，不是最新创建的版本。
	CurrentVersion string `json:"current_version,omitempty"`
	// LatestVersion 是已创建的最大版本标签。
	LatestVersion string `json:"latest_version"`
	// Versions 是该环境的全部版本，按版本号升序排列。
	Versions []EnvironmentVersionResponse `json:"versions"`
}

// EnvironmentListResponse 是环境列表响应。
//
// 环境数量有限，不需要分页；响应仍固定使用 records 包装，与角色和执行节点列表一致。
type EnvironmentListResponse struct {
	Records []EnvironmentResponse `json:"records"`
	Total   int                   `json:"total"`
}

// EnvironmentInitRequest 是环境工作空间初始化的请求体。
type EnvironmentInitRequest struct {
	// HostID 是目标执行节点。
	HostID string `json:"host_id"`
	// WithLanguages 是同时按模板初始化的语言环境名称。
	WithLanguages []string `json:"with_languages,omitempty"`
}

// EnvironmentPreflightResponse 是远程 Docker 预检的对外表示。
type EnvironmentPreflightResponse struct {
	// Ready 表示预检全部通过。
	Ready bool `json:"ready"`
	// ErrorCode 是预检失败的类别，成功时为空。
	ErrorCode string `json:"error_code,omitempty"`
	// Detail 是预检失败的可读说明。
	Detail string `json:"detail,omitempty"`
	// CLIVersion 是远程 Docker CLI 版本。
	CLIVersion string `json:"cli_version,omitempty"`
	// EngineVersion 是远程 Docker Engine 版本。
	EngineVersion string `json:"engine_version,omitempty"`
	// APIVersion 是 Engine 声明的最高 API 版本。
	APIVersion string `json:"api_version,omitempty"`
	// WorkspaceWritable 表示远程工作空间可写。
	WorkspaceWritable bool `json:"workspace_writable"`
	// FreeDiskBytes 是远程工作空间的剩余空间。
	FreeDiskBytes int64 `json:"free_disk_bytes"`
}

// EnvironmentInitResponse 是初始化结果的对外表示。
type EnvironmentInitResponse struct {
	// HostID 是目标执行节点。
	HostID string `json:"host_id"`
	// HostName 是目标执行节点名称。
	HostName string `json:"host_name"`
	// WorkspaceRoot 是解析后的远程工作空间根路径。
	WorkspaceRoot string `json:"workspace_root"`
	// Preflight 是本次预检的真实结果。
	Preflight EnvironmentPreflightResponse `json:"preflight"`
	// Created 是本次新建的远程路径。
	Created []string `json:"created"`
	// Environments 是初始化后存在的环境引用。
	Environments []string `json:"environments"`
}

// EnvironmentContextFileRequest 是构建上下文中的额外文件。
type EnvironmentContextFileRequest struct {
	// Path 是相对构建上下文的路径，服务端会再次规范化与校验。
	Path string `json:"path"`
	// Content 是文件内容。
	Content string `json:"content"`
	// Mode 是文件权限位，省略时使用 0644。
	Mode *uint32 `json:"mode,omitempty"`
}

// EnvironmentCreateVersionRequest 是创建环境版本的请求体。
//
// 提交的永远是"新版本的内容"：历史版本不会被修改，内容与已有成功版本一致时由
// 应用层复用既有版本号。
type EnvironmentCreateVersionRequest struct {
	// HostID 是目标执行节点。
	HostID string `json:"host_id"`
	// Dockerfile 是新版本的 Dockerfile 全文。
	Dockerfile string `json:"dockerfile"`
	// ParentVersion 是语言环境依赖的父基础环境版本标签。
	ParentVersion string `json:"parent_version,omitempty"`
	// ExtraFiles 是构建上下文中的额外文件。
	ExtraFiles []EnvironmentContextFileRequest `json:"extra_files,omitempty"`
}

// EnvironmentBuildRequest 是触发环境构建的请求体。
type EnvironmentBuildRequest struct {
	// HostID 是目标执行节点。
	HostID string `json:"host_id"`
	// Version 是要构建的版本号；必填，不接受"最新版本"的隐式语义。
	Version int `json:"version"`
	// NoCache 表示禁用 Docker 构建缓存。
	NoCache bool `json:"no_cache,omitempty"`
}

// EnvironmentBuildResponse 是受理后台构建的响应。
//
// InProgress 只表示服务端已经受理并在后台执行，不代表构建成功：构建结论必须由
// 构建状态接口返回的真实状态表达。
type EnvironmentBuildResponse struct {
	// Version 是受理时的版本快照，构建状态可能仍是受理前的真实值。
	Version EnvironmentVersionResponse `json:"version"`
	// VersionNumber 是被构建的版本号。
	VersionNumber int `json:"version_number"`
	// AcceptedAt 是服务端受理时间。
	AcceptedAt time.Time `json:"accepted_at"`
	// InProgress 表示构建已在后台执行。
	InProgress bool `json:"in_progress"`
}

// EnvironmentBuildStatusResponse 是构建状态查询的响应。
type EnvironmentBuildStatusResponse struct {
	// Version 是版本元数据，构建状态取自数据库真实记录。
	Version EnvironmentVersionResponse `json:"version"`
	// InProgress 表示本服务当前确实有一个在途构建在执行该环境。
	InProgress bool `json:"in_progress"`
	// AcceptedAt 是在途构建的受理时间，没有在途构建时为空。
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
}

// EnvironmentDockerfileResponse 是 Dockerfile 内容的对外表示。
type EnvironmentDockerfileResponse struct {
	// Type 是环境类型。
	Type string `json:"type"`
	// Name 是环境名称。
	Name string `json:"name"`
	// Version 是版本标签。
	Version string `json:"version"`
	// VersionNumber 是版本号。
	VersionNumber int `json:"version_number"`
	// Content 是 Dockerfile 全文。
	Content string `json:"content"`
	// RemotePath 是 Dockerfile 在远程工作空间中的路径，只用于诊断展示。
	RemotePath string `json:"remote_path"`
}

// EnvironmentBuildLogResponse 是构建日志内容的对外表示。
type EnvironmentBuildLogResponse struct {
	// Type 是环境类型。
	Type string `json:"type"`
	// Name 是环境名称。
	Name string `json:"name"`
	// Version 是版本标签。
	Version string `json:"version"`
	// VersionNumber 是版本号。
	VersionNumber int `json:"version_number"`
	// Content 是构建日志全文。
	Content string `json:"content"`
	// RemotePath 是日志在远程工作空间中的路径，只用于诊断展示。
	RemotePath string `json:"remote_path"`
}

// environmentHandler 处理环境查询与环境管理请求。
func parseEnvironmentVersionNumber(raw string) (int, error) {
	number, err := strconv.Atoi(raw)
	if err != nil {
		return 0, errors.New("版本号必须是整数: " + raw)
	}
	if number < domain.MinEnvironmentVersionNumber || number > domain.MaxEnvironmentVersionNumber {
		return 0, fmt.Errorf(
			"版本号必须在 %d-%d 之间: %d",
			domain.MinEnvironmentVersionNumber,
			domain.MaxEnvironmentVersionNumber,
			number,
		)
	}
	return number, nil
}

// environmentRefFromSegments 由路径段构造环境引用。
//
// 基础环境的名称段固定为 base；语言环境名称经 domain.NewEnvironmentRef 规范化与校验，
// 因此非法名称在这里就被拒绝，不会进入应用层。
func environmentRefFromSegments(environmentType, name string) (domain.EnvironmentRef, error) {
	parsedType, err := domain.ParseEnvironmentType(environmentType)
	if err != nil {
		return domain.EnvironmentRef{}, err
	}
	return domain.NewEnvironmentRef(parsedType, name)
}

// toAppRequest 把创建版本请求转换为应用层输入。
//
// 本地校验只覆盖"不需要远程状态就能判断"的部分：Dockerfile 语法、上下文文件路径与
// 权限位、请求体必填字段。节点归属、父版本可用性与版本号分配仍由应用层决定。
func (b EnvironmentCreateVersionRequest) toAppRequest(
	ref domain.EnvironmentRef,
) (app.CreateVersionRequest, error) {
	hostID := strings.TrimSpace(b.HostID)
	if hostID == "" {
		return app.CreateVersionRequest{}, errors.New("host_id 不能为空")
	}
	dockerfile := []byte(b.Dockerfile)
	if err := docker.ValidateDockerfile(dockerfile); err != nil {
		return app.CreateVersionRequest{}, err
	}
	extra := make([]docker.ContextFile, 0, len(b.ExtraFiles))
	for _, file := range b.ExtraFiles {
		mode := uint32(0o644)
		if file.Mode != nil {
			mode = *file.Mode
		}
		if mode > 0o777 {
			return app.CreateVersionRequest{}, fmt.Errorf(
				"额外文件 %s 的权限位不合法: %o",
				file.Path,
				mode,
			)
		}
		extra = append(extra, docker.ContextFile{
			RelativePath: file.Path,
			Content:      []byte(file.Content),
			Mode:         os.FileMode(mode),
		})
	}
	return app.CreateVersionRequest{
		MachineID:     hostID,
		Ref:           ref,
		Dockerfile:    dockerfile,
		ParentVersion: strings.TrimSpace(b.ParentVersion),
		ExtraFiles:    extra,
	}, nil
}

// environmentInitResponse 把初始化结果转换为对外表示。
func environmentInitResponse(result app.InitResult) EnvironmentInitResponse {
	environments := make([]string, 0, len(result.Environments))
	for _, ref := range result.Environments {
		environments = append(environments, ref.Label())
	}
	created := append([]string(nil), result.Created...)
	return EnvironmentInitResponse{
		HostID:        result.Host.ID.String(),
		HostName:      result.Host.Name,
		WorkspaceRoot: result.WorkspaceRoot,
		Preflight: EnvironmentPreflightResponse{
			Ready:             result.Preflight.Ready(),
			ErrorCode:         result.Preflight.ErrorCode.String(),
			Detail:            result.Preflight.Detail,
			CLIVersion:        result.Preflight.CLIVersion,
			EngineVersion:     result.Preflight.EngineVersion,
			APIVersion:        result.Preflight.APIVersion,
			WorkspaceWritable: result.Preflight.WorkspaceWritable,
			FreeDiskBytes:     result.Preflight.FreeDiskBytes,
		},
		Created:      created,
		Environments: environments,
	}
}

// environmentResponse 把应用层概览转换为对外表示。
func environmentResponse(summary app.EnvironmentSummary) EnvironmentResponse {
	versions := make([]EnvironmentVersionResponse, 0, len(summary.Versions))
	for _, version := range summary.Versions {
		versions = append(versions, environmentVersionResponse(version))
	}
	return EnvironmentResponse{
		Type:           summary.Ref.Type.String(),
		Name:           summary.Ref.Name,
		CurrentVersion: summary.CurrentVersion,
		LatestVersion:  summary.LatestVersion,
		Versions:       versions,
	}
}

// environmentVersionResponse 把领域版本转换为对外表示。
func environmentVersionResponse(version domain.EnvironmentVersion) EnvironmentVersionResponse {
	return EnvironmentVersionResponse{
		Version:       version.Label(),
		Number:        version.Number,
		BuildStatus:   version.Status.String(),
		Usable:        version.Usable(),
		ImageRef:      version.ImageRef,
		ImageID:       version.ImageID,
		ParentVersion: version.ParentVersion,
		ErrorSummary:  version.ErrorSummary,
		CreatedAt:     version.CreatedAt,
		BuiltAt:       version.BuiltAt,
	}
}
