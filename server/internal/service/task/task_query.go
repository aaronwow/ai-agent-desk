package task

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/utility/apperror"
)

// Row 是列表里的一个任务。
type Row struct {
	Id         int64  `json:"-"`
	Key        string `json:"key"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Stage      string `json:"stage"`
	Lane       string `json:"lane"`
	Revision   int    `json:"revision"`
	Batch      int    `json:"batch"`
	Tier       string `json:"tier"`
	GroupKey   string `json:"groupKey"`
	GroupTitle string `json:"groupTitle"`
	Position   int    `json:"position"`
	Reason     string `json:"reason"`
	Level      string `json:"level"`
	LevelNote  string `json:"levelNote"`
	NextStep   string `json:"nextStep"`
	DueOn      string `json:"dueOn"`
	Holder     string `json:"holder"`
	HolderName string `json:"holderName"`
	LeaseUntil string `json:"leaseUntil"`
	IsOverdue  bool   `json:"isOverdue"`
	UpdatedAt  string `json:"updatedAt"`
}

const isoFormat = `'YYYY-MM-DD"T"HH24:MI:SS"Z"'`

// rowQuery 计算每个任务所在的队列。优先级不会让暂停的任务恢复，也不会跳过前置。
const rowQuery = `SELECT t.id, t.key, t.title, t.status, t.stage, t.revision, t.batch, coalesce(t.tier, '') tier,
	coalesce(t.group_key, '') group_key, coalesce(tg.title, '') group_title, coalesce(tg.rank, 999) group_rank, t.position,
	t.priority_reason reason, coalesce(t.level, '') level, t.level_note, t.next_step, coalesce(t.due_on::text, '') due_on,
	coalesce(t.holder, '') holder, coalesce(ha.name, hu.name, '') holder_name, t.goal, t.acceptance, t.created_at,
	coalesce(to_char(c.lease_until AT TIME ZONE 'UTC', ` + isoFormat + `), '') lease_until,
	coalesce(c.lease_until < now(), false) is_overdue,
	to_char(t.updated_at AT TIME ZONE 'UTC', ` + isoFormat + `) updated_at,
	CASE WHEN t.stage IN ('running', 'offered') THEN 'active' WHEN t.stage = 'review' THEN 'review'
		WHEN t.stage IN ('merged', 'retired') THEN 'closed' WHEN t.status = 'done' THEN 'done'
		WHEN t.status = 'paused' THEN 'paused'
		WHEN t.status = 'blocked' OR t.stage = 'blocked' OR EXISTS (SELECT 1 FROM task_link l
			JOIN task d ON d.project_id = l.project_id AND d.id = l.target_id
			WHERE l.project_id = t.project_id AND l.task_id = t.id AND l.kind = 'requires' AND d.status <> 'done') THEN 'blocked'
		ELSE 'ready' END lane
	FROM task t
	LEFT JOIN task_group tg ON tg.project_id = t.project_id AND tg.key = t.group_key
	LEFT JOIN claim c ON c.project_id = t.project_id AND c.task_id = t.id AND c.ended_at IS NULL
	LEFT JOIN agent ha ON t.holder = 'agent:' || ha.id
	LEFT JOIN app_user hu ON t.holder = 'user:' || hu.id
	WHERE t.project_id = ?`

const rowOrder = ` ORDER BY coalesce(nullif(tier, ''), 'P9'), group_rank, CASE WHEN tier = '' THEN 999 ELSE position END, r.created_at, r.id`

func loadRows(ctx context.Context, projectID int64, condition string, args ...any) ([]Row, error) {
	rows, err := g.DB().GetAll(ctx, `SELECT * FROM (`+rowQuery+` AND `+condition+`) r`+rowOrder, append([]any{projectID}, args...)...)
	if err != nil {
		return nil, gerror.Wrap(err, "load task rows")
	}
	out := []Row{}
	return out, gerror.Wrap(rows.Structs(&out), "decode task rows")
}

type ListInput struct {
	Lane     string
	Lanes    []string
	Status   string
	Group    string
	Level    string
	Search   string
	Mine     bool
	Closed   bool // 是否包含已合并和废止的
	Page     int
	PageSize int
}

type ListOutput struct {
	Total int            `json:"total"`
	Items []Row          `json:"items"`
	Lanes map[string]int `json:"lanes"`
}

// ListTasks 按优先级、分组次序、组内次序、创建先后排列。Lanes 是全 project 的各队列数量。
func (s *Service) ListTasks(ctx context.Context, projectID int64, in ListInput) (out *ListOutput, err error) {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return nil, err
	}
	if in.Page < 1 {
		in.Page = 1
	}
	if in.PageSize < 1 || in.PageSize > 500 {
		in.PageSize = 100
	}
	conditions, args := []string{"true"}, []any{projectID}
	add := func(ok bool, condition string, values ...any) {
		if ok {
			conditions, args = append(conditions, condition), append(args, values...)
		}
	}
	if in.Lane != "" {
		in.Lanes = append(in.Lanes, in.Lane)
	}
	add(len(in.Lanes) > 0, "lane IN (?)", in.Lanes)
	add(!in.Closed && len(in.Lanes) == 0, "lane <> 'closed'")
	add(in.Status != "", "status = ?", in.Status)
	add(in.Group != "", "group_key = ?", in.Group)
	add(in.Level != "", "level = ?", in.Level)
	add(in.Mine, "holder = ? AND lane = 'active'", actor.Ref)
	if search := strings.TrimSpace(in.Search); search != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
		add(true, `(key ILIKE ? OR title ILIKE ? OR goal ILIKE ? OR next_step ILIKE ? OR EXISTS (SELECT 1 FROM artifact a
			WHERE a.project_id = ? AND a.task_id = r.id AND a.ref ILIKE ?))`, pattern, pattern, pattern, pattern, projectID, pattern)
	}
	out = &ListOutput{Items: []Row{}, Lanes: map[string]int{}}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		from := ` FROM (` + rowQuery + `) r WHERE ` + strings.Join(conditions, " AND ")
		total, err := g.DB().GetValue(ctx, `SELECT count(*)`+from, args...)
		if err != nil {
			return gerror.Wrap(err, "count tasks")
		}
		out.Total = total.Int()
		rows, err := g.DB().GetAll(ctx, `SELECT *`+from+rowOrder+` LIMIT ? OFFSET ?`,
			append(args, in.PageSize, (in.Page-1)*in.PageSize)...)
		if err != nil {
			return gerror.Wrap(err, "list tasks")
		}
		if err = rows.Structs(&out.Items); err != nil {
			return gerror.Wrap(err, "decode tasks")
		}
		lanes, err := g.DB().GetAll(ctx, `SELECT lane, count(*) n FROM (`+rowQuery+`) r GROUP BY lane`, projectID)
		if err != nil {
			return gerror.Wrap(err, "count lanes")
		}
		for _, lane := range lanes {
			out.Lanes[lane["lane"].String()] = lane["n"].Int()
		}
		return nil
	}, projectID)
	return out, err
}

type LinkView struct {
	Kind   string `json:"kind"` // requires、related、parent
	Inward bool   `json:"inward"`
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Stage  string `json:"stage"`
}

type NoteView struct {
	Author     string     `json:"author"`
	AuthorName string     `json:"authorName"`
	Done       string     `json:"done"`
	Why        string     `json:"why"`
	Version    string     `json:"version"`
	Blocked    string     `json:"blocked"`
	Next       string     `json:"next"`
	Evidence   []Evidence `json:"evidence"`
	CreatedAt  string     `json:"createdAt"`
}

type EventView struct {
	Seq       int64  `json:"seq"`
	TaskKey   string `json:"taskKey"`
	TaskTitle string `json:"taskTitle"`
	Action    string `json:"action"`
	Actor     string `json:"actor"`
	ActorName string `json:"actorName"`
	// OnBehalfOf 是 AI 所代表的人。
	OnBehalfOf string `json:"onBehalfOf"`
	Detail     string `json:"detail"`
	Revision   int    `json:"revision"`
	CreatedAt  string `json:"createdAt"`
}

type Detail struct {
	Row
	Goal       string            `json:"goal"`
	Acceptance []string          `json:"acceptance"`
	Fields     map[string]string `json:"fields"`
	CreatedBy  string            `json:"createdBy"`
	CreatedAt  string            `json:"createdAt"`
	// ClaimID 只给持有者本人看。
	ClaimID   string      `json:"claimId"`
	Resources []string    `json:"resources"`
	Links     []LinkView  `json:"links"`
	Notes     []NoteView  `json:"notes"`
	Events    []EventView `json:"events"`
	// CanReview 等告诉页面显示哪些按钮，真正的判断仍在写入时做。
	IsMine bool `json:"isMine"`
}

// GetTask 返回任务全貌。
func (s *Service) GetTask(ctx context.Context, projectID int64, key string) (out *Detail, err error) {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return nil, err
	}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		rows, err := loadRows(ctx, projectID, "upper(t.key) = ?", strings.ToUpper(strings.TrimSpace(key)))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperror.NotFound("没有任务 %s", key)
		}
		out = &Detail{Row: rows[0], Resources: []string{}, Links: []LinkView{}, Notes: []NoteView{}}
		out.IsMine = out.Holder == actor.Ref && out.Lane == "active"
		task, err := g.DB().GetOne(ctx, `SELECT goal, acceptance::text, fields::text, coalesce(a.name, u.name, '') created_by,
			to_char(t.created_at AT TIME ZONE 'UTC', `+isoFormat+`) created_at FROM task t
			LEFT JOIN agent a ON t.created_by = 'agent:' || a.id LEFT JOIN app_user u ON t.created_by = 'user:' || u.id
			WHERE t.project_id = ? AND t.id = ?`, projectID, out.Id)
		if err != nil {
			return gerror.Wrap(err, "load task")
		}
		out.Goal, out.CreatedBy, out.CreatedAt = task["goal"].String(), task["created_by"].String(), task["created_at"].String()
		if err = json.Unmarshal(task["acceptance"].Bytes(), &out.Acceptance); err != nil {
			return gerror.Wrap(err, "decode acceptance")
		}
		if err = json.Unmarshal(task["fields"].Bytes(), &out.Fields); err != nil {
			return gerror.Wrap(err, "decode fields")
		}
		locks, err := activeLocks(ctx, projectID)
		if err != nil {
			return err
		}
		for _, lock := range locks {
			if lock.TaskKey == out.Key {
				out.Resources = append(out.Resources, resource{lock.Kind, lock.ResKey}.String())
			}
		}
		if out.IsMine {
			claim, err := g.DB().GetValue(ctx, `SELECT id::text FROM claim WHERE project_id = ? AND task_id = ? AND ended_at IS NULL`,
				projectID, out.Id)
			if err != nil {
				return gerror.Wrap(err, "load claim")
			}
			out.ClaimID = claim.String()
		}
		links, err := g.DB().GetAll(ctx, `SELECT l.kind, l.target_id = ? inward, o.key, o.title, o.status, o.stage FROM task_link l
			JOIN task o ON o.project_id = l.project_id AND o.id = CASE WHEN l.task_id = ? THEN l.target_id ELSE l.task_id END
			WHERE l.project_id = ? AND (l.task_id = ? OR l.target_id = ?) ORDER BY l.kind, o.key`,
			out.Id, out.Id, projectID, out.Id, out.Id)
		if err != nil {
			return gerror.Wrap(err, "load links")
		}
		if err = links.Structs(&out.Links); err != nil && len(links) > 0 {
			return gerror.Wrap(err, "decode links")
		}
		if out.Notes, err = loadNotes(ctx, projectID, out.Id, 10); err != nil {
			return err
		}
		out.Events, err = loadEvents(ctx, projectID, "e.task_id = ?", 50, out.Id)
		return err
	}, projectID)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func loadNotes(ctx context.Context, projectID, taskID int64, limit int) ([]NoteView, error) {
	rows, err := g.DB().GetAll(ctx, `SELECT n.author, coalesce(a.name, u.name, '') author_name, n.done, n.why, n.version, n.blocked,
		n.next_step "next", to_char(n.created_at AT TIME ZONE 'UTC', `+isoFormat+`) created_at,
		coalesce((SELECT json_agg(json_build_object('kind', f.kind, 'ref', f.ref, 'purpose', f.purpose, 'digest', f.digest) ORDER BY f.id)
			FROM artifact f WHERE f.project_id = n.project_id AND f.note_id = n.id), '[]')::text evidence_json
		FROM work_note n LEFT JOIN agent a ON n.author = 'agent:' || a.id LEFT JOIN app_user u ON n.author = 'user:' || u.id
		WHERE n.project_id = ? AND n.task_id = ? ORDER BY n.id DESC LIMIT ?`, projectID, taskID, limit)
	if err != nil {
		return nil, gerror.Wrap(err, "load notes")
	}
	out := make([]NoteView, len(rows))
	for i, row := range rows {
		if err = row.Struct(&out[i]); err != nil {
			return nil, gerror.Wrap(err, "decode note")
		}
		if err = json.Unmarshal(row["evidence_json"].Bytes(), &out[i].Evidence); err != nil {
			return nil, gerror.Wrap(err, "decode evidence")
		}
	}
	return out, nil
}

func loadEvents(ctx context.Context, projectID int64, condition string, limit int, args ...any) ([]EventView, error) {
	rows, err := g.DB().GetAll(ctx, `SELECT e.seq, coalesce(t.key, '') task_key, coalesce(t.title, '') task_title, e.action, e.actor,
		coalesce(a.name, u.name, '系统') actor_name, coalesce(b.name, '') on_behalf_of, e.detail, coalesce(e.revision, 0) revision,
		to_char(e.created_at AT TIME ZONE 'UTC', `+isoFormat+`) created_at
		FROM event e LEFT JOIN task t ON t.project_id = e.project_id AND t.id = e.task_id
		LEFT JOIN agent a ON e.actor = 'agent:' || a.id LEFT JOIN app_user u ON e.actor = 'user:' || u.id
		LEFT JOIN app_user b ON b.id = e.on_behalf_of
		WHERE e.project_id = ? AND `+condition+` ORDER BY e.seq DESC LIMIT ?`, append(append([]any{projectID}, args...), limit)...)
	if err != nil {
		return nil, gerror.Wrap(err, "load events")
	}
	out := []EventView{}
	return out, gerror.Wrap(rows.Structs(&out), "decode events")
}

// ListEvents 返回最近的活动，before 大于 0 时返回更早的一页。
func (s *Service) ListEvents(ctx context.Context, projectID, before int64, limit int) (out []EventView, err error) {
	if _, err = access.Authorize(ctx, projectID, access.ScopeRead); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		out, err = loadEvents(ctx, projectID, "(? = 0 OR e.seq < ?)", limit, before, before)
		return err
	}, projectID)
	return out, err
}

// EventsAfter 按先后返回某序号之后的事件，用于断线后补齐。每次都重新核对权限。
func (s *Service) EventsAfter(ctx context.Context, projectID, after int64, limit int) (out []EventView, err error) {
	if _, err = access.Authorize(ctx, projectID, access.ScopeRead); err != nil {
		return nil, err
	}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		out, err = loadEvents(ctx, projectID, "e.seq > ? AND e.seq <= ?", limit, after, after+int64(limit))
		return err
	}, projectID)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, err
}

// LockView 是一次正在进行的领取及其占用的资源。
type LockView struct {
	Row
	OfferedByName string   `json:"offeredByName"`
	StartedAt     string   `json:"startedAt"`
	Resources     []string `json:"resources"`
}

// ListLocks 列出谁在做什么、占用了什么。给出 resources 时只返回与之冲突的。
func (s *Service) ListLocks(ctx context.Context, projectID int64, resources []string) (out []LockView, err error) {
	if _, err = access.Authorize(ctx, projectID, access.ScopeRead); err != nil {
		return nil, err
	}
	out = []LockView{}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		settings, err := g.DB().GetValue(ctx, `SELECT settings::text FROM project WHERE id = ?`, projectID)
		if err != nil {
			return gerror.Wrap(err, "load settings")
		}
		var rules lockRules
		if err = json.Unmarshal(settings.Bytes(), &rules); err != nil {
			return gerror.Wrap(err, "decode settings")
		}
		var wanted []resource
		for _, raw := range resources {
			r, err := lockRules{}.parseResource("!" + strings.TrimPrefix(strings.TrimSpace(raw), "!"))
			if err != nil {
				return err
			}
			wanted = append(wanted, r)
		}
		rows, err := loadRows(ctx, projectID, "t.stage IN ('running', 'offered')")
		if err != nil {
			return err
		}
		locks, err := activeLocks(ctx, projectID)
		if err != nil {
			return err
		}
		claims, err := g.DB().GetAll(ctx, `SELECT c.task_id, coalesce(a.name, u.name, '') offered_by_name,
			coalesce(to_char(c.started_at AT TIME ZONE 'UTC', `+isoFormat+`), '') started_at
			FROM claim c LEFT JOIN agent a ON c.offered_by = 'agent:' || a.id LEFT JOIN app_user u ON c.offered_by = 'user:' || u.id
			WHERE c.project_id = ? AND c.ended_at IS NULL`, projectID)
		if err != nil {
			return gerror.Wrap(err, "load claims")
		}
		for _, row := range rows {
			view := LockView{Row: row, Resources: []string{}}
			for _, claim := range claims {
				if claim["task_id"].Int64() == row.Id {
					view.OfferedByName, view.StartedAt = claim["offered_by_name"].String(), claim["started_at"].String()
				}
			}
			for _, lock := range locks {
				held := resource{lock.Kind, lock.ResKey}
				if lock.TaskKey != row.Key {
					continue
				}
				hit := len(wanted) == 0
				for _, want := range wanted {
					hit = hit || rules.conflicts(want, held)
				}
				if hit {
					view.Resources = append(view.Resources, held.String())
				}
			}
			if len(wanted) == 0 || len(view.Resources) > 0 {
				out = append(out, view)
			}
		}
		return nil
	}, projectID)
	return out, err
}

type GroupView struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Rank  int    `json:"rank"`
	Goal  string `json:"goal"`
	Total int    `json:"total"`
	Done  int    `json:"done"`
	Ready int    `json:"ready"`
}

// ListGroups 返回分组及进度。
func (s *Service) ListGroups(ctx context.Context, projectID int64) (out []GroupView, err error) {
	if _, err = access.Authorize(ctx, projectID, access.ScopeRead); err != nil {
		return nil, err
	}
	out = []GroupView{}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		rows, err := g.DB().GetAll(ctx, `SELECT tg.key, tg.title, tg.rank, tg.goal, count(r.id) FILTER (WHERE r.lane <> 'closed') total,
			count(r.id) FILTER (WHERE r.lane = 'done') done, count(r.id) FILTER (WHERE r.lane = 'ready') ready
			FROM task_group tg LEFT JOIN (`+rowQuery+`) r ON r.group_key = tg.key
			WHERE tg.project_id = ? GROUP BY tg.project_id, tg.key ORDER BY tg.rank, tg.key`, projectID, projectID)
		if err != nil {
			return gerror.Wrap(err, "list groups")
		}
		return gerror.Wrap(rows.Structs(&out), "decode groups")
	}, projectID)
	return out, err
}
