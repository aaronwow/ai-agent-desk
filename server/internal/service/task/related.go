package task

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/utility/apperror"
)

// Related 是可能相关的任务及理由，用来避免重复建任务、提醒合并。
type Related struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Stage    string   `json:"stage"`
	Revision int      `json:"revision"`
	Reasons  []string `json:"reasons"`
}

var wordPattern = regexp.MustCompile(`[a-z0-9_./-]{3,}|\p{Han}+`)

// words 取英文单词和中文双字，足够判断两个任务是否谈同一件事。
func words(value string) map[string]bool {
	out := map[string]bool{}
	for _, part := range wordPattern.FindAllString(strings.ToLower(value), -1) {
		runes := []rune(part)
		if runes[0] < 0x2E80 {
			out[part] = true
			continue
		}
		for i := range len(runes) - 1 {
			out[string(runes[i:i+2])] = true
		}
	}
	return out
}

// FindRelated 综合直接关联、共同文件、同名和相近用词。
func (s *Service) FindRelated(ctx context.Context, projectID int64, key string) (out []Related, err error) {
	if _, err = access.Authorize(ctx, projectID, access.ScopeRead); err != nil {
		return nil, err
	}
	out = []Related{}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		rows, err := g.DB().GetAll(ctx, `SELECT t.id, t.key, t.title, t.status, t.stage, t.revision,
			t.title || ' ' || t.goal || ' ' || t.acceptance::text body,
			coalesce((SELECT string_agg(DISTINCT lower(ref), chr(10)) FROM artifact a
				WHERE a.project_id = t.project_id AND a.task_id = t.id AND a.kind = 'file'), '') files
			FROM task t WHERE t.project_id = ? AND t.stage NOT IN ('merged', 'retired')`, projectID)
		if err != nil {
			return gerror.Wrap(err, "load tasks for relation")
		}
		var (
			base      = -1
			frequency = map[string]int{}
			tokens    = make([]map[string]bool, len(rows))
		)
		for i, row := range rows {
			if strings.EqualFold(row["key"].String(), strings.TrimSpace(key)) {
				base = i
			}
			tokens[i] = words(row["body"].String())
			for word := range tokens[i] {
				frequency[word]++
			}
		}
		if base < 0 {
			return apperror.NotFound("没有任务 %s", key)
		}
		links, err := g.DB().GetAll(ctx, `SELECT task_id, target_id, kind FROM task_link WHERE project_id = ? AND (task_id = ? OR target_id = ?)`,
			projectID, rows[base]["id"].Int64(), rows[base]["id"].Int64())
		if err != nil {
			return gerror.Wrap(err, "load direct links")
		}
		direct := map[int64][]string{}
		for _, link := range links {
			other, label := link["target_id"].Int64(), map[string]string{linkRequires: "前置", linkRelated: "关联", linkParent: "上级任务"}
			if other == rows[base]["id"].Int64() {
				other = link["task_id"].Int64()
				label = map[string]string{linkRequires: "下游", linkRelated: "关联", linkParent: "子任务"}
			}
			direct[other] = append(direct[other], label[link["kind"].String()])
		}
		files := strings.Fields(rows[base]["files"].String())
		type scored struct {
			Related
			strong bool
			score  float64
		}
		var found []scored
		for i, row := range rows {
			if i == base {
				continue
			}
			item := scored{Related: Related{
				Key: row["key"].String(), Title: row["title"].String(), Status: row["status"].String(),
				Stage: row["stage"].String(), Revision: row["revision"].Int(), Reasons: direct[row["id"].Int64()],
			}}
			if slices.ContainsFunc(strings.Fields(row["files"].String()), func(f string) bool { return slices.Contains(files, f) }) {
				item.Reasons = append(item.Reasons, "共同文件")
			}
			if item.Title == rows[base]["title"].String() {
				item.Reasons = append(item.Reasons, "同名")
			}
			item.strong = len(item.Reasons) > 0
			var common []string
			for word := range tokens[base] {
				if tokens[i][word] && frequency[word] <= 20 {
					common = append(common, word)
					item.score += 1 / float64(frequency[word])
				}
			}
			if !item.strong && item.score < 0.6 {
				continue
			}
			if len(common) > 0 {
				slices.SortFunc(common, func(a, b string) int {
					return cmp.Or(cmp.Compare(frequency[a], frequency[b]), cmp.Compare(a, b))
				})
				item.Reasons = append(item.Reasons, "相近词 "+strings.Join(common[:min(4, len(common))], " "))
			}
			found = append(found, item)
		}
		slices.SortStableFunc(found, func(a, b scored) int {
			if a.strong != b.strong {
				if a.strong {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.score, a.score)
		})
		weak := 0
		for _, item := range found {
			if !item.strong {
				if weak++; weak > 5 {
					break
				}
			}
			out = append(out, item.Related)
		}
		return nil
	}, projectID)
	return out, err
}
