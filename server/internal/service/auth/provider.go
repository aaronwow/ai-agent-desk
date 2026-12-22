package auth

import "context"

// ExternalIdentity 是登录来源确认过的身份。
type ExternalIdentity struct {
	Provider string
	// Subject 是来源内不变的编号，不用邮箱，邮箱会改也可能被转让。
	Subject string
	Email   string
	Name    string
}

// RedirectProvider 是单点登录的接入点。接 Google、Microsoft 或 ERP 时实现它并在 New 中登记，
// 回调处理调用 Exchange 后交给 SignIn，其余代码不用改。第一阶段没有实现任何真实来源。
type RedirectProvider interface {
	Name() string
	// AuthorizeURL 返回登录页地址。state 防止跨站伪造，verifier 用于 PKCE。
	AuthorizeURL(state, verifier string) string
	// Exchange 校验回调并返回身份，必须核对签发方、受众和域名限制。
	Exchange(ctx context.Context, code, verifier string) (ExternalIdentity, error)
}
