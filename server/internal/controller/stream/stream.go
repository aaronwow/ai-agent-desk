// Package stream 是页面实时更新的 SSE 接口。
package stream

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"gandi.icu/agent-desk/internal/service/stream"
	"gandi.icu/agent-desk/internal/service/task"
)

const (
	batch     = 200
	heartbeat = 20 * time.Second
)

type Controller struct {
	hub   *stream.Hub
	tasks *task.Service
}

func New(hub *stream.Hub, tasks *task.Service) *Controller {
	return &Controller{hub: hub, tasks: tasks}
}

// Stream 推送 after 之后的事件。断线重连时浏览器自动带上 Last-Event-ID，从断点补齐。
// 每次读取都重新核对权限，移出成员后连接随即结束。
func (c *Controller) Stream(request *ghttp.Request) {
	var (
		ctx       = request.Context()
		projectID = request.Get("projectId").Int64()
		after     = request.Get("after").Int64()
	)
	if last := request.Header.Get("Last-Event-ID"); last != "" {
		_, _ = fmt.Sscan(last, &after)
	}
	signal, cancel := c.hub.Subscribe(projectID)
	defer cancel()
	events, err := c.tasks.EventsAfter(ctx, projectID, after, batch)
	if err != nil {
		request.SetError(err)
		return
	}
	header := request.Response.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Accel-Buffering", "no")
	request.Response.Write("retry: 2000\n\n")
	request.Response.Flush()
	timer := time.NewTicker(heartbeat)
	defer timer.Stop()
	for {
		for _, event := range events {
			raw, err := json.Marshal(event)
			if err != nil {
				return
			}
			request.Response.Writef("id: %d\ndata: %s\n\n", event.Seq, raw)
			after = event.Seq
		}
		request.Response.Flush()
		if len(events) < batch {
			select {
			case <-ctx.Done():
				return
			case <-signal:
			case <-timer.C:
				request.Response.Write(": keep-alive\n\n")
			}
		}
		if events, err = c.tasks.EventsAfter(ctx, projectID, after, batch); err != nil {
			return
		}
	}
}
