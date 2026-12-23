"""任务库的全部规则。每个写入函数都在 write() 的一个事务里运行，出错就整体撤回。"""
import fnmatch
import json
import os
import re
import sqlite3
from contextlib import closing, contextmanager
from datetime import datetime, timedelta, timezone
from pathlib import Path

VERSION = 1
STALE_HOURS = 12
OPEN = ('todo', 'doing', 'review', 'blocked')
SCHEMA = (
    """create table project(
        id integer primary key, code text not null unique, name text not null,
        root text not null default '', rules text not null default '', shared text not null default '[]',
        counter integer not null default 0, archived text)""",
    """create table task(
        id text primary key, project integer not null references project, number integer not null,
        title text not null, body text not null default '', acceptance text not null default '',
        status text not null default 'todo' check(status in ('todo','doing','review','blocked','done','closed')),
        paused text not null default '', priority integer not null default 2 check(priority between 0 and 3),
        holder text not null default '', author text not null, revision integer not null default 1,
        merged_into text references task, created text not null, touched text not null,
        check((status in ('doing','review')) = (holder != '')), unique(project, number))""",
    "create table need(task text not null references task, requires text not null references task, primary key(task, requires))",
    """create table held(
        task text not null references task, project integer not null references project,
        path text not null, wide integer not null, primary key(task, path))""",
    """create table note(
        seq integer primary key, task text not null references task, kind text not null, actor text not null,
        at text not null, done text not null, next text not null, evidence text not null)""",
    """create table ask(
        id integer primary key, project integer not null references project, task text references task,
        title text not null, why text not null, actor text not null, at text not null, answer text, answered text)""",
    """create table event(
        seq integer primary key, project integer not null references project, task text references task,
        actor text not null, action text not null, detail text not null, at text not null)""",
    "create trigger event_no_update before update on event begin select raise(abort, '记录只增不改'); end",
    "create trigger event_no_delete before delete on event begin select raise(abort, '记录只增不改'); end",
    "create index task_status on task(project, status)",
    "create index note_task on note(task)",
    "create index event_task on event(task)",
)


class Refused(ValueError):
    """规则不允许。信息直接给调用者看。"""


def require(ok, message):
    if not ok:
        raise Refused(message)


def now():
    return datetime.now(timezone.utc).isoformat(timespec='seconds')


def default_path():
    return Path(os.environ.get('AGENTDESK_DB') or Path.home() / '.agentdesk' / 'desk.sqlite3')


# ---------- 连接 ----------

def connect(path):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(path, timeout=15, isolation_level=None)
    try:
        db.row_factory = sqlite3.Row
        db.execute('pragma foreign_keys=on')
        if db.execute('pragma user_version').fetchone()[0] == 0:
            db.execute('begin immediate')
            # 等锁期间别的进程可能已经建好
            if db.execute('pragma user_version').fetchone()[0] == 0:
                require(not db.execute('select 1 from sqlite_master').fetchone(), f'{path} 不是 AgentDesk 的任务库')
                for statement in SCHEMA:
                    db.execute(statement)
                db.execute(f'pragma user_version={VERSION}')
            db.execute('commit')
        found = db.execute('pragma user_version').fetchone()[0]
        require(found == VERSION and db.execute("select 1 from sqlite_master where name='held'").fetchone(),
                f'任务库版本 {found} 与程序版本 {VERSION} 不符')
        return db
    except BaseException:
        db.close()
        raise


@contextmanager
def write(path):
    with closing(connect(path)) as db:
        db.execute('begin immediate')
        try:
            yield db
            db.execute('commit')
        except BaseException:
            if db.in_transaction:
                db.execute('rollback')
            raise


@contextmanager
def read(path):
    with closing(connect(path)) as db:
        db.execute('begin')
        yield db


def rows(db, sql, *args):
    return [dict(r) for r in db.execute(sql, args)]


def record(db, project, task, actor, action, **detail):
    db.execute('insert into event(project,task,actor,action,detail,at) values(?,?,?,?,?,?)',
               (project, task, actor, action, json.dumps(detail, ensure_ascii=False), now()))


# ---------- project ----------

def folder(value):
    path = Path(value).resolve()
    require(path.is_dir(), f'文件夹不存在 {path}')
    return path.as_posix()


def inside(child, parent):
    child, parent = child.casefold().rstrip('/') + '/', parent.casefold().rstrip('/') + '/'
    return child.startswith(parent)


def check_root(db, root, skip=0):
    for r in db.execute("select code,root from project where root!='' and archived is null and id!=?", (skip,)):
        require(not inside(root, r['root']) and not inside(r['root'], root),
                f"文件夹与 {r['code']} 的 {r['root']} 重叠，同一个文件会归两个 project 管")


def get_project(db, code):
    found = rows(db, 'select * from project where code=?', code.upper())
    require(found, f'没有 project {code}')
    return found[0]


def live_project(db, code):
    project = get_project(db, code)
    require(not project['archived'], f"{project['code']} 已归档")
    return project


def locate(db, cwd):
    """按当前文件夹认出 project。登记的文件夹互不重叠，所以最多一个。"""
    cwd = Path(cwd).resolve().as_posix()
    for r in rows(db, "select * from project where root!='' and archived is null"):
        if inside(cwd, r['root']):
            return r
    return None


def add_project(db, actor, code, name, root='', rules='', shared=()):
    code = code.upper()
    require(re.fullmatch(r'[A-Z][A-Z0-9]{1,11}', code), '编号用 2 至 12 位字母或数字，以字母开头')
    require(name.strip(), '名称不能为空')
    require(not db.execute('select 1 from project where code=?', (code,)).fetchone(), f'编号 {code} 已存在')
    if root:
        root = folder(root)
        check_root(db, root)
    pid = db.execute('insert into project(code,name,root,rules,shared) values(?,?,?,?,?)',
                     (code, name.strip(), root, rules, json.dumps(patterns(shared), ensure_ascii=False))).lastrowid
    record(db, pid, None, actor, 'project-add', code=code, name=name, root=root)
    return get_project(db, code)


def edit_project(db, actor, code, name=None, root=None, rules=None, shared=None):
    project = live_project(db, code)
    new = {}
    if name is not None:
        require(name.strip(), '名称不能为空')
        new['name'] = name.strip()
    if root is not None:
        new['root'] = folder(root) if root else ''
        if root:
            check_root(db, new['root'], project['id'])
    if rules is not None:
        new['rules'] = rules
    if shared is not None:
        new['shared'] = json.dumps(patterns(shared), ensure_ascii=False)
    update(db, 'project', project, new)
    record(db, project['id'], None, actor, 'project-edit', before={k: project[k] for k in new}, after=new)
    return get_project(db, code)


def archive_project(db, actor, code, restore=False):
    project = get_project(db, code)
    if restore:
        require(project['archived'], '没有归档')
        if project['root']:
            check_root(db, project['root'], project['id'])
    else:
        require(not project['archived'], '已经归档')
        busy = [r['id'] for r in db.execute("select id from task where project=? and status in ('doing','review')", (project['id'],))]
        require(not busy, '还有进行中或待验收的任务 ' + '、'.join(busy))
    db.execute('update project set archived=? where id=?', (None if restore else now(), project['id']))
    record(db, project['id'], None, actor, 'project-restore' if restore else 'project-archive')
    return get_project(db, code)


def update(db, table, row, new):
    require(new, '没有要改的内容')
    db.execute(f"update {table} set {','.join(k + '=?' for k in new)} where id=?", (*new.values(), row['id']))


# ---------- 文件占用 ----------

def patterns(values):
    return sorted({v.strip().replace('\\', '/').casefold() for v in values if v.strip()})


def resource(project, value):
    """返回 (键, 是否整个目录)。文件写相对 project 文件夹的路径，其他资源写成 类型:名称。"""
    raw = value.strip()
    wide = raw.startswith('!')
    text = raw.lstrip('!').strip().replace('\\', '/')
    require(text, '占用的内容不能为空')
    if re.match(r'[A-Za-z][A-Za-z0-9_-]+:[^/]', text):
        require(not wide, '只有目录能加 !')
        return text.casefold(), False
    if re.match(r'[A-Za-z]:/', text) or text.startswith('/'):
        require(project['root'] and inside(text, project['root']), f'路径不在 {project["code"]} 的文件夹内 {value}')
        text = text[len(project['root'].rstrip('/')):].lstrip('/')
    # Claude Code 的工作树是同一份代码的另一个副本，按原文件算
    text = re.sub(r'^\.claude/worktrees/[^/]+/', '', text)
    slash = text.endswith('/')
    parts = [p for p in text.split('/') if p not in ('', '.')]
    require(parts, '不能占用整个 project')
    require(all(p != '..' and ':' not in p and p == p.rstrip('. ') for p in parts), f'路径无效 {value}')
    require(not any(c in text for c in '*?'), f'写具体文件，不能用通配符 {value}')
    text = '/'.join(parts)
    is_folder = slash or bool(project['root'] and (Path(project['root']) / text).is_dir())
    require(wide or not is_folder, f'{text} 是目录。请列出实际要改的文件，确实要占整个目录就写成 !{text}')
    return text.casefold(), wide


def is_shared(project, path, wide):
    return not wide and any(fnmatch.fnmatchcase(path, p) for p in json.loads(project['shared']))


def overlap(project, a, b):
    """两项占用是否冲突。共用文件可以同时改，也可以位于别人占用的目录里。"""
    (pa, wa), (pb, wb) = a, b
    if is_shared(project, pa, wa) or is_shared(project, pb, wb):
        return False
    return pa == pb or (wa and pb.startswith(pa + '/')) or (wb and pa.startswith(pb + '/'))


def conflicts(db, project, wanted, skip=''):
    found = []
    for r in db.execute('select h.*,t.holder,t.title from held h join task t on t.id=h.task where h.project=? and h.task!=? order by h.task',
                        (project['id'], skip)):
        for item in wanted:
            if overlap(project, item, (r['path'], bool(r['wide']))):
                found.append(dict(want=item[0], path=r['path'], task=r['task'], title=r['title'], holder=r['holder']))
    return found


def occupy(db, project, task, files):
    wanted = sorted({resource(project, f) for f in files})
    hit = conflicts(db, project, wanted, task)
    require(not hit, '文件被占用：' + '；'.join(f"{h['want']} 在 {h['task']}（{h['holder']}）手上" for h in hit))
    for path, wide in wanted:
        db.execute('insert into held values(?,?,?,?) on conflict(task,path) do update set wide=max(wide,excluded.wide)',
                   (task, project['id'], path, wide))
    return [('!' if w else '') + p for p, w in wanted]


def free(db, task):
    db.execute('delete from held where task=?', (task,))


# ---------- 任务 ----------

def get_task(db, key):
    found = rows(db, """select t.*,p.code,p.archived from task t join project p on p.id=t.project where t.id=?""", key.upper())
    require(found, f'没有任务 {key}')
    return found[0]


def live_task(db, key, rev=None):
    task = get_task(db, key)
    require(not task['archived'], f"{task['code']} 已归档")
    require(rev is None or rev == task['revision'],
            f"{task['id']} 已被改过，现在是修订 {task['revision']}。先运行 show {task['id']} 看最新内容")
    return task


def save(db, task, actor, action, detail=None, **new):
    db.execute(f"update task set {''.join(k + '=?,' for k in new)}revision=revision+1,touched=? where id=?",
               (*new.values(), now(), task['id']))
    record(db, task['project'], task['id'], actor, action, **(detail or {}))
    return get_task(db, task['id'])


def waiting(db, key):
    """还没完成的前置。关掉的前置也算没完成，合并掉的看合并后的任务。"""
    return [r['id'] for r in db.execute("""select t.id from need n join task t on t.id=n.requires
        where n.task=? and t.status!='done' order by t.id""", (key,))]


def add_need(db, task, requires):
    other = live_task(db, requires)
    require(other['id'] != task['id'], '不能依赖自己')
    require(other['status'] != 'closed', f"{other['id']} 已关闭，不能当前置")
    loop = db.execute("""with recursive chain(id) as (select ? union select n.requires from need n join chain c on n.task=c.id)
        select 1 from chain where id=?""", (other['id'], task['id'])).fetchone()
    require(not loop, f"{other['id']} 已经依赖 {task['id']}，会互相等待")
    db.execute('insert or ignore into need values(?,?)', (task['id'], other['id']))
    return other['id']


def create(db, actor, code, title, body='', acceptance='', priority=2, needs=()):
    project = live_project(db, code)
    require(title.strip(), '标题不能为空')
    db.execute('update project set counter=counter+1 where id=?', (project['id'],))
    number = project['counter'] + 1
    key = f"{project['code']}-{number}"
    db.execute("""insert into task(id,project,number,title,body,acceptance,priority,author,created,touched)
        values(?,?,?,?,?,?,?,?,?,?)""", (key, project['id'], number, title.strip(), body, acceptance, priority, actor, now(), now()))
    task = get_task(db, key)
    linked = [add_need(db, task, n) for n in needs]
    record(db, project['id'], key, actor, 'create', title=title.strip(), needs=linked)
    return task


def edit(db, actor, key, rev, title=None, body=None, acceptance=None, priority=None, need=(), unneed=()):
    task = live_task(db, key, rev)
    require(task['status'] in OPEN, '任务已结束，先用 reopen 重新打开')
    text = {k: v for k, v in dict(title=title, body=body, acceptance=acceptance).items() if v is not None}
    require('title' not in text or text['title'].strip(), '标题不能为空')
    if task['status'] == 'review':
        require(not text, '正在等验收，标题、说明和验收条件不能改')
    if 'acceptance' in text and task['status'] == 'doing':
        require(actor != task['holder'] or not task['acceptance'], '做任务的人不能改已有的验收条件')
    new = dict(text)
    if priority is not None:
        new['priority'] = priority
    require(new or need or unneed, '没有要改的内容')
    if need or unneed:
        require(task['status'] in ('todo', 'blocked'), '任务已领取，前置不能改')
    for n in unneed:
        gone = db.execute('delete from need where task=? and requires=?', (task['id'], n.upper())).rowcount
        require(gone, f"{n} 不是 {task['id']} 的前置")
    linked = [add_need(db, task, n) for n in need]
    return save(db, task, actor, 'edit', dict(before={k: task[k] for k in new}, after=new, need=linked,
                                              unneed=[n.upper() for n in unneed]), **new)


def claim(db, actor, key, files, no_files=False):
    task = live_task(db, key)
    require(task['status'] != 'doing' or task['holder'] != actor, f"{task['id']} 已经在你手上")
    require(task['status'] in ('todo', 'blocked'), f"{task['id']} 不能领取，现在是{LABEL[task['status']]}"
            + (f"，在 {task['holder']} 手上" if task['holder'] else ''))
    require(not task['paused'], f"已暂停：{task['paused']}")
    left = waiting(db, task['id'])
    require(not left, '前置还没完成：' + '、'.join(left))
    require(bool(files) != no_files, '用 --files 写出要改的文件，不改文件就用 --no-files')
    paths = occupy(db, live_project(db, task['code']), task['id'], files)
    return save(db, task, actor, 'claim', dict(files=paths), status='doing', holder=actor)


def mine(db, actor, key):
    task = live_task(db, key)
    require(task['status'] == 'doing' and task['holder'] == actor,
            f"{task['id']} 不在你手上，现在是{LABEL[task['status']]}" + (f"，执行者 {task['holder']}" if task['holder'] else ''))
    return task


def adjust(db, actor, key, add=(), drop=()):
    task = mine(db, actor, key)
    project = live_project(db, task['code'])
    require(add or drop, '写出要增加或放开的文件')
    held = {r['path'] for r in db.execute('select path from held where task=?', (task['id'],))}
    gone = []
    for value in drop:
        # 放开时不关心现在是不是目录
        path = resource(project, '!' + value.lstrip('!'))[0] if not re.match(r'[A-Za-z][A-Za-z0-9_-]+:[^/]', value) else value.casefold()
        require(path in held, f'没有占用 {value}')
        db.execute('delete from held where task=? and path=?', (task['id'], path))
        gone.append(path)
    added = occupy(db, project, task['id'], add) if add else []
    return save(db, task, actor, 'files', dict(add=added, drop=gone))


def add_note(db, task, actor, kind, done, next_='', evidence=()):
    require(done.strip(), '内容不能为空')
    db.execute('insert into note(task,kind,actor,at,done,next,evidence) values(?,?,?,?,?,?,?)',
               (task['id'], kind, actor, now(), done.strip(), next_.strip(), json.dumps(list(evidence), ensure_ascii=False)))


def progress(db, actor, key, done, next_='', evidence=()):
    task = mine(db, actor, key)
    add_note(db, task, actor, 'note', done, next_, evidence)
    return save(db, task, actor, 'note')


def finish(db, actor, key, done, evidence):
    task = mine(db, actor, key)
    require(task['acceptance'].strip(), f"还没有验收条件，先用 edit {task['id']} 补上")
    evidence = [e for e in evidence if e.strip()]
    require(evidence, '至少附一条证据：文件、链接、提交号或测试结果')
    add_note(db, task, actor, 'finish', done, '', evidence)
    free(db, task['id'])
    return save(db, task, actor, 'finish', status='review')


def handoff(db, actor, key, done, next_, blocked=False):
    task = mine(db, actor, key)
    require(next_.strip(), '写明下一步，卡住时写明等什么')
    add_note(db, task, actor, 'blocked' if blocked else 'handoff', done, next_)
    free(db, task['id'])
    return save(db, task, actor, 'blocked' if blocked else 'handoff', status='blocked' if blocked else 'todo', holder='')


def review(db, actor, key, rev, reason, accept):
    task = live_task(db, key, rev)
    require(task['status'] == 'review', f"{task['id']} 不在等验收，现在是{LABEL[task['status']]}")
    require(actor != task['holder'], '不能验收自己的交付，换一个 AI 会话或由你本人验收')
    require(reason.strip(), '写明核对了什么' if accept else '写明要改什么')
    add_note(db, task, actor, 'accept' if accept else 'return', reason)
    task = save(db, task, actor, 'accept' if accept else 'return', dict(worker=task['holder']),
                status='done' if accept else 'todo', holder='')
    task['ready'] = [r['task'] for r in db.execute("""select n.task from need n join task t on t.id=n.task
        where n.requires=? and t.status in ('todo','blocked')""", (task['id'],)) if not waiting(db, r['task'])] if accept else []
    return task


def release(db, actor, key, reason):
    """收回一个没人在做的任务。原执行者之后的写入会被拒绝，因为任务已不在他手上。"""
    task = live_task(db, key)
    require(task['status'] == 'doing', '只能收回进行中的任务')
    require(reason.strip(), '写明收回的原因')
    add_note(db, task, actor, 'release', reason)
    free(db, task['id'])
    return save(db, task, actor, 'release', dict(worker=task['holder']), status='todo', holder='')


def pause(db, actor, key, reason):
    task = live_task(db, key)
    require(task['status'] in ('todo', 'blocked'), '只能暂停没人在做的任务')
    require(reason.strip(), '写明暂停的原因')
    return save(db, task, actor, 'pause', dict(reason=reason), paused=reason.strip())


def resume(db, actor, key):
    task = live_task(db, key)
    require(task['paused'], '没有暂停')
    return save(db, task, actor, 'resume', paused='')


def close(db, actor, key, rev, reason, into=None):
    """不做了，或并入另一个任务。并入后，等它的任务改为等合并后的任务。"""
    task = live_task(db, key, rev)
    require(task['status'] in ('todo', 'blocked'), '只能关闭没人在做的任务')
    require(reason.strip(), '写明关闭的原因')
    followers = [r['task'] for r in db.execute("""select n.task from need n join task t on t.id=n.task
        where n.requires=? and t.status in ('todo','doing','review','blocked') order by n.task""", (task['id'],))]
    target = None
    if into:
        other = live_task(db, into)
        require(other['id'] != task['id'] and other['project'] == task['project'], '只能并入同一 project 的另一个任务')
        require(other['status'] != 'closed', f"{other['id']} 已关闭")
        target = other['id']
        db.execute('delete from need where task=? and requires=?', (task['id'], target))
        for f in followers:
            db.execute('delete from need where task=? and requires=?', (f, task['id']))
            if f != target:
                add_need(db, get_task(db, f), target)
    else:
        require(not followers, '还有任务在等它：' + '、'.join(followers) + '。先解除前置，或用 --into 并入别的任务')
    add_note(db, task, actor, 'close', reason)
    return save(db, task, actor, 'close', dict(into=target, moved=followers if into else []),
                status='closed', paused='', merged_into=target)


def reopen(db, actor, key, rev, reason):
    task = live_task(db, key, rev)
    require(task['status'] in ('done', 'closed'), '任务没有结束')
    require(reason.strip(), '写明重新打开的原因')
    add_note(db, task, actor, 'reopen', reason)
    return save(db, task, actor, 'reopen', dict(was=task['status']), status='todo', merged_into=None)


# ---------- 等用户处理 ----------

def add_ask(db, actor, code, title, why, task=None):
    project = live_project(db, code)
    require(title.strip() and why.strip(), '写明要用户做什么和原因')
    if task:
        task = live_task(db, task)
        require(task['project'] == project['id'], '任务不属于这个 project')
        task = task['id']
    number = db.execute('insert into ask(project,task,title,why,actor,at) values(?,?,?,?,?,?)',
                        (project['id'], task, title.strip(), why.strip(), actor, now())).lastrowid
    record(db, project['id'], task, actor, 'ask', number=number, title=title.strip())
    return number


def answer(db, actor, number, text):
    found = rows(db, 'select * from ask where id=?', number)
    require(found, f'没有第 {number} 件事')
    require(found[0]['answer'] is None, '已经处理过')
    require(text.strip(), '写明用户的答复')
    db.execute('update ask set answer=?,answered=? where id=?', (text.strip(), now(), number))
    record(db, found[0]['project'], found[0]['task'], actor, 'answer', number=number, answer=text.strip())
    return found[0]


# ---------- 查看 ----------

LABEL = dict(todo='待做', doing='进行中', review='待验收', blocked='卡住', done='已完成', closed='已关闭')
LANES = dict(ready='可领取', waiting='等前置', doing='进行中', review='待验收', blocked='卡住', paused='已暂停')
LANE = """case when t.paused!='' then 'paused' when t.status!='todo' then t.status
    when exists(select 1 from need n join task r on r.id=n.requires where n.task=t.id and r.status!='done')
    then 'waiting' else 'ready' end"""


def board(db, project=None):
    """没结束的任务，已排好序。不给 project 就是全部。"""
    return rows(db, f"""select t.*,p.code,{LANE} lane from task t join project p on p.id=t.project
        where p.archived is null and t.status not in ('done','closed') and (? is null or p.id=?)
        order by p.code,t.priority,t.number""", project, project)


def projects(db, archived=False):
    return rows(db, 'select * from project where (archived is not null)=? order by code', int(archived))


def asks(db, project=None):
    return rows(db, """select a.*,p.code from ask a join project p on p.id=a.project
        where a.answer is null and p.archived is null and (? is null or p.id=?) order by a.id""", project, project)


def is_stale(task):
    return datetime.fromisoformat(task['touched']) < datetime.now(timezone.utc) - timedelta(hours=STALE_HOURS)


def holdings(db, project):
    return rows(db, """select h.*,t.holder,t.title,t.touched from held h join task t on t.id=h.task
        where h.project=? order by h.task,h.path""", project)


def detail(db, key):
    task = get_task(db, key)
    task['lane'] = db.execute(f'select {LANE} from task t where t.id=?', (task['id'],)).fetchone()[0]
    task['needs'] = rows(db, 'select t.id,t.title,t.status from need n join task t on t.id=n.requires where n.task=? order by t.id', task['id'])
    task['followers'] = [r[0] for r in db.execute('select task from need where requires=? order by task', (task['id'],))]
    task['files'] = [('!' if r['wide'] else '') + r['path'] for r in db.execute('select * from held where task=? order by path', (task['id'],))]
    task['notes'] = rows(db, 'select * from note where task=? order by seq', task['id'])
    for n in task['notes']:
        n['evidence'] = json.loads(n['evidence'])
    return task


def search(db, text, project=None):
    words = [w for w in text.split() if w]
    require(words, '写出要找的词')
    clause = ' and '.join("""(instr(lower(t.id||' '||t.title||' '||t.body||' '||t.acceptance),lower(?))>0
        or exists(select 1 from note n where n.task=t.id and instr(lower(n.done||' '||n.next||' '||n.evidence),lower(?))>0))""" for _ in words)
    return rows(db, f"""select t.*,p.code from task t join project p on p.id=t.project
        where (? is null or p.id=?) and {clause} order by t.touched desc limit 30""",
                project, project, *[w for w in words for _ in (0, 1)])


def history(db, key):
    return rows(db, 'select * from event where task=? order by seq', get_task(db, key)['id'])


def backup(path, dest):
    dest = Path(dest)
    require(not dest.exists(), f'{dest} 已存在')
    with closing(connect(path)) as db, closing(sqlite3.connect(dest)) as out:
        db.backup(out)
        require(out.execute('pragma integrity_check').fetchone()[0] == 'ok', '备份检查没通过')
    return dest
