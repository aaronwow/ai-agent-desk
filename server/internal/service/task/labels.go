package task

import "github.com/gogf/gf/v2/os/gtime"

// systemRef 是平台自动动作的操作者。
const systemRef = "system"

func nowTime() *gtime.Time { return gtime.Now() }

func stageLabel(stage string) string {
	switch stage {
	case stageIdle:
		return "还没有人领取"
	case stageOffered:
		return "已分配，等待对方领取"
	case stageRunning:
		return "有人正在做"
	case stageReview:
		return "等待验收"
	case stageAccepted:
		return "已验收"
	case stageStopped:
		return "已停手，可以接着领"
	case stageBlocked:
		return "遇到卡点"
	case stageMerged:
		return "已合并"
	case stageRetired:
		return "已废止"
	}
	return stage
}
