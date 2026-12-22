// Package stream 把数据库里的新事件推给打开着的页面。
package stream

import (
	"context"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"gandi.icu/agent-desk/internal/service/projectdb"
)

// Hub 只传“某 project 有新事件”，内容由各连接按自己的序号去读，因此丢一次通知也不会丢事件。
type Hub struct {
	mutex sync.Mutex
	subs  map[int64]map[chan struct{}]struct{}
}

func NewHub() *Hub { return &Hub{subs: map[int64]map[chan struct{}]struct{}{}} }

// Subscribe 返回唤醒信号，cancel 必须调用。
func (h *Hub) Subscribe(projectID int64) (signal <-chan struct{}, cancel func()) {
	channel := make(chan struct{}, 1)
	h.mutex.Lock()
	defer h.mutex.Unlock()
	if h.subs[projectID] == nil {
		h.subs[projectID] = map[chan struct{}]struct{}{}
	}
	h.subs[projectID][channel] = struct{}{}
	return channel, func() {
		h.mutex.Lock()
		defer h.mutex.Unlock()
		delete(h.subs[projectID], channel)
		if len(h.subs[projectID]) == 0 {
			delete(h.subs, projectID)
		}
	}
}

func (h *Hub) wake(projectID int64) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	for id, channels := range h.subs {
		if projectID != 0 && id != projectID {
			continue
		}
		for channel := range channels {
			select {
			case channel <- struct{}{}:
			default: // 已有未处理的唤醒
			}
		}
	}
}

// Listen 监听数据库通知直到 ctx 结束，断线自动重连。
func (h *Hub) Listen(ctx context.Context) {
	config := g.DB().GetConfig()
	source := url.URL{
		Scheme: "postgres", User: url.UserPassword(config.User, config.Pass),
		Host: config.Host + ":" + config.Port, Path: config.Name, RawQuery: "sslmode=disable&application_name=agentdesk-listen",
	}
	listener := pq.NewListener(source.String(), time.Second, 30*time.Second, func(_ pq.ListenerEventType, err error) {
		if err != nil {
			g.Log().Warningf(ctx, "event listener: %v", err)
		}
	})
	defer listener.Close()
	if err := listener.Listen(projectdb.EventChannel); err != nil {
		g.Log().Errorf(ctx, "listen: %v", err)
	}
	ping := time.NewTicker(time.Minute)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			_ = listener.Ping()
		case notice := <-listener.Notify:
			if notice == nil { // 重连后可能漏过通知，全部唤醒一次
				h.wake(0)
				continue
			}
			if id, err := strconv.ParseInt(notice.Extra, 10, 64); err == nil {
				h.wake(id)
			}
		}
	}
}
