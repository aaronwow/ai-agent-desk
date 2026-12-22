// Package task 实现任务、领取、资源锁、交付与验收。
//
// 所有写入经过 write：锁 project 行，查幂等键，执行，写事件，记录结果，一起提交。
package task

// Service 没有自己的状态，规则所需的一切都在数据库里，可以多实例运行。
type Service struct{}

func New() *Service { return &Service{} }

const (
	stageIdle     = "idle"
	stageOffered  = "offered"
	stageRunning  = "running"
	stageReview   = "review"
	stageAccepted = "accepted"
	stageStopped  = "stopped"
	stageBlocked  = "blocked"
	stageMerged   = "merged"
	stageRetired  = "retired"

	statusTodo    = "todo"
	statusDoing   = "doing"
	statusVerify  = "verify"
	statusBlocked = "blocked"
	statusPaused  = "paused"
	statusDone    = "done"

	linkRequires = "requires"
	linkRelated  = "related"
	linkParent   = "parent"
)
