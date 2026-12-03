import { Form, Input, InputNumber, Modal, Space, Switch, Typography } from "antd";
import { useEffect, useMemo, useState } from "react";

import {
  ApiError,
  type CreateHostRequest,
  type HostResponse,
  type UpdateHostRequest,
} from "@agentflow/api";

import { api } from "@/lib/api-client";

/** 表单字段：与接口请求体保持一致 */
type HostFormValues = {
  name?: string;
  host: string;
  port: number;
  username: string;
  workspace_root?: string;
  private_key_path: string;
  enabled?: boolean;
  default?: boolean;
  /** 仅新增时生效：显式信任该机器的主机密钥 */
  trust_host_key?: boolean;
};

/** 默认端口，与 Go 端 domain.DefaultSSHPort 一致 */
const DEFAULT_PORT = 22;

/** 「信任该机器」的说明：勾选只改变信任来源，不关闭主机密钥校验 */
const TRUST_HOST_KEY_HINT =
  "勾选后服务端会先与目标机器完成一次 SSH 握手，把主机密钥记录到该节点：" +
  "协商通过即可建立连接，不要求 known_hosts 中已有该主机。" +
  "该记录成为此节点的唯一判定依据，主机密钥变化时连接会被拒绝。";

/**
 * 把表单值转换为新增请求体，省略空字段。
 *
 * 认证方式固定为无口令私钥，因此请求体不再包含 auth_method。
 */
export function toCreateHostRequest(values: HostFormValues): CreateHostRequest {
  // 请求体字段在 Go 端都是非指针类型：省略与传零值等价，因此显式给出空字符串，
  // 不再靠删除 `undefined` 字段让服务端解码成零值。`id` 留空表示由服务端生成标识。
  return {
    auth_method: "private_key",
    default: values.default ?? false,
    host: values.host.trim(),
    id: "",
    name: values.name?.trim() ?? "",
    port: values.port,
    private_key_path: values.private_key_path.trim(),
    username: values.username.trim(),
    workspace_root: values.workspace_root?.trim() ?? "",
    trust_host_key: values.trust_host_key ?? false,
  };
}

/**
 * 把表单值转换为修改请求体，只保留允许修改的字段。
 *
 * Go 端字段是指针：`null` 表示"不修改该项"。空名称与空工作目录沿用既有语义——
 * 不提交修改，而不是把已保存的值清成空字符串。
 */
export function toUpdateHostRequest(values: HostFormValues): UpdateHostRequest {
  return {
    auth_method: null,
    default: values.default ?? false,
    enabled: values.enabled ?? true,
    host: values.host.trim(),
    name: values.name?.trim() || null,
    port: values.port,
    private_key_path: values.private_key_path.trim(),
    username: values.username.trim(),
    workspace_root: values.workspace_root?.trim() || null,
  };
}

/** 把未知错误转成可读说明，保留服务端返回的业务提示 */
function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.kind === "network") return "无法连接 AgentFlow 服务，请确认服务已启动后重试。";
    if (error.kind === "timeout") return "请求超时，请稍后重试。";
    return error.message;
  }
  return error instanceof Error ? error.message : "未知错误";
}

/** 新增或修改执行节点的弹窗表单 */
export function HostFormModal({
  host,
  onCancel,
  onSaved,
  open,
}: {
  /** 为空表示新增 */
  host?: HostResponse;
  onCancel: () => void;
  onSaved: (host: HostResponse) => void;
  open: boolean;
}) {
  const [form] = Form.useForm<HostFormValues>();
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string>();

  /**
   * 表单初始值。
   *
   * 弹窗开启后表单内容才会挂载（`destroyOnHidden`），在父组件里用 effect 调
   * `setFieldsValue` 的时机早于字段注册，重新打开时会被表单挂载时的初始值覆盖回空。
   * 因此改为按当前记录计算 initialValues，并让表单随记录重新挂载。
   */
  const initialValues = useMemo<HostFormValues>(
    () => ({
      default: host?.is_default ?? false,
      enabled: host?.enabled ?? true,
      host: host?.host ?? "",
      name: host?.name ?? "",
      port: host?.port ?? DEFAULT_PORT,
      private_key_path: host?.private_key_path ?? "",
      trust_host_key: false,
      username: host?.username ?? "",
      workspace_root: host?.workspace_root ?? "",
    }),
    [host],
  );

  useEffect(() => {
    if (!open) return;
    setError(undefined);
  }, [open]);

  const handleSubmit = async () => {
    const values = await form.validateFields();
    setSubmitting(true);
    setError(undefined);
    try {
      const { data } = host
        ? await api.host.update({ hostID: host.id, body: toUpdateHostRequest(values) })
        : await api.host.create({ body: toCreateHostRequest(values) });
      onSaved(data);
    } catch (cause) {
      setError(describeError(cause));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      confirmLoading={submitting}
      destroyOnHidden
      okText={host ? "保存" : "创建"}
      onCancel={onCancel}
      onOk={() => void handleSubmit()}
      open={open}
      title={host ? "修改执行节点" : "新增执行节点"}
    >
      <Form
        form={form}
        initialValues={initialValues}
        key={host?.id ?? "create"}
        layout="vertical"
        preserve={false}
      >
        <Form.Item label="节点名称" name="name">
          <Input placeholder="省略时使用主机地址" />
        </Form.Item>
        <Form.Item
          label="主机地址"
          name="host"
          rules={[{ message: "请填写 IP 地址或主机名", required: true }]}
        >
          <Input placeholder="192.0.2.10 或 build.example.com" />
        </Form.Item>
        <Space size="middle" style={{ display: "flex" }}>
          <Form.Item label="SSH 端口" name="port" style={{ flex: 1 }}>
            <InputNumber max={65535} min={1} style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            label="登录用户名"
            name="username"
            rules={[{ message: "请填写 SSH 登录用户名", required: true }]}
            style={{ flex: 1 }}
          >
            <Input placeholder="deploy" />
          </Form.Item>
        </Space>
        <Form.Item label="远程工作空间" name="workspace_root">
          <Input placeholder="~/.lingting/agentflow（~ 指远程用户 Home）" />
        </Form.Item>
        <Form.Item
          extra="只支持无口令私钥：私钥文件不会被复制或修改，AgentFlow 只保存其路径。"
          label="本机私钥文件路径"
          name="private_key_path"
          rules={[{ message: "必须指定私钥文件路径", required: true }]}
        >
          <Input placeholder="~/.ssh/id_ed25519" />
        </Form.Item>
        {host && (
          <Form.Item label="启用" name="enabled" valuePropName="checked">
            <Switch />
          </Form.Item>
        )}
        {!host && (
          <Form.Item
            extra={TRUST_HOST_KEY_HINT}
            label="信任该机器"
            name="trust_host_key"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
        )}
        <Form.Item label="设为默认节点" name="default" valuePropName="checked">
          <Switch />
        </Form.Item>
        {error && <Typography.Text type="danger">{error}</Typography.Text>}
      </Form>
    </Modal>
  );
}
