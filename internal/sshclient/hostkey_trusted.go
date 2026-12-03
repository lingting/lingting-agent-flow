package sshclient

import (
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// TrustedHostKey 是执行节点记录中已确认信任的主机密钥。
//
// 它表达「用户在 AgentFlow 中显式信任了这台机器的这把密钥」，与 known_hosts 是两种
// 独立的信任来源：字段非空时它成为该节点的唯一判定依据，known_hosts 不参与；
// 字段为空时退回 known_hosts 判定。
type TrustedHostKey struct {
	// Algorithm 是主机密钥算法，例如 ssh-ed25519。
	Algorithm string
	// Fingerprint 是 SHA-256 指纹，形如 SHA256:xxxx。
	Fingerprint string
}

// IsZero 判断是否没有任何已信任的主机密钥。
func (t TrustedHostKey) IsZero() bool {
	return strings.TrimSpace(t.Fingerprint) == ""
}

// Matches 判断给定主机密钥是否与已信任记录一致。
//
// 只比较指纹：算法由服务端协商决定，同一把密钥的算法名不会变化，指纹已经覆盖
// 密钥内容本身。
func (t TrustedHostKey) Matches(key ssh.PublicKey) bool {
	if t.IsZero() || key == nil {
		return false
	}
	return ssh.FingerprintSHA256(key) == strings.TrimSpace(t.Fingerprint)
}

// CheckHostKey 按已信任的主机密钥与 known_hosts 校验服务端提供的主机密钥。
//
// trusted 非空时它是唯一来源：指纹一致返回 VerdictTrusted，不一致返回
// VerdictMismatch 并把已信任记录放进 Trusted；known_hosts 不参与判定。
// trusted 为空时完全等价于 store.Check。两种路径都会执行校验，不存在跳过分支。
func CheckHostKey(
	store HostKeyStore,
	trusted TrustedHostKey,
	host string,
	port int,
	key ssh.PublicKey,
) (HostKeyCheck, error) {
	if trusted.IsZero() {
		return store.Check(host, port, key)
	}
	presented := newHostKeyInfo(host, port, key)
	if key == nil {
		return HostKeyCheck{Verdict: VerdictUnknown, Presented: presented}, fmt.Errorf(
			"sshclient: 服务端未提供主机密钥",
		)
	}
	if trusted.Matches(key) {
		return HostKeyCheck{Verdict: VerdictTrusted, Presented: presented}, nil
	}
	// 已信任记录只保存算法与指纹，没有原始公钥：这里按记录内容构造可展示的条目，
	// 让拒绝原因能给出用户当初确认的那一条。
	trustedInfo := HostKeyInfo{
		Host:        host,
		Port:        port,
		Algorithm:   strings.TrimSpace(trusted.Algorithm),
		Fingerprint: strings.TrimSpace(trusted.Fingerprint),
	}
	return HostKeyCheck{
		Verdict:   VerdictMismatch,
		Presented: presented,
		Trusted:   []HostKeyInfo{trustedInfo},
	}, nil
}
