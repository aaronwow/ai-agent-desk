package project

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/utility/apperror"
)

var keyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

// Settings 是 project 的占用规则。
type Settings struct {
	SharedPaths []string `json:"shared_paths"`
	WidePaths   []string `json:"wide_paths"`
}

type View struct {
	Id                  int64          `json:"id"`
	Key                 string         `json:"key"`
	Name                string         `json:"name"`
	Brief               string         `json:"brief"`
	IsArchived          bool           `json:"isArchived"`
	LeaseMinutes        int            `json:"leaseMinutes"`
	ReleaseAfterMinutes int            `json:"releaseAfterMinutes"`
	Settings            Settings       `json:"settings"`
	Revision            int            `json:"revision"`
	EventSeq            int64          `json:"eventSeq"`
	Role                string         `json:"role"`
	Scopes              []string       `json:"scopes"`
	Lanes               map[string]int `json:"lanes"`
	UpdatedAt           string         `json:"updatedAt"`
}

type CreateInput struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Brief string `json:"brief"`
}

func named(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 60 {
		return "", apperror.InvalidInput("名称为 1 至 60 字")
	}
	return name, nil
}

// CreateProject 任何登录的人都可以新建，新建者即负责人。
func (s *Service) CreateProject(ctx context.Context, in CreateInput) (int64, error) {
	userID, err := access.CurrentUser(ctx)
	if err != nil {
		return 0, err
	}
	if in.Name, err = named(in.Name); err != nil {
		return 0, err
	}
	in.Key = strings.ToUpper(strings.TrimSpace(in.Key))
	if !keyPattern.MatchString(in.Key) {
		return 0, apperror.InvalidInput("代号为 2 至 10 位英文或数字，以英文开头，例如 SHOP")
	}
	if len([]rune(in.Brief)) > 20000 {
		return 0, apperror.InvalidInput("说明最多 20000 字")
	}
	var id int64
	err = g.DB().Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		workspace, err := g.DB().GetValue(ctx, `SELECT min(id) FROM workspace`)
		if err != nil {
			return gerror.Wrap(err, "load workspace")
		}
		result, err := g.DB().GetValue(ctx, `INSERT INTO project (workspace_id, key, name, brief) VALUES (?, ?, ?, ?)
			ON CONFLICT (workspace_id, key) DO NOTHING RETURNING id`, workspace.Int64(), in.Key, in.Name, strings.TrimSpace(in.Brief))
		if err != nil {
			return gerror.Wrap(err, "create project")
		}
		if result.IsEmpty() {
			return apperror.Conflict("代号 %s 已被使用，请换一个", in.Key)
		}
		id = result.Int64()
		_, err = dao.Member.Ctx(ctx).Data(do.Member{ProjectId: id, UserId: userID, Role: access.RoleOwner}).Insert()
		return gerror.Wrap(err, "add owner")
	})
	return id, err
}

// ListProjects 返回自己参与的 project 和各队列数量。
func (s *Service) ListProjects(ctx context.Context) ([]View, error) {
	userID, err := access.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := g.DB().GetAll(ctx, `SELECT project_id FROM member m JOIN project p ON p.id = m.project_id
		WHERE m.user_id = ? ORDER BY p.is_archived, p.updated_at DESC`, userID)
	if err != nil {
		return nil, gerror.Wrap(err, "list memberships")
	}
	out := make([]View, 0, len(rows))
	for _, row := range rows {
		view, err := s.GetProject(ctx, row["project_id"].Int64())
		if err != nil {
			return nil, err
		}
		view.Brief = ""
		out = append(out, *view)
	}
	return out, nil
}

func (s *Service) GetProject(ctx context.Context, projectID int64) (*View, error) {
	actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
	if err != nil {
		return nil, err
	}
	out := &View{Role: actor.Role, Scopes: actor.Scopes, Lanes: map[string]int{}}
	err = projectdb.Read(ctx, func(ctx context.Context) error {
		var project *entity.Project
		if err := dao.Project.Ctx(ctx).Where(dao.Project.Columns().Id, projectID).Scan(&project); err != nil || project == nil {
			return gerror.Wrap(err, "load project")
		}
		out.Id, out.Key, out.Name, out.Brief = project.Id, project.Key, project.Name, project.Brief
		out.IsArchived, out.LeaseMinutes, out.ReleaseAfterMinutes = project.IsArchived, project.LeaseMinutes, project.ReleaseAfterMinutes
		out.Revision, out.EventSeq = project.Revision, project.EventSeq
		out.UpdatedAt = project.UpdatedAt.Time.UTC().Format("2006-01-02T15:04:05Z")
		if err := json.Unmarshal([]byte(project.Settings), &out.Settings); err != nil {
			return gerror.Wrap(err, "decode settings")
		}
		rows, err := g.DB().GetAll(ctx, `SELECT CASE WHEN stage IN ('running', 'offered') THEN 'active' WHEN stage = 'review' THEN 'review'
			WHEN status = 'done' THEN 'done' ELSE 'open' END lane, count(*) n FROM task
			WHERE project_id = ? AND stage NOT IN ('merged', 'retired') GROUP BY 1`, projectID)
		if err != nil {
			return gerror.Wrap(err, "count tasks")
		}
		for _, row := range rows {
			out.Lanes[row["lane"].String()] = row["n"].Int()
		}
		return nil
	}, projectID)
	return out, err
}

type UpdateInput struct {
	Revision            int       `json:"revision"`
	Name                *string   `json:"name"`
	Brief               *string   `json:"brief"`
	LeaseMinutes        *int      `json:"leaseMinutes"`
	ReleaseAfterMinutes *int      `json:"releaseAfterMinutes"` // 0 表示不自动收回
	IsArchived          *bool     `json:"isArchived"`
	Settings            *Settings `json:"settings"`
}

// UpdateProject 修改名称、说明和占用规则。规则管着 AI，所以只有真人负责人能改。
func (s *Service) UpdateProject(ctx context.Context, projectID int64, in UpdateInput) error {
	if _, err := access.CurrentUser(ctx); err != nil {
		return err
	}
	actor, err := access.Authorize(ctx, projectID, access.ScopeManage)
	if err != nil {
		return err
	}
	return change(ctx, actor, "project_update", func(ctx context.Context, project *entity.Project) (string, error) {
		if project.Revision != in.Revision {
			return "", apperror.Conflict("设置已被别人修改，请刷新后重试")
		}
		var (
			record  = do.Project{Revision: project.Revision + 1}
			changed []string
		)
		if in.Name != nil {
			if record.Name, err = named(*in.Name); err != nil {
				return "", err
			}
			changed = append(changed, "名称")
		}
		if in.Brief != nil {
			if len([]rune(*in.Brief)) > 20000 {
				return "", apperror.InvalidInput("说明最多 20000 字")
			}
			record.Brief = strings.TrimSpace(*in.Brief)
			changed = append(changed, "说明")
		}
		if in.LeaseMinutes != nil {
			if *in.LeaseMinutes < 5 || *in.LeaseMinutes > 10080 {
				return "", apperror.InvalidInput("占用时长为 5 分钟至 7 天")
			}
			record.LeaseMinutes = *in.LeaseMinutes
			changed = append(changed, "占用时长")
		}
		if in.ReleaseAfterMinutes != nil {
			switch minutes := *in.ReleaseAfterMinutes; {
			case minutes == 0:
				record.ReleaseAfterMinutes = gdb.Raw("NULL")
			case minutes < 0 || minutes > 43200:
				return "", apperror.InvalidInput("自动收回时间最多 30 天")
			default:
				record.ReleaseAfterMinutes = minutes
			}
			changed = append(changed, "自动收回")
		}
		if in.IsArchived != nil {
			record.IsArchived = *in.IsArchived
			changed = append(changed, "归档状态")
		}
		if in.Settings != nil {
			for _, values := range [][]string{in.Settings.SharedPaths, in.Settings.WidePaths} {
				if len(values) > 500 {
					return "", apperror.InvalidInput("路径规则最多 500 条")
				}
			}
			raw, err := json.Marshal(in.Settings)
			if err != nil {
				return "", gerror.Wrap(err, "encode settings")
			}
			record.Settings = string(raw)
			changed = append(changed, "占用规则")
		}
		if len(changed) == 0 {
			return "", apperror.InvalidInput("没有要修改的内容")
		}
		if _, err := dao.Project.Ctx(ctx).Where(dao.Project.Columns().Id, projectID).Data(record).Update(); err != nil {
			return "", gerror.Wrap(err, "update project")
		}
		return "修改" + strings.Join(changed, "、"), nil
	})
}
