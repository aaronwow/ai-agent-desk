package store

import (
	"database/sql"
	"maps"
	"slices"
	"strings"
	"time"
)

const staleAfter = 12 * time.Hour

var Label = map[string]string{"todo": "待做", "doing": "进行中", "review": "待验收", "blocked": "卡住", "done": "已完成",
	"closed": "已关闭", "ready": "可领取", "waiting": "等前置", "paused": "已暂停"}

// lane 是查看时算出的分类，在状态之上区分可领取、等前置和已暂停。
const lane = `case when t.paused!='' then 'paused' when t.status!='todo' then t.status
    when exists(select 1 from need n join task r on r.id=n.requires where n.task=t.id and r.status!='done')
    then 'waiting' else 'ready' end`

type Task struct {
	ID         string `json:"id"`
	Project    string `json:"project"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	Acceptance string `json:"acceptance"`
	Status     string `json:"status"`
	Lane       string `json:"lane"`
	Paused     string `json:"paused"`
	Priority   int    `json:"priority"`
	Holder     string `json:"holder"`
	Author     string `json:"author"`
	Revision   int    `json:"revision"`
	MergedInto string `json:"mergedInto"`
	Created    string `json:"created"`
	Touched    string `json:"touched"`
	Stale      bool   `json:"stale"`

	projectID int64
	archived  bool
}

type Note struct {
	Kind     string   `json:"kind"`
	Actor    string   `json:"actor"`
	At       string   `json:"at"`
	Done     string   `json:"done"`
	Next     string   `json:"next"`
	Evidence []string `json:"evidence"`
}

type Event struct {
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Detail string `json:"detail"`
	At     string `json:"at"`
}

type Detail struct {
	Task
	Needs     []Task   `json:"needs"`
	Followers []string `json:"followers"`
	Files     []string `json:"files"`
	Notes     []Note   `json:"notes"`
	Events    []Event  `json:"events"`
}

type TaskEdit struct {
	Title, Body, Acceptance *string
	Priority                *int
	Need, Unneed            []string
}

func (t *Tx) tasks(where string, args ...any) []Task {
	return list(t, func(r *sql.Rows, k *Task) error {
		err := r.Scan(&k.ID, &k.Project, &k.projectID, &k.archived, &k.Title, &k.Body, &k.Acceptance, &k.Status, &k.Lane, &k.Paused,
			&k.Priority, &k.Holder, &k.Author, &k.Revision, &k.MergedInto, &k.Created, &k.Touched)
		if at, e := time.Parse(time.RFC3339, k.Touched); e == nil && k.Status == "doing" {
			k.Stale = time.Since(at) > staleAfter
		}
		return err
	}, `select t.id,p.code,p.id,p.archived is not null,t.title,t.body,t.acceptance,t.status,`+lane+`,t.paused,t.priority,t.holder,
		t.author,t.revision,coalesce(t.merged_into,''),t.created,t.touched from task t join project p on p.id=t.project `+where, args...)
}

func (t *Tx) Task(id string) Task {
	found := t.tasks("where t.id=?", strings.ToUpper(strings.TrimSpace(id)))
	check(len(found) == 1, "没有任务 %s", id)
	return found[0]
}

func (t *Tx) liveTask(id string) Task {
	k := t.Task(id)
	check(!k.archived, "%s 已归档", k.Project)
	return k
}

func (t *Tx) taskAt(id string, rev int) Task {
	k := t.liveTask(id)
	check(rev != 0, "请带上 rev，也就是任务详情里的修订号，现在是 %d", k.Revision)
	check(rev == k.Revision, "%s 已被改过，现在是修订 %d，请先看最新内容", k.ID, k.Revision)
	return k
}

// save 改任务并写日志。set 的键只来自本包，不含外部输入。
func (t *Tx) save(k Task, actor, action string, detail, set map[string]any) Task {
	q, args := "update task set ", []any{}
	for _, name := range slices.Sorted(maps.Keys(set)) {
		q += name + "=?,"
		args = append(args, set[name])
	}
	t.exec(q+"revision=revision+1,touched=? where id=?", append(args, now(), k.ID)...)
	t.record(k.projectID, k.ID, actor, action, detail)
	return t.Task(k.ID)
}

func (t *Tx) waiting(id string) []string {
	return column[string](t, "select t.id from need n join task t on t.id=n.requires where n.task=? and t.status!='done' order by t.id", id)
}

func (t *Tx) addNeed(k Task, requires string) string {
	other := t.liveTask(requires)
	check(other.ID != k.ID, "不能依赖自己")
	check(other.Status != "closed", "%s 已关闭，不能当前置", other.ID)
	loop := one[int](t, `with recursive chain(id) as (select ? union select n.requires from need n join chain c on n.task=c.id)
		select count(*) from chain where id=?`, other.ID, k.ID)
	check(loop == 0, "%s 已经依赖 %s，会互相等待", other.ID, k.ID)
	t.exec("insert or ignore into need values(?,?)", k.ID, other.ID)
	return other.ID
}

func (t *Tx) Create(actor, project string, e TaskEdit) Task {
	p := t.live(project)
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return strings.TrimSpace(*s)
	}
	check(text(e.Title) != "", "标题不能为空")
	priority := 2
	if e.Priority != nil {
		priority = *e.Priority
	}
	check(priority >= 0 && priority <= 3, "优先级是 0 到 3，0 最急")
	number := one[int](t, "update project set counter=counter+1 where id=? returning counter", p.ID)
	t.exec(`insert into task(id,project,number,title,body,acceptance,priority,author,created,touched)
		values(?||'-'||?,?,?,?,?,?,?,?,?,?)`, p.Code, number, p.ID, number, text(e.Title), text(e.Body), text(e.Acceptance), priority, actor, now(), now())
	k := t.tasks("where t.project=? and t.number=?", p.ID, number)[0]
	need := []string{}
	for _, n := range e.Need {
		need = append(need, t.addNeed(k, n))
	}
	t.record(p.ID, k.ID, actor, "create", map[string]any{"title": k.Title, "need": need})
	return t.Task(k.ID)
}

func (t *Tx) Edit(actor, id string, rev int, e TaskEdit) Task {
	k := t.taskAt(id, rev)
	check(k.Status != "done" && k.Status != "closed", "任务已结束，要先重新打开")
	set, before := map[string]any{}, map[string]any{}
	text := func(name string, value *string, old string) {
		if value != nil {
			set[name], before[name] = strings.TrimSpace(*value), old
		}
	}
	text("title", e.Title, k.Title)
	text("body", e.Body, k.Body)
	text("acceptance", e.Acceptance, k.Acceptance)
	check(e.Title == nil || set["title"] != "", "标题不能为空")
	check(k.Status != "review" || len(set) == 0, "正在等验收，标题、说明和验收条件不能改")
	check(e.Acceptance == nil || k.Holder != actor || k.Acceptance == "", "做任务的人不能改已有的验收条件")
	if e.Priority != nil {
		check(*e.Priority >= 0 && *e.Priority <= 3, "优先级是 0 到 3，0 最急")
		set["priority"], before["priority"] = *e.Priority, k.Priority
	}
	links := len(e.Need)+len(e.Unneed) > 0
	check(links || len(set) > 0, "没有要改的内容")
	check(!links || k.Status == "todo" || k.Status == "blocked", "任务已领取，前置不能改")
	for _, n := range e.Unneed {
		check(t.exec("delete from need where task=? and requires=?", k.ID, strings.ToUpper(n)) == 1, "%s 不是 %s 的前置", n, k.ID)
	}
	for _, n := range e.Need {
		t.addNeed(k, n)
	}
	return t.save(k, actor, "edit", map[string]any{"before": before, "after": maps.Clone(set), "need": e.Need, "unneed": e.Unneed}, set)
}

func where(k Task) string {
	if k.Holder != "" {
		return "现在是" + Label[k.Status] + "，在 " + k.Holder + " 手上"
	}
	return "现在是" + Label[k.Status]
}

func (t *Tx) Claim(actor, id string, files []string, noFiles bool) Task {
	k := t.liveTask(id)
	check(k.Status != "doing" || k.Holder != actor, "%s 已经在你手上", k.ID)
	check(k.Status == "todo" || k.Status == "blocked", "%s 不能领取，%s", k.ID, where(k))
	check(k.Paused == "", "已暂停：%s", k.Paused)
	left := t.waiting(k.ID)
	check(len(left) == 0, "前置还没完成：%s", strings.Join(left, "、"))
	check((len(files) > 0) != noFiles, `用 files 写出要改的文件，不改文件就写 "nofiles":true`)
	held := t.occupy(t.live(k.Project), k.ID, files)
	return t.save(k, actor, "claim", map[string]any{"files": held}, map[string]any{"status": "doing", "holder": actor})
}

func (t *Tx) mine(actor, id string) Task {
	k := t.liveTask(id)
	check(k.Status == "doing" && k.Holder == actor, "%s 不在你手上，%s", k.ID, where(k))
	return k
}

func (t *Tx) Adjust(actor, id string, add, drop []string) Task {
	k := t.mine(actor, id)
	p := t.live(k.Project)
	check(len(add)+len(drop) > 0, "写出要增加或放开的文件")
	for _, value := range drop {
		if !typed.MatchString(value) { // 放开时不管它现在是不是目录
			value = "!" + strings.TrimLeft(value, "!")
		}
		check(t.exec("delete from held where task=? and path=?", k.ID, resource(p, value).path) == 1, "没有占用 %s", strings.TrimLeft(value, "!"))
	}
	t.occupy(p, k.ID, add)
	return t.save(k, actor, "files", map[string]any{"add": add, "drop": drop}, nil)
}

func (t *Tx) note(k Task, actor, kind, done, next string, evidence []string) {
	check(strings.TrimSpace(done) != "", "内容不能为空")
	if evidence == nil {
		evidence = []string{}
	}
	t.exec("insert into note(task,kind,actor,at,done,next,evidence) values(?,?,?,?,?,?,?)",
		k.ID, kind, actor, now(), strings.TrimSpace(done), strings.TrimSpace(next), encode(evidence))
}

func (t *Tx) Progress(actor, id, done, next string, evidence []string) Task {
	k := t.mine(actor, id)
	t.note(k, actor, "note", done, next, evidence)
	return t.save(k, actor, "note", nil, nil)
}

func (t *Tx) Finish(actor, id, done string, evidence []string) Task {
	k := t.mine(actor, id)
	check(k.Acceptance != "", "还没有验收条件，先用 edit 补上 accept")
	evidence = slices.DeleteFunc(slices.Clone(evidence), func(e string) bool { return strings.TrimSpace(e) == "" })
	check(len(evidence) > 0, "evidence 至少写一条：文件、链接、提交号或测试结果")
	t.note(k, actor, "finish", done, "", evidence)
	t.free(k.ID)
	return t.save(k, actor, "finish", nil, map[string]any{"status": "review"})
}

func (t *Tx) Handoff(actor, id, done, next string, blocked bool) Task {
	k := t.mine(actor, id)
	check(strings.TrimSpace(next) != "", "next 写明下一步，卡住时写明等什么")
	action, status := "handoff", "todo"
	if blocked {
		action, status = "blocked", "blocked"
	}
	t.note(k, actor, action, done, next, nil)
	t.free(k.ID)
	return t.save(k, actor, action, nil, map[string]any{"status": status, "holder": ""})
}

// Review 验收或退回，同时返回因此可以开始的任务。
func (t *Tx) Review(actor, id string, rev int, reason string, accept bool) (Task, []string) {
	k := t.taskAt(id, rev)
	check(k.Status == "review", "%s 不在等验收，%s", k.ID, where(k))
	check(actor != k.Holder, "不能验收自己的交付，请让另一个 AI 对话或用户来验收")
	action, status := "return", "todo"
	if accept {
		action, status = "accept", "done"
	}
	t.note(k, actor, action, reason, "", nil)
	out := t.save(k, actor, action, map[string]any{"worker": k.Holder}, map[string]any{"status": status, "holder": ""})
	ready := []string{}
	if accept {
		ready = column[string](t, `select t.id from need n join task t on t.id=n.task join project p on p.id=t.project
			where n.requires=? and p.archived is null and `+lane+`='ready' order by t.id`, k.ID)
	}
	return out, ready
}

// Release 收回没人在做的任务。原执行者之后的写入会被拒绝，因为任务已不在他手上。
func (t *Tx) Release(actor, id, reason string) Task {
	k := t.liveTask(id)
	check(k.Status == "doing", "只能收回进行中的任务")
	t.note(k, actor, "release", reason, "", nil)
	t.free(k.ID)
	return t.save(k, actor, "release", map[string]any{"worker": k.Holder}, map[string]any{"status": "todo", "holder": ""})
}

func (t *Tx) Pause(actor, id, reason string) Task {
	k := t.liveTask(id)
	check(k.Status == "todo" || k.Status == "blocked", "只能暂停没人在做的任务")
	reason = strings.TrimSpace(reason)
	check(reason != "", "写明暂停的原因")
	return t.save(k, actor, "pause", map[string]any{"reason": reason}, map[string]any{"paused": reason})
}

func (t *Tx) Resume(actor, id string) Task {
	k := t.liveTask(id)
	check(k.Paused != "", "%s 没有暂停", k.ID)
	return t.save(k, actor, "resume", nil, map[string]any{"paused": ""})
}

// CloseTask 关闭不做的任务，或并入另一个任务。并入后，等它的任务改为等合并后的任务。
func (t *Tx) CloseTask(actor, id string, rev int, reason, into string) Task {
	k := t.taskAt(id, rev)
	check(k.Status == "todo" || k.Status == "blocked", "只能关闭没人在做的任务")
	followers := column[string](t, `select n.task from need n join task t on t.id=n.task
		where n.requires=? and t.status not in ('done','closed') order by n.task`, k.ID)
	var target any
	if into == "" {
		check(len(followers) == 0, "还有任务在等它：%s。先解除前置，或用 into 并入别的任务", strings.Join(followers, "、"))
	} else {
		other := t.liveTask(into)
		check(other.ID != k.ID && other.projectID == k.projectID, "只能并入同一 project 的另一个任务")
		check(other.Status != "closed", "%s 已关闭", other.ID)
		target = other.ID
		t.exec("delete from need where task=? and requires=?", k.ID, other.ID)
		for _, f := range followers {
			t.exec("delete from need where task=? and requires=?", f, k.ID)
			if f != other.ID {
				t.addNeed(t.Task(f), other.ID)
			}
		}
	}
	t.note(k, actor, "close", reason, "", nil)
	return t.save(k, actor, "close", map[string]any{"into": target, "followers": followers},
		map[string]any{"status": "closed", "paused": "", "merged_into": target})
}

func (t *Tx) Reopen(actor, id string, rev int, reason string) Task {
	k := t.taskAt(id, rev)
	check(k.Status == "done" || k.Status == "closed", "任务没有结束")
	t.note(k, actor, "reopen", reason, "", nil)
	return t.save(k, actor, "reopen", map[string]any{"was": k.Status}, map[string]any{"status": "todo", "merged_into": nil})
}
