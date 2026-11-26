package kube

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// Error is an error with a message for the user and the original detail
// for the expandable part of an error state.
type Error struct {
	Message string
	Detail  string
	Code    int32
}

func (e *Error) Error() string { return e.Message }

// FriendlyError turns client-go and network errors into a short Chinese
// message while keeping the original text as Detail.
func FriendlyError(err error) error {
	if err == nil {
		return nil
	}
	var ke *Error
	if errors.As(err, &ke) {
		return ke
	}
	if errors.Is(err, context.Canceled) {
		return &Error{Message: "操作已取消", Detail: err.Error()}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Message: "连接 API Server 超时，请检查网络、VPN 或代理", Detail: err.Error()}
	}
	if status := apierrors.APIStatus(nil); errors.As(err, &status) {
		s := status.Status()
		switch {
		case apierrors.IsUnauthorized(err):
			return &Error{Message: "凭据无效或已过期，请重新导入 kubeconfig", Detail: s.Message, Code: s.Code}
		case apierrors.IsForbidden(err):
			return &Error{Message: "当前账号没有权限执行此操作", Detail: s.Message, Code: s.Code}
		case apierrors.IsNotFound(err):
			return &Error{Message: "资源不存在或已被删除", Detail: s.Message, Code: s.Code}
		case apierrors.IsConflict(err):
			return &Error{Message: "资源已被其他人修改，请刷新后重试", Detail: s.Message, Code: s.Code}
		case apierrors.IsInvalid(err):
			return &Error{Message: "配置未通过服务端校验", Detail: s.Message, Code: s.Code}
		case apierrors.IsTooManyRequests(err):
			return &Error{Message: "API Server 请求过于频繁，请稍后重试", Detail: s.Message, Code: s.Code}
		case apierrors.IsServiceUnavailable(err):
			return &Error{Message: "API Server 暂时不可用", Detail: s.Message, Code: s.Code}
		default:
			if s.Message != "" {
				return &Error{Message: s.Message, Detail: fmt.Sprintf("%s (HTTP %d)", s.Reason, s.Code), Code: s.Code}
			}
		}
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return &Error{Message: "连接 API Server 超时，请检查网络、VPN 或代理", Detail: err.Error()}
		}
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "tls") || strings.Contains(msg, "certificate"):
		return &Error{Message: "TLS 握手失败，请检查证书、网络或代理", Detail: err.Error()}
	case strings.Contains(msg, "connection refused"):
		return &Error{Message: "API Server 拒绝连接，请检查地址和端口", Detail: err.Error()}
	case strings.Contains(msg, "no such host"):
		return &Error{Message: "无法解析 API Server 地址", Detail: err.Error()}
	case strings.Contains(msg, "unexpected eof") || strings.HasSuffix(msg, "eof"):
		return &Error{Message: "API Server 连接被断开，请检查 VPN 或代理", Detail: err.Error()}
	case strings.Contains(msg, "connect: network is unreachable"):
		return &Error{Message: "网络不可达，请检查 VPN 或网络设置", Detail: err.Error()}
	case strings.Contains(msg, "x509"):
		return &Error{Message: "证书校验失败，请检查 kubeconfig 的 CA 配置", Detail: err.Error()}
	}
	return &Error{Message: err.Error(), Detail: fmt.Sprintf("%T", err)}
}

// ErrorDetail returns the original detail of a wrapped error, if any.
func ErrorDetail(err error) string {
	var ke *Error
	if errors.As(err, &ke) {
		return ke.Detail
	}
	if err != nil {
		return err.Error()
	}
	return ""
}
