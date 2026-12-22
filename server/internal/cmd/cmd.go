package cmd

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/genv"

	"gandi.icu/agent-desk/internal/bootstrap"
	authcontroller "gandi.icu/agent-desk/internal/controller/auth"
	projectcontroller "gandi.icu/agent-desk/internal/controller/project"
	streamcontroller "gandi.icu/agent-desk/internal/controller/stream"
	taskcontroller "gandi.icu/agent-desk/internal/controller/task"
	"gandi.icu/agent-desk/internal/mcpserver"
	"gandi.icu/agent-desk/internal/migration"
	"gandi.icu/agent-desk/internal/service/auth"
	"gandi.icu/agent-desk/internal/service/middleware"
	"gandi.icu/agent-desk/internal/service/project"
	"gandi.icu/agent-desk/internal/service/stream"
	"gandi.icu/agent-desk/internal/service/task"
)

var Main = gcmd.Command{
	Name:  "agentdesk",
	Usage: "agentdesk [COMMAND] [OPTION]",
	Brief: "启动 AgentDesk 服务",
	Func:  serve,
}

func serve(ctx context.Context, _ *gcmd.Parser) error {
	if err := bootstrap.ConfigureDatabase(ctx); err != nil {
		return err
	}
	if err := migration.CheckRequiredVersion(ctx); err != nil {
		return err
	}
	var (
		config   = g.Cfg()
		address  = config.MustGet(ctx, "server.address").String()
		devLogin = config.MustGet(ctx, "auth.devLogin").Bool()
	)
	if value := genv.Get("SERVER_ADDRESS").String(); value != "" {
		address = value
	}
	if devLogin && !isLoopback(address) {
		return gerror.Newf("测试账号登录只能用于本机，当前地址是 %s", address)
	}
	server := g.Server()
	server.SetAddr(address)
	hub := stream.NewHub()
	RegisterRoutes(server, hub, Options{
		DevLogin:     devLogin,
		SessionLife:  time.Duration(config.MustGet(ctx, "auth.sessionHours", 336).Int()) * time.Hour,
		AllowedHosts: config.MustGet(ctx, "server.allowedHosts").Strings(),
		WebRoot:      config.MustGet(ctx, "server.webRoot").String(),
	})
	background, stop := context.WithCancel(ctx)
	defer stop()
	go hub.Listen(background)
	go housekeeping(background)
	g.Log().Infof(ctx, "AgentDesk 已启动：http://%s", address)
	server.Run()
	return nil
}

func isLoopback(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// housekeeping 提醒到期的占用，并清理过期会话和旧的幂等记录。
func housekeeping(ctx context.Context) {
	var (
		sessions = auth.New(auth.Config{})
		tasks    = task.New()
		minute   = time.NewTicker(time.Minute)
		hour     = time.NewTicker(time.Hour)
	)
	defer minute.Stop()
	defer hour.Stop()
	log := func(err error) {
		if err != nil {
			g.Log().Errorf(ctx, "housekeeping: %+v", err)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-minute.C:
			log(tasks.SweepLeases(ctx))
		case <-hour.C:
			log(sessions.CleanSessions(ctx))
			log(tasks.CleanReplays(ctx))
		}
	}
}

type Options struct {
	DevLogin     bool
	SessionLife  time.Duration
	AllowedHosts []string
	WebRoot      string
}

// RegisterRoutes 装配全部路由，端到端测试用的也是这一份。
func RegisterRoutes(server *ghttp.Server, hub *stream.Hub, options Options) {
	var (
		authService    = auth.New(auth.Config{DevLogin: options.DevLogin, SessionLife: options.SessionLife})
		projectService = project.New()
		taskService    = task.New()
		guard          = middleware.New(authService, options.AllowedHosts)
		authAPI        = authcontroller.NewV1(authService)
		streamAPI      = streamcontroller.New(hub, taskService)
		mcpHandler     = mcpserver.New(projectService, taskService).Handler()
	)
	server.SetClientMaxBodySize(4 << 20)
	server.Group("/", func(root *ghttp.RouterGroup) {
		root.Middleware(guard.Origin)
		root.GET("/health", func(request *ghttp.Request) { request.Response.Write("ok") })
		root.ALL("/mcp", func(request *ghttp.Request) {
			mcpHandler.ServeHTTP(request.Response.RawWriter(), request.Request)
		})
		root.Group("/", func(api *ghttp.RouterGroup) {
			api.Middleware(guard.Response)
			api.Bind(authAPI.ListDevAccounts, authAPI.DevLogin, authAPI.Logout)
			api.Group("/", func(private *ghttp.RouterGroup) {
				private.Middleware(guard.Session)
				private.Bind(authAPI.GetSession, projectcontroller.NewV1(projectService), taskcontroller.NewV1(taskService))
				private.GET("/api/v1/projects/{projectId}/stream", streamAPI.Stream)
			})
		})
		root.GET("/*", webApp(options.WebRoot))
	})
}

// webApp 提供编译好的页面。未知路径回到首页，由前端路由处理。
func webApp(root string) ghttp.HandlerFunc {
	files := http.FileServer(http.Dir(root))
	return func(request *ghttp.Request) {
		path := request.URL.Path
		if strings.HasPrefix(path, "/api/") {
			request.Response.WriteStatus(http.StatusNotFound)
			return
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(filepath.Clean("/"+path))))
		if err != nil || info.IsDir() {
			request.URL.Path = "/"
			request.Response.Header().Set("Cache-Control", "no-cache")
			if _, err = os.Stat(filepath.Join(root, "index.html")); err != nil {
				request.Response.WriteStatus(http.StatusNotFound, "页面还没有编译，请运行 scripts/start.ps1")
				return
			}
		} else if strings.HasPrefix(path, "/assets/") {
			request.Response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(request.Response.RawWriter(), request.Request)
	}
}
