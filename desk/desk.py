#!/usr/bin/env python3
"""项目任务管理。在项目根目录运行 python .desk/desk.py 命令 --as 岗位。只用 Python 标准库，3.9 以上。"""
import argparse, json, shutil, sqlite3, subprocess, sys, time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.dont_write_bytecode = True
from lib import attach, changes, flow, lint, store
from lib.flow import NAMES, OPEN, Desk
from lib.store import Stop, rel

RUN = "python .desk/desk.py"


def words(value):
    """参数写成 - 时读标准输入，写成 @文件 时读文件，方便传长文字。"""
    if value == "-":
        return sys.stdin.read().strip()
    if value and value.startswith("@"):
        return Path(value[1:]).read_text("utf-8").strip()
    return value


def when(t):
    return time.strftime("%m-%d %H:%M", time.localtime(t)) if t else ""


def short(d, t):
    r = d.roles.get(t["role"], {"name": t["role"]})
    late = [f"T{n['num']}" for n in d.needs(t["num"]) if n["status"] != "done"]
    state = "等前置 " + "、".join(late) if t["status"] == "todo" and late else NAMES[t["status"]]
    return f"T{t['num']:<4} 层{t['layer']} P{t['prio']} {state}{'（插队）' if t['pinned'] else ''}  {t['title']}  [{r['name']} {t['role']}]"


def handbooks(d, role):
    """这个岗位要读的手册。"""
    r, out = d.roles[role], []
    if role == "lead":
        out = [r["doc"]] + [e["dir"] / e["lead"] for e in store.extensions() if e.get("lead")]
    elif role == "reviewer":
        out = [r["doc"]]
    else:
        out = [store.HOME / "prompts" / "worker.md"]
        out += [x["doc"] for x in store.departments() if x["id"] == r["dept"] and x["doc"]]
        out += [r["doc"]] if r["doc"] else []
    # 项目自己补充的规则，升级不会覆盖
    out += [p for p in (store.HOME / "notes" / f"{n}.md" for n in ("all", role)) if p.exists()]
    return [rel(p) for p in out]


def span(s):
    return f"{s:.0f} 秒" if s < 90 else f"{s // 60:.0f} 分 {s % 60:.0f} 秒" if s < 600 else f"{s / 60:.0f} 分钟" if s < 5400 else f"{s / 3600:.1f} 小时"


def spent(d, num):
    x = d.times(num)
    out = "　".join(f"{k} {span(x[v])}" for k, v in (("排队", "wait"), ("制作", "work"), ("等验收", "review"), ("停着", "stopped")) if x[v] >= 1) or "不到 1 秒"
    return out + (f"　其中机器操作 {span(x['machine'])}" if x["machine"] else "") + (f"　退回 {x['returned']} 次" if x["returned"] else "")


def brief(d, t, full=False):
    r = d.roles.get(t["role"])
    out = [f"T{t['num']} {t['title']}", f"状态：{NAMES[t['status']]}{'，在 ' + t['holder'] + ' 手上' if t['status'] == 'running' else ''}　层次 {t['layer']}　优先级 P{t['prio']}　岗位：{r['name'] if r else '已不存在'}（{t['role']}）"]
    if t["reason"]:
        out.append(f"要注意：{t['reason']}")
    out += ["", "目标", t["goal"] or "（没写）", "", "怎么算完成", t["accept"] or "（没写，领取前要补）"]
    scope = json.loads(t["scope"])
    out += ["", "可以改的范围：" + ("、".join(scope) if scope else "（还没定，动手前用 scope 加）")]
    needs = d.needs(t["num"])
    if needs:
        out += ["", "前置"]
        for n in needs:
            done = json.loads(n["result"]) if n["result"] else {}
            out.append(f"  T{n['num']} {n['title']}（{NAMES[n['status']]}）" + (f"\n    成果：{done['did'][:300]}\n    没测：{done['untested'][:200]}" if done and n["status"] == "done" else ""))
    after = d.unlocks(t["num"])
    if after:
        out += ["", "等着它的：" + "、".join(f"T{n['num']} {n['title']}" for n in after)]
    if r and r["doc"] and t["role"] != "lead":
        out += ["", "手册：" + "、".join(handbooks(d, t["role"]))]
    notes = d.notes(t["num"])
    if notes:
        shown = notes if full else notes[-6:]
        out += ["", "记录" + ("" if len(shown) == len(notes) else f"（最近 {len(shown)} 条，共 {len(notes)} 条，加 --full 看全部）")]
        out += [f"  {when(n['at'])} {n['who']} {n['kind']}：" + n["body"].replace("\n", "\n    ") for n in shown]
    if t["result"] and t["status"] in ("review", "done"):
        res = json.loads(t["result"])
        out += ["", f"改过的文件（{len(res['files'])}）：" + "、".join(res["files"][:40])]
        if res["outside"]:
            out.append(f"范围外的 {len(res['outside'])} 个：{'、'.join(res['outside'][:20])}。说明：{res['outside_why']}")
        out += [f"耗时：{spent(d, t['num'])}", f"慢在哪：{res['slow']}"]
        out += [f"规则例外 {w['path']}:{w['line']} {w['why']}" for w in res["waived"]]
        out += [f"自动检查通过：{x['name']}（{x['seconds']} 秒）" for x in res["runs"]]
    q = d.asks(task=t["num"])
    out += [f"还没答复的提问 Q{x['num']}：{x['question']}" for x in q]
    return "\n".join(out)


def message(d, t):
    """派工消息，可以直接发给那个岗位的对话。"""
    r = d.roles[t["role"]]
    return (f"你是本项目的{r['name']}，岗位编号 {t['role']}。现在轮到你，只做 T{t['num']}：{t['title']}。\n"
            f"先运行 {RUN} start --as {t['role']} 并读它列出的手册，再运行 {RUN} take T{t['num']} --as {t['role']}。\n"
            f"做到 finish 就停下。别的问题只提任务，不动手。要拍板的事用 ask 交给负责人，不要问用户。")


def order(d):
    note, t = d.advice()
    mine = d.who in ("", "lead", "user") or (t and t["status"] in ("todo", "running") and t["role"] == d.who) or (t and t["status"] == "review" and d.roles[d.who]["review"])
    return note + (f"\n{short(d, t)}" if t else "") + ("" if mine else "\n这一步不归你，停下等负责人通知")


def cmd_start(d, a):
    if not d.who:
        return "先选身份：负责人用 --as lead，执行者用自己的岗位编号。\n" + cmd_roles(d, a)
    r = d.roles[d.who]
    out = [f"你是{r['name']}（{d.who}）。", "先读这些手册，已读过的跳过：", *[f"  {p}" for p in handbooks(d, d.who)], ""]
    if d.who == "lead":
        out += [order(d), "", summary(d)]
        out += [f"等用户答复 Q{q['num']}：{q['question']}" for q in d.asks("user")]
        return "\n".join(out)
    mine = [t for t in d.tasks("running") if t["holder"] == d.who]
    if mine:
        return "\n".join(out + ["你手上有任务，接着做：", "", brief(d, mine[0])])
    note, t = d.advice()
    if r["review"] and d.tasks("review"):
        return "\n".join(out + ["等你验收：", *[short(d, x) for x in d.tasks("review")]])
    if t and t["status"] == "todo" and t["role"] == d.who:
        return "\n".join(out + [f"轮到你。运行 {RUN} take T{t['num']} --as {d.who}", "", brief(d, t)])
    return "\n".join(out + ["现在没轮到你，不要自己找事做。", order(d)])


def summary(d):
    count = {s: len(d.tasks(s)) for s in NAMES}
    s = d.stats()
    line = "　".join(f"{NAMES[k]} {v}" for k, v in count.items() if v) or "还没有任务"
    if s["days"] is not None:
        line += f"\n最近每天完成 {s['per_day']} 项，按这个速度剩下的约 {s['days']} 天。只算已经列出来的任务"
    return line


def cmd_roles(d, a):
    out, groups = [], {x["id"]: x["title"] for x in store.departments()}
    for dept, title in [("", "通用")] + list(groups.items()):
        out.append(title)
        out += [f"  {r['id']:<22}{r['name']}{'（可验收）' if r['review'] else ''}" for r in d.roles.values() if r["dept"] == dept]
    lost = [r["id"] for r in d.roles.values() if r["dept"] and r["dept"] not in groups]
    return "\n".join(out + ([f"部门没登记：{'、'.join(lost)}"] if lost else []))


def cmd_list(d, a):
    rows = d.tasks(*(a.status or OPEN))
    depts = {r["id"]: r["dept"] for r in d.roles.values()}
    rows = [t for t in rows if (not a.role or t["role"] == a.role) and (not a.dept or depts.get(t["role"]) == a.dept)
            and (a.layer is None or t["layer"] == a.layer) and (not a.q or a.q.lower() in (t["title"] + t["goal"] + t["accept"]).lower())]
    return "\n".join(short(d, t) for t in rows) or "没有符合的任务"


def cmd_add(d, a):
    if a.file:
        made = d.plan(json.loads(words("-" if a.file == "-" else "@" + a.file)))
        return "\n".join(short(d, t) for t in made)
    t = d.add(words(a.title), a.role, words(a.goal), words(a.accept), a.layer, a.prio, a.needs, a.scope)
    return short(d, t) + ("\n已交给负责人决定做不做" if t["status"] == "proposed" else "")


def cmd_seed(d, a):
    """把扩展自带的起步计划建成任务。"""
    d.chief("建起步计划")
    if d.tasks():
        raise Stop("已经有任务了，起步计划只能用在空项目上")
    files = [e["dir"] / e["plan"] for e in store.extensions() if e.get("plan")]
    if not files:
        raise Stop("没有装带起步计划的扩展")
    items = [i for f in files for i in json.loads(f.read_text("utf-8"))]
    return "\n".join(short(d, t) for t in d.plan(items))


def cmd_finish(d, a):
    r = d.finish(a.id, words(a.did), words(a.checked), words(a.untested), words(a.slow), words(a.outside), a.files)
    out = [f"已交付，等验收。改了 {len(r['files'])} 个文件"]
    out += [f"耗时：{spent(d, d.task(a.id)['num'])}"]
    out += [f"规则例外 {len(r['waived'])} 处，验收时会核对"] if r["waived"] else []
    return "\n".join(out + ["现在停下。验收由负责人安排"])


def cmd_lint(d, a):
    bad, waived = lint.check(a.paths or None)
    out = [flow.report(bad)] if bad else []
    out += [f"例外 {w['path']}:{w['line']} {w['why']}" for w in waived]
    print("\n".join(out + [f"违规 {len(bad)} 处，例外 {len(waived)} 处"]))
    raise SystemExit(1 if bad else 0)


def cmd_changes(d, a):
    files = d.touched(d.task(a.id))
    if files is None:
        return "没有 git 基线，算不出改过的文件"
    scope = json.loads(d.task(a.id)["scope"])
    return "\n".join(("  " if changes.match(f, scope) else "范围外 ") + f for f in files) or "没有改动"


def cmd_asks(d, a):
    return "\n".join(f"Q{q['num']} {'问用户' if q['target'] == 'user' else '问负责人'} {q['who']}{' T' + str(q['task']) if q['task'] else ''}：{q['question']}"
                     + (f"\n    原因：{q['why']}" if q["why"] else "") + (f"\n    可选：{' / '.join(json.loads(q['options']))}" if q["options"] != "[]" else "") for q in d.asks()) or "没有等答复的提问"


def cmd_recall(d, a):
    rows = d.recall(" ".join(a.query))
    out = [f"{r['key']}{'（待核）' if r['level'] == 'lead' else ''}  {r['title']}\n    {r['body']}" + (f"\n    适用范围：{r['bounds']}" if r["bounds"] else "") + (f"\n    依据：{r['evidence']}" if r["evidence"] else "") for r in rows[:30]]
    return "\n".join(out + ([f"共 {len(rows)} 条，加关键词缩小"] if len(rows) > 30 else [])) or "没有查到"


def cmd_doctor(d, a):
    out, bad = [], 0

    def line(ok, text):
        nonlocal bad
        bad += not ok
        out.append(("正常　" if ok else "有问题 ") + text)
    line(d.db.execute("pragma integrity_check").fetchone()[0] == "ok", "任务数据完整")
    line(not d.db.execute("pragma foreign_key_check").fetchall(), "任务之间的关系完整")
    names = store.config().get("attached", {})
    line(bool(names) and all((store.ROOT / n).exists() and attach.BEGIN.encode() in (store.ROOT / n).read_bytes() for n in names), "引用写在 " + ("、".join(names) or "（没有接入）"))
    line(not [t for t in d.tasks(*OPEN) if t["role"] not in d.roles], "每个任务的岗位都存在")
    missing = [str(r["doc"]) for r in d.roles.values() if r["doc"] and not r["doc"].exists()]
    line(not missing, "岗位手册齐全" + "".join("\n    缺 " + m for m in missing))
    line(changes.git("rev-parse", "--git-dir", ok=True) is not None, "项目在 git 里，交付时能自动核对改了哪些文件")
    for r in lint.rules():
        import re
        for f in r["forbid"]:
            re.compile(f["pattern"])
    out.append(f"规则 {len(lint.rules())} 组，岗位 {len(d.roles)} 个，扩展 {'、'.join(e['title'] for e in store.extensions()) or '无'}")
    print("\n".join(out))
    raise SystemExit(1 if bad else 0)


def cmd_backup(d, a):
    path = Path(a.file)
    if path.exists():
        raise Stop("文件已存在，换个名字")
    out = sqlite3.connect(path)
    d.db.backup(out)
    out.close()
    return f"已备份到 {path}"


def cmd_run(d, a):
    """运行一条命令并计时，输出和退出码原样保留。"""
    d.named()
    d.known(a.op, a.new)
    line = a.command
    if a.seconds is None and not line:
        raise Stop("在 -- 后面写要运行的命令，例如 run build -- npm run build。在别处做完的用 --seconds 补记")
    if a.seconds is not None:
        code, took = int(a.failed), a.seconds
    else:
        start = time.monotonic()
        try:
            code = subprocess.call([shutil.which(line[0]) or line[0], *line[1:]])
        except OSError as e:
            raise Stop(f"运行不了：{e}")
        took = time.monotonic() - start
    d.clock(a.op, took, code == 0, d.current(), " ".join(line), a.new or "")
    late, limit = d.slower(a.op) if code == 0 else None, d.conf["limits"].get(a.op)
    warn = f"。比平时的 {span(late[1])} 慢很多" if late else ""
    warn += f"。超过上限 {span(limit)}" if limit and took > limit else ""
    print(f"[计时] {a.op} {span(took)}，{'成功' if code == 0 else '失败'}" + (warn + "。看看原因，交付时写进 --slow" if warn else ""), file=sys.stderr)
    raise SystemExit(code)


def table(rows):
    return [f"  {r['title']}（{r['op']}）　{r['n']} 次　共 {span(r['total'])}" + (f"　一般 {span(r['median'])}" if r["median"] else "")
            + (f"　失败 {r['failed']} 次浪费 {span(r['lost'])}" if r["failed"] else "") + (f"　最近一次变慢到 {span(r['slower'][0])}" if r["slower"] else "") + (f"　超过上限 {span(r['limit'])}" if r["limit"] and r["median"] and r["median"] > r["limit"] else "") for r in rows]


def cmd_times(d, a):
    if a.id:
        t = d.task(a.id)
        rows = [f"  {when(r['at'])} {r['op']} {span(r['seconds'])}{'' if r['ok'] else ' 失败'}" for r in d.db.execute("select * from run where task=? order by num", (t["num"],))]
        return "\n".join([short(d, t), spent(d, t["num"]), *rows])
    return "\n".join(table(d.ops())) or "还没有计时"


def improve_line(d, i):
    state = {"proposed": "待定", "trying": "试行中", "kept": "已采用", "dropped": "未采用"}[i["status"]]
    after = i["after"] if i["ended"] else (d.median(i["op"], i["started"])[0] if i["op"] and i["started"] else None)
    return f"  I{i['num']} {state} [{ {'flow': '流程', 'tool': '工具', 'prompt': '提示词'}[i['kind']]}] {i['title']}（{i['who']}）" + (f"　改前 {span(i['before'])}" if i["before"] else "") + (f"　改后 {span(after)}" if after else "") + (f"\n      {i['result']}" if i["result"] else "")


def cmd_improve(d, a):
    if a.title:
        if a.op:
            d.known(a.op, False)
        return f"已登记 I{d.suggest(words(a.title), a.kind, a.op)}，由负责人决定试不试"
    return "\n".join(improve_line(d, i) for i in d.improves(*([] if a.all else ["proposed", "trying"]))) or "没有待处理的改进"


def cmd_settle(d, a):
    i = d.settle(a.id, a.keep, words(a.why))
    return ("已采用" if a.keep else "未采用") + (f"。改前 {span(i['before'])}，改后 {span(i['after'])}，改后样本 {i['count']} 次" if i["before"] and i["after"] else "")


def cmd_retro(d, a):
    """不写结论时列出复盘材料，写了就登记完成。"""
    if a.done:
        d.retro(words(a.done))
        return "复盘已登记\n" + order(d)
    d.chief("复盘")
    begin = d.last_retro()
    tasks = [d.task(r[0]) for r in d.db.execute("select distinct task from event where action='accept' and at>?", (begin,))]
    tasks = [(t, d.times(t["num"])) for t in tasks]
    out = [f"上次复盘：{when(begin) or '还没有过'}，之后完成 {len(tasks)} 项", "", "时间花在哪（按总用时）"] + (table(d.ops(begin)) or ["  没有计时"])
    if tasks:
        total = {k: sum(x[k] for _, x in tasks) for k in ("wait", "work", "review", "stopped", "machine")}
        out += ["", f"任务合计：制作 {span(total['work'])}，其中机器操作 {span(total['machine'])}。等验收 {span(total['review'])}，停着 {span(total['stopped'])}", "", "用时最长的任务"]
        out += [f"  T{t['num']} {t['title']}：{spent(d, t['num'])}" for t, x in sorted(tasks, key=lambda p: -p[1]["work"])[:5]]
        back = [(t, x) for t, x in tasks if x["returned"]]
        out += (["", "退回过的"] + [f"  T{t['num']} {t['title']}：{next((n['body'] for n in d.notes(t['num']) if n['kind'] == '退回'), '')[:200]}" for t, x in back]) if back else []
        slow = [(t, json.loads(t["result"]).get("slow", "无")) for t, _ in tasks if t["result"]]
        out += (["", "交付时写的慢在哪"] + [f"  T{t['num']}：{s}" for t, s in slow if s != "无"]) if any(s != "无" for _, s in slow) else []
    asked = d.db.execute("select count(*) n,sum(target='user') u from ask where at>?", (begin,)).fetchone()
    out += ["", f"提问 {asked['n']} 个，其中问用户 {asked['u'] or 0} 个", "", "待处理的改进"] + ([improve_line(d, i) for i in d.improves("proposed", "trying")] or ["  没有"])
    return "\n".join(out + ["", f"照 .desk/prompts/improve.md 处理，最后运行 {RUN} retro --done \"结论\" --as lead"])


def cmd_serve(d, a):
    from lib import serve
    serve.run(a.port or d.conf["port"], not a.no_open)


def show(d, t):
    return short(d, t)


def parser():
    p = argparse.ArgumentParser(prog="desk.py", description=__doc__)
    sub = p.add_subparsers(dest="cmd", required=True, metavar="命令")

    def cmd(name, about, call, *args):
        s = sub.add_parser(name, help=about, description=about)
        s.add_argument("--as", dest="who", default="", metavar="岗位", help="你的身份，例如 lead")
        for names, kw in args:
            s.add_argument(*names, **kw)
        s.set_defaults(call=call)

    def arg(*names, **kw):
        return names, kw
    ID, WHY = arg("id"), arg("why", help="理由，- 表示读标准输入，@文件 表示读文件")
    many = dict(nargs="*", default=[])

    cmd("start", "开工第一步：看身份、手册和轮到谁", cmd_start)
    cmd("next", "现在该做的一件事", lambda d, a: order(d))
    cmd("queue", "可以开工的任务，按先后", lambda d, a: "\n".join(short(d, t) for t in d.queue()) or "没有能开工的任务")
    cmd("status", "各状态数量和速度", lambda d, a: summary(d))
    cmd("list", "列任务", cmd_list, arg("--status", nargs="*", choices=list(NAMES)), arg("--role"), arg("--dept"), arg("--layer", type=int), arg("-q", help="搜索文字"))
    cmd("show", "任务单", lambda d, a: brief(d, d.task(a.id), a.full), ID, arg("--full", action="store_true"))
    cmd("roles", "岗位表", cmd_roles)
    cmd("send", "生成派工消息，发给那个岗位的对话", lambda d, a: message(d, d.task(a.id)), ID)

    fields = [arg("--role", default=""), arg("--layer", type=int, default=5, help="0 最底层，9 最上层"), arg("--prio", type=int, default=2, help="0 最急，3 最后"),
              arg("--goal", default=""), arg("--accept", default="", help="怎么算完成")]
    cmd("add", "建任务。负责人建的直接待做，岗位建的是提议", cmd_add, arg("title", nargs="?", default=""), *fields, arg("--needs", **many), arg("--scope", help="可以改的文件或文件夹", **many), arg("--file", help="JSON 数组，一次建一批"))
    cmd("seed", "用扩展的起步计划建第一批任务", cmd_seed)
    cmd("edit", "改任务内容", lambda d, a: (d.edit(a.id, **{k: words(v) if isinstance(v, str) else v for k, v in vars(a).items()}), show(d, d.task(a.id)))[1],
        ID, arg("--title"), arg("--goal"), arg("--accept"), arg("--role"), arg("--layer", type=int), arg("--prio", type=int))
    cmd("need", "改前置", lambda d, a: (d.need(a.id, a.add, a.drop), show(d, d.task(a.id)))[1], ID, arg("--add", **many), arg("--drop", **many))
    for name, about in (("approve", "采纳提议"),):
        cmd(name, about, lambda d, a: (d.approve(a.id), show(d, d.task(a.id)))[1], ID)
    for name, about in (("pick", "插队，让它成为下一项"), ("pause", "暂停"), ("resume", "恢复暂停或卡住的"), ("close", "关闭，不再做"), ("reopen", "重新打开")):
        cmd(name, about, lambda d, a: (getattr(d, a.cmd)(a.id, words(a.why)), show(d, d.task(a.id)))[1], ID, WHY)
    cmd("merge", "把其他任务并进来", lambda d, a: (d.merge(a.id, a.others, words(a.why)), show(d, d.task(a.id)))[1], ID, arg("others", nargs="+"), arg("--why", required=True))
    cmd("split", "拆成几项，原项保留总验收", lambda d, a: "\n".join(short(d, t) for t in d.split(a.id, json.loads(words("-" if a.file == "-" else "@" + a.file)), words(a.why))), ID, arg("file", help="JSON 数组"), arg("--why", required=True))

    cmd("take", "领取。只能领现在轮到的那一项", lambda d, a: brief(d, d.take(a.id)), arg("id", nargs="?"))
    cmd("note", "记进展", lambda d, a: d.note(a.id, words(a.text)) or "已记下", ID, arg("text"))
    cmd("scope", "增减可以改的范围", lambda d, a: "可以改：" + "、".join(d.scope(a.id, a.add, a.drop, a.why)), ID, arg("--add", **many), arg("--drop", **many), arg("--why", default=""))
    cmd("changes", "这项任务改了哪些文件", cmd_changes, ID)
    cmd("lint", "规则检查，不写路径就查全部", cmd_lint, arg("paths", nargs="*"))
    cmd("finish", "交付", cmd_finish, ID, arg("--did", required=True, help="做了什么"), arg("--checked", required=True, help="核对了什么、结果如何"),
        arg("--untested", required=True, help="哪些没测，没有就写 无"), arg("--slow", required=True, help="慢在哪、卡在哪、建议怎么改，没有就写 无"), arg("--outside", default="", help="范围外的改动是谁的、为什么"), arg("--files", help="不在 git 里时列出改过的文件", **many))
    for name, about, then in (("handoff", "停手交回，以后接着做", "接手后第一步"), ("block", "标为卡住", "什么条件下可以恢复")):
        cmd(name, about, lambda d, a: (d.stop(a.id, a.cmd, words(a.why), words(a.then)), show(d, d.task(a.id)))[1], ID, WHY, arg("--then", required=True, help=then))
    cmd("accept", "验收通过", lambda d, a: (d.verdict(a.id, True, words(a.text)), order(d))[1], ID, arg("text", help="核对了哪些条件、怎么核对的"))
    cmd("return", "退回重做", lambda d, a: (d.verdict(a.id, False, words(a.text)), show(d, d.task(a.id)))[1], ID, arg("text", help="哪条不成立、要改成什么样"))

    cmd("ask", "提问，默认交给负责人", lambda d, a: f"已登记 Q{d.ask(words(a.question), words(a.why), a.options, a.task, a.user)}，" + ("等用户答复" if a.user else "等负责人答复。能继续的部分先做"),
        arg("question"), arg("--why", default="", help="背景和不决定的后果"), arg("--options", help="可选的答案", **many), arg("--task"), arg("--user", action="store_true", help="只有负责人能用"))
    cmd("asks", "还没答复的提问", cmd_asks)
    cmd("answer", "答复", lambda d, a: d.answer(a.id, words(a.text), a.from_user) or "已答复", ID, arg("text"), arg("--from-user", action="store_true", help="转记用户在对话里的原话"))
    cmd("escalate", "转给用户决定", lambda d, a: d.escalate(a.id, words(a.why)) or "已转给用户", ID, WHY)
    cmd("learn", "记一条以后还用得上的经验", lambda d, a: d.learn(a.key, a.title, words(a.body), a.bounds, a.evidence, a.level, a.task) or "已记下",
        arg("key", help="关键词，例如 build/cache"), arg("title"), arg("body"), arg("--bounds", default="", help="适用范围和例外"), arg("--evidence", default="", help="依据：文件、命令或测量"),
        arg("--level", choices=["confirmed", "lead", "withdrawn"], default="confirmed"), arg("--task"))
    cmd("recall", "查经验", cmd_recall, arg("query", nargs="*"))

    cmd("run", "运行慢操作并计时", cmd_run, arg("op", help="操作名，例如 build-client"), arg("--new", default="", help="第一次用这个操作名时说明它是什么"),
        arg("--seconds", type=float, help="不是命令的操作，做完后补记秒数"), arg("--failed", action="store_true"))
    cmd("times", "时间去向，写任务编号就只看那一项", cmd_times, arg("id", nargs="?"))
    cmd("improve", "提改进建议，不写内容就列出待处理的", cmd_improve, arg("title", nargs="?"), arg("--kind", choices=["flow", "tool", "prompt"], default="flow"), arg("--op", default="", help="想让哪个操作变快"), arg("--all", action="store_true"))
    cmd("try", "开始试行一条改进", lambda d, a: d.attempt(a.id) or "开始试行，改之前的耗时已记下", ID)
    cmd("settle", "试行结果：采用或不采用", cmd_settle, ID, WHY, arg("--keep", action="store_true"), arg("--drop", action="store_false", dest="keep"))
    cmd("retro", "复盘材料，写 --done 登记结论", cmd_retro, arg("--done", default=""))

    cmd("serve", "打开看板", cmd_serve, arg("--port", type=int), arg("--no-open", action="store_true"))
    cmd("backup", "备份任务数据", cmd_backup, arg("file"))
    cmd("doctor", "检查安装是否正常", cmd_doctor)
    cmd("attach", "在 AGENTS.md 里加上引用", lambda d, a: "引用写在：" + "、".join(attach.attach()))
    cmd("detach", "移除引用，恢复原文", lambda d, a: "\n".join(attach.detach() or ["没有接入，不用移除"]) + "\n任务记录还在 .desk/data。整个不要了就删掉 .desk 文件夹")
    return p


def main():
    for s in (sys.stdout, sys.stderr, sys.stdin):
        s.reconfigure(encoding="utf-8")
    argv, line = sys.argv[1:], []
    if argv[:1] == ["run"] and "--" in argv:        # -- 后面整段是要运行的命令，原样保留
        cut = argv.index("--")
        argv, line = argv[:cut], argv[cut + 1:]
    a = parser().parse_args(argv)
    a.command = line
    try:
        out = a.call(Desk(a.who), a)
    except Stop as e:
        print(e, file=sys.stderr)
        raise SystemExit(2)
    if out:
        print(out)


if __name__ == "__main__":
    main()
