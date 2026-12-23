package store

import (
	"database/sql"
	"strings"
)

type Ask struct {
	ID      int64  `json:"id"`
	Project string `json:"project"`
	Task    string `json:"task"`
	Title   string `json:"title"`
	Why     string `json:"why"`
	Actor   string `json:"actor"`
	At      string `json:"at"`
}

func (t *Tx) AddAsk(actor, project, title, why, task string) int64 {
	p := t.live(project)
	title, why = strings.TrimSpace(title), strings.TrimSpace(why)
	check(title != "" && why != "", "title 写要用户做什么，why 写原因")
	var id any
	if task != "" {
		k := t.liveTask(task)
		check(k.projectID == p.ID, "%s 不属于 %s", k.ID, p.Code)
		id = k.ID
	}
	n := one[int64](t, "insert into ask(project,task,title,why,actor,at) values(?,?,?,?,?,?) returning id", p.ID, id, title, why, actor, now())
	t.record(p.ID, id, actor, "ask", map[string]any{"number": n, "title": title})
	return n
}

func (t *Tx) Answer(actor string, number int64, text string) {
	text = strings.TrimSpace(text)
	check(text != "", "写明答复")
	check(one[int](t, "select count(*) from ask where id=?", number) == 1, "没有第 %d 件事", number)
	check(t.exec("update ask set answer=?,answered=? where id=? and answer is null", text, now(), number) == 1, "第 %d 件已经处理过", number)
	var task any
	if v := one[sql.NullString](t, "select task from ask where id=?", number); v.Valid {
		task = v.String
		// 答复也写进任务记录，接手的 AI 看任务就能看到。
		k := t.Task(v.String)
		t.note(k, actor, "answer", one[string](t, "select title from ask where id=?", number)+"："+text, "", nil)
	}
	t.record(one[int64](t, "select project from ask where id=?", number), task, actor, "answer", map[string]any{"number": number, "answer": text})
}

// Asks 列出等用户处理的事。project 为空表示全部。
func (t *Tx) Asks(project string) []Ask {
	return list(t, func(r *sql.Rows, a *Ask) error {
		return r.Scan(&a.ID, &a.Project, &a.Task, &a.Title, &a.Why, &a.Actor, &a.At)
	}, `select a.id,p.code,coalesce(a.task,''),a.title,a.why,a.actor,a.at from ask a join project p on p.id=a.project
		where a.answer is null and p.archived is null and ? in ('',p.code) order by a.id`, project)
}

// Answers 列出最近的答复，给没有关联任务的提问用。
func (t *Tx) Answers(project string) []string {
	return column[string](t, `select '第 '||a.id||' 件 '||a.title||'：'||a.answer from ask a join project p on p.id=a.project
		where a.answer is not null and a.task is null and p.code=? order by a.answered desc,a.id desc limit 5`, project)
}

// Board 列出没结束的任务，按优先级排好。project 为空表示全部。
func (t *Tx) Board(project string) []Task {
	return t.tasks(`where p.archived is null and t.status not in ('done','closed') and ? in ('',p.code)
		order by p.code,t.priority,t.number`, project)
}

// Ended 列出每个 project 最近结束的任务。
func (t *Tx) Ended(each int) []Task {
	return t.tasks(`where p.archived is null and t.id in (select id from (select id,row_number() over
		(partition by project order by touched desc,number desc) n from task where status in ('done','closed')) where n<=?)
		order by t.touched desc,t.number desc`, each)
}

func (t *Tx) Detail(id string) Detail {
	d := Detail{Task: t.Task(id)}
	d.Needs = t.tasks("where t.id in (select requires from need where task=?) order by t.id", d.ID)
	d.Followers = column[string](t, "select task from need where requires=? order by task", d.ID)
	d.Files = column[string](t, "select case wide when 1 then '!' else '' end||path from held where task=? order by path", d.ID)
	d.Notes = list(t, func(r *sql.Rows, n *Note) error {
		var evidence string
		err := r.Scan(&n.Kind, &n.Actor, &n.At, &n.Done, &n.Next, &evidence)
		if err == nil {
			n.Evidence = decode(evidence)
		}
		return err
	}, "select kind,actor,at,done,next,evidence from note where task=? order by seq", d.ID)
	d.Events = list(t, func(r *sql.Rows, e *Event) error { return r.Scan(&e.Actor, &e.Action, &e.Detail, &e.At) },
		"select actor,action,detail,at from event where task=? order by seq", d.ID)
	return d
}

func (t *Tx) Search(text, project string) []Task {
	words := strings.Fields(text)
	check(len(words) > 0, "写出要找的词")
	q, args := "where ? in ('',p.code)", []any{project}
	for _, w := range words {
		q += ` and (instr(lower(t.id||' '||t.title||' '||t.body||' '||t.acceptance),lower(?))>0
			or exists(select 1 from note n where n.task=t.id and instr(lower(n.done||' '||n.next||' '||n.evidence),lower(?))>0))`
		args = append(args, w, w)
	}
	return t.tasks(q+" order by t.touched desc limit 30", args...)
}

// Version 每次写入都会变，页面用它判断要不要刷新。
func (t *Tx) Version() int64 { return one[int64](t, "select coalesce(max(seq),0) from event") }
