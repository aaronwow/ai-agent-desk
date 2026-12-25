"""数据与配置。一个项目一个 SQLite 文件，全部放在 .desk/data，不进版本库。"""
import json, sqlite3, time
from contextlib import contextmanager
from pathlib import Path

HOME = Path(__file__).resolve().parents[1]      # <项目>/.desk
ROOT = HOME.parent
DB = HOME / "data" / "desk.sqlite3"
CONFIG = HOME / "config.json"
DEFAULTS = {
    "max_running": 1,       # 同时最多几项在做
    "review_first": True,   # 有待验收的就不能开新任务
    "port": 8766,
    "retro_every": 10,      # 每验收几项就该复盘一次
    "limits": {},           # 操作的耗时上限，单位秒：{"build-client": 300}。超过就提醒
    "checks": [],           # 交付时自动跑：[{"name":"单元测试","when":["src/**"],"cmd":"npm test","minutes":10}]
}

SCHEMA = """
create table task(
  num integer primary key autoincrement, title text not null, goal text not null default '', accept text not null default '',
  role text not null, layer integer not null default 5, prio integer not null default 2, pinned integer not null default 0,
  status text not null check(status in('proposed','todo','running','review','done','blocked','paused','closed')),
  holder text not null default '', scope text not null default '[]', files text not null default '[]', base text not null default '',
  result text not null default '', reason text not null default '', merged integer references task(num),
  created real not null, updated real not null, started real, finished real, spent real not null default 0);
create table need(task integer not null references task(num), onto integer not null references task(num), primary key(task,onto), check(task<>onto));
create table note(num integer primary key autoincrement, task integer not null references task(num), at real not null, who text not null, kind text not null, body text not null);
create table ask(num integer primary key autoincrement, task integer references task(num), at real not null, who text not null,
  target text not null check(target in('lead','user')), question text not null, why text not null default '', options text not null default '[]',
  answer text not null default '', by text not null default '', answered real);
create table fact(num integer primary key autoincrement, key text not null, title text not null, body text not null, bounds text not null default '',
  evidence text not null default '', level text not null check(level in('confirmed','lead','withdrawn')), who text not null, task integer, at real not null);
create table run(num integer primary key autoincrement, at real not null, who text not null, task integer references task(num), op text not null,
  cmd text not null default '', seconds real not null, ok integer not null, remark text not null default '');
create table improve(num integer primary key autoincrement, at real not null, who text not null, kind text not null check(kind in('flow','tool','prompt')),
  title text not null, op text not null default '', status text not null check(status in('proposed','trying','kept','dropped')),
  before real, started real, after real, ended real, result text not null default '');
create table event(num integer primary key autoincrement, at real not null, who text not null, action text not null, task integer, detail text not null);
create trigger event_no_update before update on event begin select raise(abort,'日志只增不改'); end;
create trigger event_no_delete before delete on event begin select raise(abort,'日志只增不改'); end;
create index note_task on note(task);
create index fact_key on fact(key);
"""


class Stop(Exception):
    """规则不允许或参数不对，原样告诉使用者。"""


def config():
    saved = json.loads(CONFIG.read_text("utf-8")) if CONFIG.exists() else {}
    return {**DEFAULTS, **saved}


def save_config(**change):
    saved = json.loads(CONFIG.read_text("utf-8")) if CONFIG.exists() else {}
    saved.update(change)
    CONFIG.write_text(json.dumps(saved, ensure_ascii=False, indent=2) + "\n", "utf-8")


def connect():
    DB.parent.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(DB, timeout=15, isolation_level=None)
    db.row_factory = sqlite3.Row
    db.execute("pragma foreign_keys=on")
    if db.execute("pragma user_version").fetchone()[0] == 0:
        with write(db):
            if db.execute("pragma user_version").fetchone()[0] == 0:
                for part in statements(SCHEMA):
                    db.execute(part)
                db.execute("pragma user_version=1")
    return db


def statements(text):
    part = ""
    for line in text.splitlines(True):
        part += line
        if sqlite3.complete_statement(part):
            yield part
            part = ""


@contextmanager
def write(db):
    """先取得写入锁再检查，检查、修改和日志一起成功或一起撤回。"""
    db.execute("begin immediate")
    try:
        yield
    except BaseException:
        db.execute("rollback")
        raise
    db.execute("commit")


def now():
    return time.time()


def front(path):
    """读手册开头 --- 之间的 key: value。"""
    text = path.read_text("utf-8")
    if not text.startswith("---"):
        return {}
    head = text.split("---", 2)[1]
    return {k.strip(): v.strip() for k, v in (line.split(":", 1) for line in head.splitlines() if ":" in line)}


def extensions():
    out = []
    for file in sorted((HOME / "ext").glob("*/extension.json")):
        out.append({**json.loads(file.read_text("utf-8")), "dir": file.parent})
    return out


def roles():
    """岗位表。没装扩展时只有执行者和验收者。"""
    out = {
        "lead": {"id": "lead", "name": "负责人", "dept": "", "doc": HOME / "prompts" / "lead.md", "review": True},
        "worker": {"id": "worker", "name": "执行者", "dept": "", "doc": None, "review": False},
        "reviewer": {"id": "reviewer", "name": "验收者", "dept": "", "doc": HOME / "prompts" / "review.md", "review": True},
    }
    for ext in extensions():
        for file in sorted((ext["dir"] / "roles").glob("[!_]*.md")):
            head = front(file)
            if head.get("id") != file.stem:
                raise Stop(f"{file} 开头的 id 要与文件名相同")
            out[file.stem] = {"id": file.stem, "name": head["name"], "dept": head["dept"], "doc": file, "review": head.get("review") == "yes"}
    return out


def departments():
    return [{**d, "doc": ext["dir"] / d["doc"] if d.get("doc") else None} for ext in extensions() for d in ext.get("departments", [])]


def operations():
    """扩展列出的、每次都要计时的操作。"""
    return {o["id"]: o for ext in extensions() for o in ext.get("operations", [])}


def rel(path):
    return Path(path).resolve().relative_to(ROOT).as_posix()
