// Package middleware 是 HTTP 的登录校验、来源校验和统一响应。
package middleware

import (
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/auth"
	"gandi.icu/agent-desk/utility/apperror"
)

const SessionCookie = "agentdesk_session"

type Middleware struct {
	auth         *auth.Service
	allowedHosts []string
	crossOrigin  *http.CrossOriginProtection
}

func New(auth *auth.Service, allowedHosts []string) *Middleware {
	return &Middleware{auth: auth, allowedHosts: allowedHosts, crossOrigin: http.NewCrossOriginProtection()}
}

// Origin 拒绝未知域名和跨站写入。会话放在 Cookie 里，这两项缺一不可。
func (m *Middleware) Origin(request *ghttp.Request) {
	host := request.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if !slices.Contains(m.allowedHosts, host) {
		request.Response.WriteStatus(http.StatusForbidden, "unknown host")
		return
	}
	if err := m.crossOrigin.Check(request.Request); err != nil {
		request.Response.WriteStatus(http.StatusForbidden, "cross-origin request")
		return
	}
	header := request.Response.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "same-origin")
	header.Set("Content-Security-Policy",
		"default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
	request.Middleware.Next()
}

// Session 要求真人已登录。
func (m *Middleware) Session(request *ghttp.Request) {
	token := ""
	if cookie, err := request.Request.Cookie(SessionCookie); err == nil {
		token = cookie.Value
	}
	principal, err := m.auth.Authenticate(request.Context(), token)
	if err != nil {
		request.SetError(err)
		return
	}
	request.SetCtx(access.WithPrincipal(request.Context(), principal))
	request.Middleware.Next()
}

func SetSessionCookie(request *ghttp.Request, token string, expires time.Time) {
	http.SetCookie(request.Response.Writer, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: request.TLS != nil,
	})
}

func ClearSessionCookie(request *ghttp.Request) {
	http.SetCookie(request.Response.Writer, &http.Cookie{
		Name: SessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

type envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// Response 统一为 {code, message, data}。修订冲突时 data 带最新内容，其余失败为 null。
func (m *Middleware) Response(request *ghttp.Request) {
	request.Middleware.Next()
	if request.Response.BufferLength() > 0 || request.Response.BytesWritten() > 0 {
		return
	}
	err := request.GetError()
	if err == nil {
		request.Response.WriteJson(envelope{Code: http.StatusOK, Message: "Success", Data: request.GetHandlerResponse()})
		return
	}
	var (
		code, message = Public(request, err)
		status, known = apperror.HTTPStatus(code)
		data          any
	)
	if !known {
		status = http.StatusInternalServerError
	}
	if code.Code() == apperror.CodeConflict.Code() {
		data = code.Detail()
	}
	// 内部错误已在 Public 记录，正常的业务拒绝不需要框架再写一遍堆栈。
	request.SetError(nil)
	request.Response.WriteHeader(status)
	request.Response.WriteJson(envelope{Code: code.Code(), Message: message, Data: data})
}

// Public 返回可以给调用方看的错误码和文字。内部错误只写日志，不外泄细节。
func Public(request *ghttp.Request, err error) (gcode.Code, string) {
	code := gerror.Code(err)
	if _, known := apperror.HTTPStatus(code); known {
		return code, apperror.Message(err)
	}
	g.Log().Errorf(request.Context(), "request failed: %+v", err)
	return gcode.CodeInternalError, "服务内部错误，请稍后重试"
}
