"""AgentDesk 本机版：一个命令管理多个 project 的任务。

不带参数运行，查看所有 project 的情况。
任意文字参数都可以写成 @文件 从 UTF-8 文件读取，写成 - 从标准输入读取。
"""
import argparse
import json
import os
import re
import sqlite3
import sys
from datetime import datetime
from pathlib import Path

import store

ME = Path(__file__).resolve().as_posix()


def text(value):
    if value == '-':
        return sys.stdin.buffer.read().decode('utf-8-sig').strip()
    if value.startswith('@'):
        try:
            return Path(value[1:]).read_text(encoding='utf-8-sig').strip()
        except OSError as e:
            raise argparse.ArgumentTypeError(f'读不到文件 {value[1:]}') from e
    return value


def who(explicit):
    """每个 AI 会话有自己的身份。Claude Code 和 Codex 的会话编号能自动认出来。"""
    name = explicit or os.environ.get('AGENTDESK_AGENT')
    if not name:
        for kind, variable in (('codex', 'CODEX_THREAD_ID'), ('claude', 'CLAUDE_CODE_SESSION_ID')):
            if os.environ.get(variable):
                name = f'{kind}-{os.environ[variable]}'
                break
    store.require(name, '认不出你是谁，请加 --agent 名字')
    store.require(re.fullmatch(r'[\w.:@-]{1,96}', name), '名字只能用文字、数字和 _ . : @ -，最多 96 位')
    return name


def local(at):
    return datetime.fromisoformat(at).astimezone().strftime('%m-%d %H:%M')


def short(name):
    return re.sub(r'^((?:claude|codex)-[0-9a-f]{8})[0-9a-f-]{20,}$', r'\1', name)


# ---------- 显示 ----------

def line(task):
    tail = [f"P{task['priority']}"]
    if task['holder']:
        tail.append(short(task['holder']))
    if task['status'] == 'doing' and store.is_stale(task):
        tail.append(f"超过 {store.STALE_HOURS} 小时没动静")
    if task['paused']:
        tail.append(task['paused'])
    return f"  {task['id']}  {task['title']}  ({'，'.join(tail)})"


def ask_line(a):
    return f"  第 {a['id']} 件 [{a['task'] or a['code']}] {a['title']}：{a['why']}"


def show_all(db):
    found = store.projects(db)
    if not found:
        return f'还没有 project。新建：python "{ME}" project add 编号 名称 --root 文件夹'
    tasks, asks = store.board(db), store.asks(db)
    out = []
    if asks:
        out += ['等你处理'] + [ask_line(a) for a in asks] + ['']
    for p in found:
        own = [t for t in tasks if t['code'] == p['code']]
        counts = [f"{label} {n}" for lane, label in store.LANES.items() if (n := sum(t['lane'] == lane for t in own))]
        out.append(f"{p['code']}  {p['name']}  {'，'.join(counts) or '没有未完成的任务'}")
        out += [line(t) + ' ' + store.LANES[t['lane']] for t in own if t['lane'] in ('doing', 'review', 'blocked')]
    return '\n'.join(out)


def show_project(db, project, limit):
    out = [f"{project['code']}  {project['name']}", f"文件夹  {project['root'] or '未设置'}"]
    if project['rules']:
        out += ['规则', project['rules']]
    shared = json.loads(project['shared'])
    if shared:
        out.append('可同时改的共用文件  ' + '、'.join(shared))
    asks = store.asks(db, project['id'])
    if asks:
        out += ['', '等用户处理'] + [ask_line(a) for a in asks]
    tasks = store.board(db, project['id'])
    for lane, label in store.LANES.items():
        own = [t for t in tasks if t['lane'] == lane]
        if own:
            out += ['', f'{label} {len(own)}'] + [line(t) for t in own[:limit]]
            if len(own) > limit:
                out.append(f'  还有 {len(own) - limit} 个，加 --all 全部列出')
    if not tasks:
        out += ['', '没有未完成的任务']
    return '\n'.join(out)


KIND = dict(note='进展', finish='交付', handoff='交接', blocked='卡住', accept='验收通过', close='关闭',
            release='收回', reopen='重新打开')
KIND['return'] = '退回'


def show_task(db, key, full):
    t = store.detail(db, key)
    state = store.LANES.get(t['lane']) or store.LABEL[t['status']]
    out = [f"{t['id']}  {t['title']}", f"{state} · P{t['priority']} · 修订 {t['revision']}"
           + (f" · 执行者 {short(t['holder'])}" if t['holder'] else '')]
    if t['paused']:
        out.append('暂停原因  ' + t['paused'])
    if t['merged_into']:
        out.append('已并入  ' + t['merged_into'])
    if t['body']:
        out += ['', '说明', t['body']]
    out += ['', '验收条件', t['acceptance'] or '还没写，交付前要补上']
    if t['needs']:
        out += ['', '前置'] + [f"  {n['id']}  {n['title']}  {store.LABEL[n['status']]}" for n in t['needs']]
    if t['followers']:
        out.append('在等它的任务  ' + '、'.join(t['followers']))
    if t['files']:
        out.append('正在占用  ' + '、'.join(t['files']))
    notes = t['notes'] if full else t['notes'][-3:]
    if notes:
        out += ['', f'记录（最近 {len(notes)} 条，共 {len(t["notes"])} 条）']
        for n in notes:
            out.append(f"  {local(n['at'])} {short(n['actor'])} {KIND[n['kind']]}：{n['done']}")
            if n['next']:
                out.append('    下一步：' + n['next'])
            out += ['    证据：' + e for e in n['evidence']]
    return '\n'.join(out)


def show_locks(db, project, files):
    if files:
        wanted = [store.resource(project, f) for f in files]
        hit = store.conflicts(db, project, wanted)
        return '\n'.join(f"  {h['want']} 被 {h['task']}（{short(h['holder'])}）占用  {h['title']}" for h in hit) or '都没人占用'
    held = store.holdings(db, project['id'])
    return '\n'.join(f"  {'!' if h['wide'] else ''}{h['path']}  {h['task']}（{short(h['holder'])}，最后更新 {local(h['touched'])}）"
                     for h in held) or '没有文件被占用'


def guide():
    return f"""## 任务管理

这个项目的任务用 AgentDesk 管理。开始前运行 `python "{ME}" here` 查看规则和可做的任务，用 `--help` 查看其他命令。

- 改文件前先领取：`claim 任务编号 --files 要改的文件`。中途要改别的文件，先用 `files 任务编号 --add 文件`。
- 做完用 `finish`，中途停手用 `handoff`，卡住用 `handoff --blocked`。
- 不能验收自己的交付，也不要换名字来绕过。子 Agent 单独领任务时，每个都加 `--agent 自己的名字`。
- 需要用户决定的事用 `ask` 登记。"""


# ---------- 命令 ----------

def build():
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument('--agent', default=argparse.SUPPRESS, help='你的名字。Claude Code 和 Codex 会自动识别')
    scoped = argparse.ArgumentParser(add_help=False)
    scoped.add_argument('-p', '--project', default=argparse.SUPPRESS, help='project 编号，默认按当前文件夹识别')
    top = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter, parents=[common, scoped])
    sub = top.add_subparsers(dest='cmd', metavar='命令')

    def add(name, help_, *parents):
        return sub.add_parser(name, help=help_, description=help_, parents=[common, *parents])

    def files(c, *names, **kw):
        c.add_argument(*names, nargs='+', action='extend', default=[], metavar='文件', **kw)

    c = add('here', '当前 project 的规则和任务', scoped)
    c.add_argument('--all', action='store_true', help='列出全部任务')
    c = add('show', '一个任务的详情')
    c.add_argument('id')
    c.add_argument('--full', action='store_true', help='显示全部记录')
    c = add('find', '搜索任务，包括已完成的', scoped)
    c.add_argument('text')
    c.add_argument('--everywhere', action='store_true', help='搜索所有 project')
    c = add('locks', '谁占用了哪些文件', scoped)
    c.add_argument('files', nargs='*', help='只检查这些文件')
    c = add('history', '一个任务的全部操作')
    c.add_argument('id')

    c = add('add', '新建任务', scoped)
    c.add_argument('title', type=text)
    c.add_argument('--body', type=text, default='', help='说明')
    c.add_argument('--accept', type=text, default='', help='验收条件')
    c.add_argument('--priority', type=int, choices=range(4), default=2, help='0 最急，3 最不急')
    c.add_argument('--need', nargs='+', action='extend', default=[], metavar='编号', help='要先完成的任务，可以是别的 project 的')
    c = add('edit', '修改任务')
    c.add_argument('id')
    c.add_argument('rev', type=int, help='show 里看到的修订号')
    c.add_argument('--title', type=text)
    c.add_argument('--body', type=text)
    c.add_argument('--accept', type=text)
    c.add_argument('--priority', type=int, choices=range(4))
    c.add_argument('--need', nargs='+', action='extend', default=[], metavar='编号')
    c.add_argument('--unneed', nargs='+', action='extend', default=[], metavar='编号', help='解除前置')

    c = add('claim', '领取任务并占用要改的文件')
    c.add_argument('id')
    files(c, '--files', help='相对 project 文件夹的路径。整个目录写成 !目录，其他资源写成 类型:名称')
    c.add_argument('--no-files', action='store_true', help='这个任务不改文件')
    c = add('files', '调整手上任务占用的文件')
    c.add_argument('id')
    files(c, '--add')
    files(c, '--drop')
    c = add('note', '记录进展')
    c.add_argument('id')
    c.add_argument('done', type=text)
    c.add_argument('--next', type=text, default='')
    c.add_argument('--evidence', nargs='+', action='extend', default=[])
    c = add('finish', '交付，等别人验收')
    c.add_argument('id')
    c.add_argument('done', type=text)
    c.add_argument('--evidence', nargs='+', action='extend', default=[], help='文件、链接、提交号或测试结果')
    c = add('handoff', '停手并交给下一个人')
    c.add_argument('id')
    c.add_argument('done', type=text)
    c.add_argument('--next', type=text, required=True, help='下一步，卡住时写等什么')
    c.add_argument('--blocked', action='store_true', help='卡住了，暂时做不下去')

    for name, help_, what in (('accept', '验收通过', '核对了什么'), ('return', '退回重做', '要改什么'),
                              ('reopen', '重新打开已结束的任务', '原因'), ('close', '关闭不做的任务', '原因')):
        c = add(name, help_)
        c.add_argument('id')
        c.add_argument('rev', type=int, help='show 里看到的修订号')
        c.add_argument('reason', type=text, help=what)
        if name == 'close':
            c.add_argument('--into', metavar='编号', help='内容并入这个任务')
    for name, help_ in (('release', '收回没人在做的任务'), ('pause', '暂停任务')):
        c = add(name, help_)
        c.add_argument('id')
        c.add_argument('reason', type=text)
    add('resume', '恢复暂停的任务').add_argument('id')

    c = add('ask', '登记一件等用户处理的事', scoped)
    c.add_argument('title', type=text)
    c.add_argument('--why', type=text, required=True)
    c.add_argument('--task')
    c = add('answer', '记录用户的答复')
    c.add_argument('number', type=int)
    c.add_argument('text', type=text)

    c = add('project', '新建、修改、归档 project')
    ps = c.add_subparsers(dest='sub', required=True, metavar='操作')
    for name, help_ in (('add', '新建'), ('edit', '修改')):
        c = ps.add_parser(name, help=help_, parents=[common])
        c.add_argument('code', help='编号，例如 SHOP')
        if name == 'add':
            c.add_argument('name', type=text)
        else:
            c.add_argument('--name', type=text)
        c.add_argument('--root', help='project 的文件夹')
        c.add_argument('--rules', type=text, help='每个 AI 开始前都会看到的规则')
        c.add_argument('--shared', nargs='*', help='可同时改的文件，支持通配符，例如 "*.md"')
    ps.add_parser('list', help='列出全部，含已归档', parents=[common])
    for name, help_ in (('archive', '归档'), ('restore', '恢复归档')):
        ps.add_parser(name, help=help_, parents=[common]).add_argument('code')
    add('guide', '给各项目 AGENTS.md 或 CLAUDE.md 用的说明')
    add('backup', '备份任务库').add_argument('file')
    return top


def current(db, args):
    code = getattr(args, 'project', None)
    if code:
        return store.live_project(db, code)
    found = store.locate(db, Path.cwd())
    store.require(found, '当前文件夹不属于任何 project，请加 -p 编号。已有：'
                  + ('、'.join(p['code'] for p in store.projects(db)) or '无'))
    return found


READS = (None, 'here', 'show', 'find', 'locks', 'history')


def look(db, a):
    if a.cmd is None:
        return show_project(db, current(db, a), 15) if hasattr(a, 'project') else show_all(db)
    if a.cmd == 'here':
        return show_project(db, current(db, a), 10 ** 6 if a.all else 15)
    if a.cmd == 'show':
        return show_task(db, a.id, a.full)
    if a.cmd == 'find':
        found = store.search(db, a.text, None if a.everywhere else current(db, a)['id'])
        return '\n'.join(f"  {t['id']}  {t['title']}  {store.LABEL[t['status']]}" for t in found) or '没有找到'
    if a.cmd == 'locks':
        return show_locks(db, current(db, a), a.files)
    return '\n'.join(f"  {local(e['at'])} {short(e['actor'])} {e['action']} {e['detail']}" for e in store.history(db, a.id))


def change(db, a, me):
    if a.cmd == 'project':
        if a.sub == 'add':
            p = store.add_project(db, me, a.code, a.name, a.root or '', a.rules or '', a.shared or ())
            return f"已新建 {p['code']}。把下面这段放进它的 AGENTS.md 或 CLAUDE.md，AI 就会自己用：\n\n{guide()}"
        if a.sub == 'edit':
            return f"已更新 {store.edit_project(db, me, a.code, a.name, a.root, a.rules, a.shared)['code']}"
        p = store.archive_project(db, me, a.code, a.sub == 'restore')
        return f"已{'恢复' if a.sub == 'restore' else '归档'} {p['code']}"
    if a.cmd == 'ask':
        return f"已登记，第 {store.add_ask(db, me, current(db, a)['code'], a.title, a.why, a.task)} 件"
    if a.cmd == 'answer':
        store.answer(db, me, a.number, a.text)
        return f'第 {a.number} 件已处理'
    if a.cmd == 'add':
        t = store.create(db, me, current(db, a)['code'], a.title, a.body, a.accept, a.priority, a.need)
        return f"已新建 {t['id']}，修订 {t['revision']}"
    if a.cmd == 'edit':
        t = store.edit(db, me, a.id, a.rev, a.title, a.body, a.accept, a.priority, a.need, a.unneed)
    elif a.cmd == 'claim':
        store.claim(db, me, a.id, a.files, a.no_files)
        return '已领取\n\n' + show_task(db, a.id, False)
    elif a.cmd == 'files':
        store.adjust(db, me, a.id, a.add, a.drop)
        return '现在占用  ' + ('、'.join(store.detail(db, a.id)['files']) or '无')
    elif a.cmd == 'note':
        t = store.progress(db, me, a.id, a.done, a.next, a.evidence)
    elif a.cmd == 'finish':
        t = store.finish(db, me, a.id, a.done, a.evidence)
    elif a.cmd == 'handoff':
        t = store.handoff(db, me, a.id, a.done, a.next, a.blocked)
    elif a.cmd in ('accept', 'return'):
        t = store.review(db, me, a.id, a.rev, a.reason, a.cmd == 'accept')
    elif a.cmd == 'close':
        t = store.close(db, me, a.id, a.rev, a.reason, a.into)
    elif a.cmd == 'reopen':
        t = store.reopen(db, me, a.id, a.rev, a.reason)
    elif a.cmd == 'release':
        t = store.release(db, me, a.id, a.reason)
    elif a.cmd == 'pause':
        t = store.pause(db, me, a.id, a.reason)
    else:
        t = store.resume(db, me, a.id)
    out = f"{t['id']} 现在是{'已暂停' if t['paused'] else store.LABEL[t['status']]}，修订 {t['revision']}"
    if t.get('ready'):
        out += '\n前置已齐，可以开始：' + '、'.join(t['ready'])
    return out


def main(argv=None):
    a = build().parse_args(argv)
    path = store.default_path()
    if a.cmd == 'guide':
        return guide()
    if a.cmd == 'backup':
        return f'已备份到 {store.backup(path, a.file)}'
    if a.cmd == 'project' and a.sub == 'list':
        with store.read(path) as db:
            return '\n'.join(f"  {p['code']}  {p['name']}  {p['root'] or '无文件夹'}{'  已归档' if p['archived'] else ''}"
                             for p in store.projects(db) + store.projects(db, True)) or '还没有 project'
    if a.cmd in READS:
        with store.read(path) as db:
            return look(db, a)
    me = who(getattr(a, 'agent', None))
    with store.write(path) as db:
        return change(db, a, me)


if __name__ == '__main__':
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding='utf-8')
    try:
        print(main())
    except (store.Refused, sqlite3.Error, OSError) as e:
        sys.exit(str(e))
