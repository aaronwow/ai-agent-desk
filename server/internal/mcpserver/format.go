package mcpserver

import (
	"fmt"
	"strings"

	"gandi.icu/agent-desk/internal/service/task"
)

// 输出用紧凑文字而不是整段 JSON，省去重复的字段名。

var laneNames = map[string]string{
	"ready": "可领", "active": "在做", "review": "待验收", "blocked": "受阻", "paused": "暂停", "done": "完成", "closed": "已合并或废止",
}

var levelNames = map[string]string{"easy": "简单", "split": "可拆", "hard": "难"}

func rowLine(row task.Row) string {
	parts := []string{row.Key, fmt.Sprintf("r%d", row.Revision), laneNames[row.Lane]}
	if row.Tier != "" {
		parts = append(parts, row.Tier)
	}
	if row.Level != "" {
		parts = append(parts, levelNames[row.Level])
	}
	if row.Lane == "active" {
		parts = append(parts, "@"+row.HolderName)
		if row.IsOverdue {
			parts = append(parts, "已到期")
		}
	}
	line := strings.Join(parts, " ") + " | " + row.Title
	if row.Reason != "" {
		line += " — " + row.Reason
	}
	return line
}

func rowLines(rows []task.Row) string {
	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = rowLine(row)
	}
	return strings.Join(lines, "\n")
}

func resultLine(result *task.Result) string {
	parts := []string{result.Key, fmt.Sprintf("revision=%d", result.Revision), result.Stage + "/" + result.Status}
	if result.ClaimID != "" {
		parts = append(parts, "claim_id="+result.ClaimID, "占用至 "+result.LeaseUntil)
	}
	if len(result.Resources) > 0 && result.ClaimID != "" {
		parts = append(parts, "占用 "+strings.Join(result.Resources, " "))
	}
	if len(result.Created) > 0 {
		parts = append(parts, "新建 "+strings.Join(result.Created, " "))
	}
	if result.Stage == "merged" || result.Stage == "retired" || len(result.Created) > 0 {
		parts = append(parts, fmt.Sprintf("seq=%d", result.Seq))
	}
	if result.Replayed {
		parts = append(parts, "（重复请求，没有再次执行，状态以 task_brief 为准）")
	}
	line := strings.Join(parts, " · ")
	for _, other := range result.Group {
		line += "\n" + resultLine(other)
	}
	return line
}

func evidenceLine(e task.Evidence) string {
	line := e.Kind + " " + e.Ref
	if e.Purpose != "" {
		line += "（" + e.Purpose + "）"
	}
	return line
}

var linkNames = map[string][2]string{
	"requires": {"前置", "下游"}, "related": {"关联", "关联"}, "parent": {"上级", "子任务"},
}

// detailText 是任务简报。full 为假时只带最近一次交接。
func detailText(d *task.Detail, full bool) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("%s · %s", d.Key, d.Title)
	line("修订 %d · 第 %d 批 · %s（%s/%s）", d.Revision, d.Batch, laneNames[d.Lane], d.Stage, d.Status)
	if d.Tier != "" || d.Level != "" {
		line("优先级 %s %s %s %s", d.Tier, d.GroupTitle, levelNames[d.Level], d.Reason)
		if d.LevelNote != "" {
			line("分工 %s", d.LevelNote)
		}
	}
	if d.DueOn != "" {
		line("截止 %s", d.DueOn)
	}
	if d.Lane == "active" {
		line("执行者 %s · 占用至 %s · %s", d.HolderName, d.LeaseUntil, strings.Join(d.Resources, " "))
	}
	if d.ClaimID != "" {
		line("你在做，claim_id=%s", d.ClaimID)
	}
	if d.Goal != "" {
		line("说明：%s", d.Goal)
	}
	if len(d.Acceptance) == 0 {
		line("还没有验收条件。")
	}
	for _, value := range d.Acceptance {
		line("验收：%s", value)
	}
	for key, value := range d.Fields {
		line("%s：%s", key, value)
	}
	if d.NextStep != "" {
		line("下一步：%s", d.NextStep)
	}
	for _, link := range d.Links {
		name := linkNames[link.Kind][0]
		if link.Inward {
			name = linkNames[link.Kind][1]
		}
		line("%s %s %s（%s）", name, link.Key, link.Title, link.Status)
	}
	notes := d.Notes
	if !full && len(notes) > 1 {
		notes = notes[:1]
	}
	for _, note := range notes {
		line("交接 %s %s：%s", note.CreatedAt, note.AuthorName, note.Done)
		if note.Why != "" {
			line("  原因 %s", note.Why)
		}
		if note.Blocked != "" {
			line("  卡点 %s", note.Blocked)
		}
		if note.Version != "" {
			line("  版本 %s", note.Version)
		}
		for _, e := range note.Evidence {
			line("  证据 %s", evidenceLine(e))
		}
	}
	events := d.Events
	if !full && len(events) > 3 {
		events = events[:3]
	}
	for _, event := range events {
		line("记录 #%d %s %s %s", event.Seq, event.ActorName, event.Action, event.Detail)
	}
	return strings.TrimSpace(b.String())
}
