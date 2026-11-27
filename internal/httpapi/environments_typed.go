package httpapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 环境接口路径。
//
// 环境引用由两个路径段（type 与 name）表达，不使用 domain.EnvironmentRef.Label() 的
// "type/name" 单段形式：斜杠在 URL 中是路径分隔符，把它当作单一路径段会依赖隐式的
// 转义解码规则。
const (
	// PathEnvironmentInit 是环境工作空间初始化路径。
	PathEnvironmentInit = PathEnvironments + "/" + environmentInitSegment
	// PathEnvironment 是单个环境路径。
	PathEnvironment = PathEnvironments + "/" + matchEnvType + "/" + matchEnvName
	// PathEnvironmentVersions 是环境版本集合路径。
	PathEnvironmentVersions = PathEnvironment + "/" + environmentVersionsSegment
	// PathEnvironmentBuild 是触发环境构建路径。
	PathEnvironmentBuild = PathEnvironment + "/" + environmentBuildSegment
	// PathEnvironmentVersion 是单个环境版本路径。
	PathEnvironmentVersion = PathEnvironmentVersions + "/" + matchEnvVersion
	// PathEnvironmentDockerfile 是版本 Dockerfile 读取路径。
	PathEnvironmentDockerfile = PathEnvironmentVersion + "/" + environmentDockerfileSegment
	// PathEnvironmentBuildLog 是版本构建日志读取路径。
	PathEnvironmentBuildLog = PathEnvironmentVersion + "/" + environmentBuildLogSegment
	// PathEnvironmentBuildStatus 是版本构建状态查询路径。
	PathEnvironmentBuildStatus = PathEnvironmentVersion + "/" + environmentBuildStatusSegment
)

// EnvironmentQuery 是环境查询接口的节点定位参数。
//
// host_id 必填：缺少它无法确定要查询哪台机器上的环境，因此按参数错误返回 400，
// 而不是隐式回退到默认节点。
type EnvironmentQuery struct {
	// HostID 是目标执行节点标识。
	HostID string `query:"host_id"`
}

// EnvironmentQueryHandler 提供环境的只读查询接口。
//
// 它只读取持久化的环境与版本元数据：不建立远程会话，也不会触发构建或初始化。
type EnvironmentQueryHandler struct {
	// queries 为空时这些路径任何方法都先返回 503。
	queries *app.EnvironmentQueryService
	// builds 提供"本服务是否有在途构建"的查询；为空时构建状态里的 in_progress 恒为
	// false，不影响读取真实构建结论。
	builds EnvironmentBuilder
}

// List 处理环境集合查询。
//
// @api GET PathEnvironments
func (h *EnvironmentQueryHandler) List(
	ctx context.Context,
	query apikit.Query[EnvironmentQuery],
) (apikit.Success[EnvironmentListResponse], error) {
	hostID, err := environmentHostID(query.Value())
	if err != nil {
		return apikit.Success[EnvironmentListResponse]{}, err
	}
	summaries, err := h.queries.List(ctx, app.ListRequest{MachineID: hostID})
	if err != nil {
		return apikit.Success[EnvironmentListResponse]{}, err
	}
	records := make([]EnvironmentResponse, 0, len(summaries))
	for _, summary := range summaries {
		records = append(records, environmentResponse(summary))
	}
	return apikit.NewSuccess(EnvironmentListResponse{Records: records, Total: len(records)}), nil
}

// Detail 处理单个环境查询。
//
// @api GET PathEnvironment
func (h *EnvironmentQueryHandler) Detail(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	query apikit.Query[EnvironmentQuery],
) (apikit.Success[EnvironmentResponse], error) {
	ref, err := environmentRef(environmentType.Value(), environmentName.Value())
	if err != nil {
		return apikit.Success[EnvironmentResponse]{}, err
	}
	hostID, err := environmentHostID(query.Value())
	if err != nil {
		return apikit.Success[EnvironmentResponse]{}, err
	}
	summary, err := h.queries.Get(ctx, app.GetRequest{MachineID: hostID, Ref: ref})
	if err != nil {
		return apikit.Success[EnvironmentResponse]{}, err
	}
	return apikit.NewSuccess(environmentResponse(summary)), nil
}

// Version 处理单个环境版本查询。
//
// @api GET PathEnvironmentVersion
func (h *EnvironmentQueryHandler) Version(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	versionNumber apikit.Path[string],
	query apikit.Query[EnvironmentQuery],
) (apikit.Success[EnvironmentVersionResponse], error) {
	ref, number, err := environmentVersionTarget(
		environmentType.Value(),
		environmentName.Value(),
		versionNumber.Value(),
	)
	if err != nil {
		return apikit.Success[EnvironmentVersionResponse]{}, err
	}
	hostID, err := environmentHostID(query.Value())
	if err != nil {
		return apikit.Success[EnvironmentVersionResponse]{}, err
	}
	version, err := h.queries.GetVersion(ctx, app.GetVersionRequest{
		MachineID: hostID,
		Ref:       ref,
		Number:    number,
	})
	if err != nil {
		return apikit.Success[EnvironmentVersionResponse]{}, err
	}
	return apikit.NewSuccess(environmentVersionResponse(version)), nil
}

// BuildStatus 处理指定版本构建状态查询。
//
// @api GET PathEnvironmentBuildStatus
//
// 状态码表达真实结论，不用 200 掩盖失败：成功 200；待构建或构建中 202；构建失败与
// 结果不确定是 500 + 专用结论码，文案取服务端记录的原因；未知取值原样按 202 报告。
func (h *EnvironmentQueryHandler) BuildStatus(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	versionNumber apikit.Path[string],
	query apikit.Query[EnvironmentQuery],
) (apikit.Status[EnvironmentBuildStatusResponse], error) {
	ref, number, err := environmentVersionTarget(
		environmentType.Value(),
		environmentName.Value(),
		versionNumber.Value(),
	)
	if err != nil {
		return apikit.Status[EnvironmentBuildStatusResponse]{}, err
	}
	hostID, err := environmentHostID(query.Value())
	if err != nil {
		return apikit.Status[EnvironmentBuildStatusResponse]{}, err
	}
	version, err := h.queries.GetVersion(ctx, app.GetVersionRequest{
		MachineID: hostID,
		Ref:       ref,
		Number:    number,
	})
	if err != nil {
		return apikit.Status[EnvironmentBuildStatusResponse]{}, err
	}
	payload := EnvironmentBuildStatusResponse{Version: environmentVersionResponse(version)}
	if h.builds != nil {
		if task, running := h.builds.Status(version.HostID, version.Ref); running {
			acceptedAt := task.AcceptedAt
			payload.InProgress = true
			payload.AcceptedAt = &acceptedAt
		}
	}
	switch version.Status {
	case domain.BuildStatusFailed:
		return apikit.Status[EnvironmentBuildStatusResponse]{}, apikit.Concluded(
			apikit.ConclusionEnvironmentBuildFailed,
			buildFailureMessage(version, "构建失败，服务端未记录原因；请查看构建日志"),
			nil,
		)
	case domain.BuildStatusUncertain:
		return apikit.Status[EnvironmentBuildStatusResponse]{}, apikit.Concluded(
			apikit.ConclusionEnvironmentBuildUncertain,
			buildFailureMessage(version, "构建结果无法确认，请显式重新构建"),
			nil,
		)
	case domain.BuildStatusSucceeded:
		return apikit.OK(payload), nil
	default:
		// 待构建、构建中与未知取值都按 202 报告：未知状态不得被猜测成成功或失败。
		return apikit.StatusOf(202, payload), nil
	}
}

// Availability 报告环境查询接口的依赖可用性。
func (h *EnvironmentQueryHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.queries != nil,
		Message:   "环境查询服务未初始化",
	}
}

// EnvironmentWriteHandler 提供环境同步写路径与远程内容读取接口。
//
// 初始化、写入不可覆盖的新版本、读取远程 Dockerfile 与构建日志都由应用层服务承担：
// HTTP 层不建立 SSH 连接、不拼接远程路径、也不调用 Docker。
type EnvironmentWriteHandler struct {
	// writer 为空时这些路径任何方法都先返回 503。
	writer EnvironmentWriter
}

// Init 处理环境工作空间初始化。
//
// @api POST PathEnvironmentInit
func (h *EnvironmentWriteHandler) Init(
	ctx context.Context,
	body apikit.Body[EnvironmentInitRequest],
) (apikit.Success[EnvironmentInitResponse], error) {
	request := body.Value()
	result, err := h.writer.Init(ctx, app.InitOptions{
		MachineID:     strings.TrimSpace(request.HostID),
		WithLanguages: request.WithLanguages,
	})
	if err != nil {
		return apikit.Success[EnvironmentInitResponse]{}, err
	}
	return apikit.NewSuccess(environmentInitResponse(result)), nil
}

// CreateVersion 处理环境版本追加。
//
// @api POST PathEnvironmentVersions
//
// 返回 201 表示写入了新版本；内容与已有成功版本一致时应用层会复用该版本，此时仍返回
// 版本元数据，但版本号不会增加。
func (h *EnvironmentWriteHandler) CreateVersion(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	body apikit.Body[EnvironmentCreateVersionRequest],
) (apikit.Created[EnvironmentVersionResponse], error) {
	ref, err := environmentRef(environmentType.Value(), environmentName.Value())
	if err != nil {
		return apikit.Created[EnvironmentVersionResponse]{}, err
	}
	request, err := body.Value().toAppRequest(ref)
	if err != nil {
		return apikit.Created[EnvironmentVersionResponse]{}, apikit.InvalidRequest(err.Error())
	}
	version, err := h.writer.CreateVersion(ctx, request)
	if err != nil {
		return apikit.Created[EnvironmentVersionResponse]{}, err
	}
	return apikit.NewCreated(environmentVersionResponse(version)), nil
}

// Dockerfile 处理指定版本 Dockerfile 的读取。
//
// @api GET PathEnvironmentDockerfile
func (h *EnvironmentWriteHandler) Dockerfile(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	versionNumber apikit.Path[string],
	query apikit.Query[EnvironmentQuery],
) (apikit.Success[EnvironmentDockerfileResponse], error) {
	ref, number, err := environmentVersionTarget(
		environmentType.Value(),
		environmentName.Value(),
		versionNumber.Value(),
	)
	if err != nil {
		return apikit.Success[EnvironmentDockerfileResponse]{}, err
	}
	hostID, err := environmentHostID(query.Value())
	if err != nil {
		return apikit.Success[EnvironmentDockerfileResponse]{}, err
	}
	content, err := h.writer.ReadDockerfile(ctx, app.ReadDockerfileRequest{
		MachineID:     hostID,
		Ref:           ref,
		VersionNumber: number,
	})
	if err != nil {
		return apikit.Success[EnvironmentDockerfileResponse]{}, err
	}
	return apikit.NewSuccess(EnvironmentDockerfileResponse{
		Type:          content.Version.Ref.Type.String(),
		Name:          content.Version.Ref.Name,
		Version:       content.Version.Label(),
		VersionNumber: content.Version.Number,
		Content:       string(content.Content),
		RemotePath:    content.RemotePath,
	}), nil
}

// BuildLog 处理指定版本构建日志的读取。
//
// @api GET PathEnvironmentBuildLog
//
// 日志位置由服务端从已验证的节点、环境与版本记录推导，请求不接受任何路径参数。
func (h *EnvironmentWriteHandler) BuildLog(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	versionNumber apikit.Path[string],
	query apikit.Query[EnvironmentQuery],
) (apikit.Success[EnvironmentBuildLogResponse], error) {
	ref, number, err := environmentVersionTarget(
		environmentType.Value(),
		environmentName.Value(),
		versionNumber.Value(),
	)
	if err != nil {
		return apikit.Success[EnvironmentBuildLogResponse]{}, err
	}
	hostID, err := environmentHostID(query.Value())
	if err != nil {
		return apikit.Success[EnvironmentBuildLogResponse]{}, err
	}
	log, err := h.writer.ReadBuildLog(ctx, app.ReadBuildLogRequest{
		MachineID:     hostID,
		Ref:           ref,
		VersionNumber: number,
	})
	if err != nil {
		return apikit.Success[EnvironmentBuildLogResponse]{}, err
	}
	return apikit.NewSuccess(EnvironmentBuildLogResponse{
		Type:          log.Version.Ref.Type.String(),
		Name:          log.Version.Ref.Name,
		Version:       log.Version.Label(),
		VersionNumber: log.Version.Number,
		Content:       string(log.Content),
		RemotePath:    log.RemotePath,
	}), nil
}

// Availability 报告环境写路径的依赖可用性。
//
// 缺失时对外错误码是 environment_management_unavailable：调用方据此区分"环境能力
// 未装配"与普通内部错误。
func (h *EnvironmentWriteHandler) Availability() apikit.Availability {
	if h.writer == nil {
		return apikit.UnavailableWithCode(
			apikit.CodeEnvironmentUnavailable,
			"环境管理服务未装配",
		)
	}
	return apikit.Available()
}

// EnvironmentBuildHandler 提供后台环境构建的受理接口。
//
// 受理后构建在后台执行，响应只表达"已受理"，不代表镜像已经构建成功。
type EnvironmentBuildHandler struct {
	// writer 提供环境与版本记录读取，为空时该路径任何方法都先返回 503。
	writer EnvironmentWriter
	// builds 是后台构建入口，为空时该路径任何方法都先返回 503。
	builds EnvironmentBuilder
}

// Build 处理一次后台构建受理。
//
// @api POST PathEnvironmentBuild
//
// 构建在后台执行，响应固定为 202 且 in_progress=true：它只表示"已受理"，构建结论必须
// 通过构建状态接口读取真实记录。
func (h *EnvironmentBuildHandler) Build(
	ctx context.Context,
	environmentType apikit.Path[string],
	environmentName apikit.Path[string],
	body apikit.Body[EnvironmentBuildRequest],
) (apikit.Accepted[EnvironmentBuildResponse], error) {
	ref, err := environmentRef(environmentType.Value(), environmentName.Value())
	if err != nil {
		return apikit.Accepted[EnvironmentBuildResponse]{}, err
	}
	request := body.Value()
	if request.Version < domain.MinEnvironmentVersionNumber ||
		request.Version > domain.MaxEnvironmentVersionNumber {
		return apikit.Accepted[EnvironmentBuildResponse]{}, apikit.InvalidRequest(fmt.Sprintf(
			"version 必须在 %d-%d 之间: %d",
			domain.MinEnvironmentVersionNumber,
			domain.MaxEnvironmentVersionNumber,
			request.Version,
		))
	}
	task, err := h.builds.Submit(ctx, app.BuildRequest{
		MachineID:     strings.TrimSpace(request.HostID),
		Ref:           ref,
		VersionNumber: request.Version,
		NoCache:       request.NoCache,
	})
	if err != nil {
		return apikit.Accepted[EnvironmentBuildResponse]{}, err
	}
	// 版本快照来自应用层受理时读到的真实记录：它只说明"受理的是哪个版本"，
	// 构建结论必须由构建状态接口读取。
	return apikit.NewAccepted(EnvironmentBuildResponse{
		Version:       environmentVersionResponse(task.Version),
		VersionNumber: task.VersionNumber,
		AcceptedAt:    task.AcceptedAt,
		InProgress:    true,
	}), nil
}

// Availability 报告环境构建接口的依赖可用性。
func (h *EnvironmentBuildHandler) Availability() apikit.Availability {
	if h.writer == nil || h.builds == nil {
		return apikit.UnavailableWithCode(
			apikit.CodeEnvironmentUnavailable,
			"环境构建服务未装配",
		)
	}
	return apikit.Available()
}

// environmentHostID 读取并校验 host_id 查询参数。
func environmentHostID(query EnvironmentQuery) (string, error) {
	hostID := strings.TrimSpace(query.HostID)
	if hostID == "" {
		return "", apikit.InvalidRequest("缺少查询参数 host_id")
	}
	return hostID, nil
}

// environmentRef 由路径段构造并校验环境引用。
//
// 环境类型与名称都是业务取值：非法取值按参数错误返回 400，不会被伪装成"接口不存在"。
func environmentRef(environmentType, name string) (domain.EnvironmentRef, error) {
	ref, err := environmentRefFromSegments(environmentType, name)
	if err != nil {
		return domain.EnvironmentRef{}, apikit.InvalidRequest(err.Error())
	}
	return ref, nil
}

// environmentVersionTarget 解析并校验版本相关形状的路径参数。
func environmentVersionTarget(
	environmentType, name, rawVersion string,
) (domain.EnvironmentRef, int, error) {
	ref, err := environmentRef(environmentType, name)
	if err != nil {
		return domain.EnvironmentRef{}, 0, err
	}
	number, err := parseEnvironmentVersionNumber(rawVersion)
	if err != nil {
		return domain.EnvironmentRef{}, 0, apikit.InvalidRequest(err.Error())
	}
	return ref, number, nil
}

// buildFailureMessage 返回构建失败的说明：优先使用服务端记录的原因。
func buildFailureMessage(version domain.EnvironmentVersion, fallback string) string {
	message := strings.TrimSpace(version.ErrorSummary)
	if message == "" {
		message = fallback
	}
	return message
}
