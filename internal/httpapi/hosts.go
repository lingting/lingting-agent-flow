package httpapi

import (
	"errors"
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
)

// 执行节点接口路径。
const (
	// PathHosts 是执行节点集合路径。
	PathHosts = APIPrefix + "/hosts"
	// hostValidateSegment 是重新校验动作的子路径段。
	hostValidateSegment = "validate"
)

// HostResponse 是执行节点的对外表示。
//
// 校验字段直接来自持久化的节点记录：状态取值与 Go 端 domain.ValidationStatus 一致，
// 不存在第二套对外状态名。凭据相关字段（密码、私钥口令）永远不会出现在响应里。
type HostResponse struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	WorkspaceRoot string `json:"workspace_root"`
	IsDefault     bool   `json:"is_default"`
	Enabled       bool   `json:"enabled"`
	AuthMethod    string `json:"auth_method"`
	// PrivateKeyPath 只暴露本机路径，不包含私钥内容。
	PrivateKeyPath string `json:"private_key_path,omitempty"`
	// HostKeyAlgorithm 是已确认信任的主机密钥算法。
	HostKeyAlgorithm string `json:"host_key_algorithm,omitempty"`
	// HostKeyFingerprint 是已确认信任的主机密钥指纹。
	HostKeyFingerprint string `json:"host_key_fingerprint,omitempty"`
	// HostKeyTrustedAt 是该主机密钥被确认信任的时间，未信任时为空。
	HostKeyTrustedAt *time.Time `json:"host_key_trusted_at,omitempty"`
	// LastConnectStatus 是最近一次连接测试的结果类别。
	LastConnectStatus string `json:"last_connect_status"`
	// ValidationStatus 是环境预检总体状态：checking、normal 或 abnormal。
	ValidationStatus string `json:"validation_status"`
	// ValidationMessage 是最新校验结果的摘要或失败原因。
	ValidationMessage string `json:"validation_message,omitempty"`
	// ValidationDetails 是各项校验的结构化结果。
	ValidationDetails *domain.ValidationDetails `json:"validation_details,omitempty"`
	// ValidationStartedAt 是最近一次校验开始时间。
	ValidationStartedAt *time.Time `json:"validation_started_at,omitempty"`
	// ValidationCompletedAt 是最近一次校验结束时间。
	ValidationCompletedAt *time.Time `json:"validation_completed_at,omitempty"`
	// ValidationGeneration 是校验代次，用于识别结果是否属于当前配置。
	ValidationGeneration int64 `json:"validation_generation"`
	// UsableForRemoteTask 表示当前是否允许用于真实远程任务执行。
	//
	// 该字段由服务端按与后端准入校验相同的规则计算，前端据此禁用操作；
	// 前端状态被篡改也不会绕过后端校验。
	UsableForRemoteTask bool      `json:"usable_for_remote_task"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// HostListResponse 是执行节点列表响应。
//
// 执行节点数量有限，不需要分页；响应仍然固定使用 records 包装，便于后续扩展。
type HostListResponse struct {
	Records []HostResponse `json:"records"`
	Total   int            `json:"total"`
}

// CreateHostRequest 是新增执行节点的请求体。
//
// 客户端不能指定 validation_status、validation_generation 等校验字段：
// 状态一律由服务端设置为 checking 并在后台异步校验。
type CreateHostRequest struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	WorkspaceRoot  string `json:"workspace_root"`
	AuthMethod     string `json:"auth_method"`
	PrivateKeyPath string `json:"private_key_path"`
	Default        bool   `json:"default"`
	// TrustHostKey 表示新增时显式信任该机器的主机密钥。
	//
	// 为 true 时服务端在写库前做一次不认证的 SSH 握手，把服务端主机密钥写入节点的
	// 信任记录；握手失败或 known_hosts 判定为吊销时创建失败。
	TrustHostKey bool `json:"trust_host_key"`
}

// UpdateHostRequest 是修改执行节点的请求体。
//
// 字段为 nil 表示不修改该项，避免把"未指定"与"设置为零值"混为一谈。
// 客户端同样不能指定任何校验字段。
type UpdateHostRequest struct {
	Name           *string `json:"name"`
	Host           *string `json:"host"`
	Port           *int    `json:"port"`
	Username       *string `json:"username"`
	WorkspaceRoot  *string `json:"workspace_root"`
	AuthMethod     *string `json:"auth_method"`
	PrivateKeyPath *string `json:"private_key_path"`
	Enabled        *bool   `json:"enabled"`
	Default        *bool   `json:"default"`
}

// hostResponse 把领域执行节点转换为对外表示。
func hostResponse(host domain.ExecutionHost) HostResponse {
	return HostResponse{
		ID:                    host.ID.String(),
		Name:                  host.Name,
		Host:                  host.Host,
		Port:                  host.Port,
		Username:              host.Username,
		WorkspaceRoot:         host.WorkspaceRoot,
		IsDefault:             host.IsDefault,
		Enabled:               host.Enabled,
		AuthMethod:            host.AuthMethod.String(),
		PrivateKeyPath:        host.PrivateKeyPath,
		HostKeyAlgorithm:      host.HostKeyAlgorithm,
		HostKeyFingerprint:    host.HostKeyFingerprint,
		HostKeyTrustedAt:      host.HostKeyTrustedAt,
		LastConnectStatus:     host.LastConnectStatus.String(),
		ValidationStatus:      host.ValidationStatus.String(),
		ValidationMessage:     host.ValidationMessage,
		ValidationDetails:     host.ValidationDetails,
		ValidationStartedAt:   host.ValidationStartedAt,
		ValidationCompletedAt: host.ValidationCompletedAt,
		ValidationGeneration:  host.ValidationGeneration,
		UsableForRemoteTask:   app.EnsureHostUsableForRemoteTask(host) == nil,
		CreatedAt:             host.CreatedAt,
		UpdatedAt:             host.UpdatedAt,
	}
}

// toAppRequest 把请求体转换为应用层新增请求。
func (b CreateHostRequest) toAppRequest() (app.CreateExecutionHostRequest, error) {
	method := strings.TrimSpace(b.AuthMethod)
	if method == "" {
		// 本版本只支持私钥认证，默认值即私钥。
		method = string(domain.AuthMethodPrivateKey)
	}
	parsed, err := domain.ParseAuthMethod(method)
	if err != nil {
		return app.CreateExecutionHostRequest{}, errors.Join(app.ErrHostInvalidInput, err)
	}
	return app.CreateExecutionHostRequest{
		ID:             b.ID,
		Name:           b.Name,
		Host:           b.Host,
		Port:           b.Port,
		Username:       b.Username,
		WorkspaceRoot:  b.WorkspaceRoot,
		AuthMethod:     parsed,
		PrivateKeyPath: b.PrivateKeyPath,
		Default:        b.Default,
		TrustHostKey:   b.TrustHostKey,
	}, nil
}

// toAppRequest 把请求体转换为应用层更新请求。
func (b UpdateHostRequest) toAppRequest(hostID string) (app.UpdateExecutionHostRequest, error) {
	request := app.UpdateExecutionHostRequest{
		ID:             hostID,
		Name:           b.Name,
		Host:           b.Host,
		Port:           b.Port,
		Username:       b.Username,
		WorkspaceRoot:  b.WorkspaceRoot,
		PrivateKeyPath: b.PrivateKeyPath,
		Enabled:        b.Enabled,
		Default:        b.Default,
	}
	if b.AuthMethod != nil {
		parsed, err := domain.ParseAuthMethod(*b.AuthMethod)
		if err != nil {
			return app.UpdateExecutionHostRequest{}, errors.Join(app.ErrHostInvalidInput, err)
		}
		request.AuthMethod = &parsed
	}
	return request, nil
}
