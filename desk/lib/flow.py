"""任务流转。所有写入都经过这里，命令行和网页共用同一套规则。"""
import json, subprocess
from . import changes, lint, store
from .store import Stop, now, write

NAMES = {"proposed": "待定", "todo": "待做", "running": "进行中", "review": "待验收", "done": "已完成",
         "blocked": "卡住", "paused": "暂停", "closed": "已关闭"}
OPEN = ("proposed", "todo", "running", "review", "blocked", "paused")
CHIEF = ("lead", "user")
EDIT = {"title", "goal", "accept", "role", "layer", "prio"}


def number(value):
    text = str(value).strip().upper().removeprefix("T")
    if not text.isdigit():
        raise Stop(f"任务编号写成 T12 这样，收到的是 {value}")
    return int(text)


class Desk:
    def __init__(self, who=""):
        self.db, self.conf, self.roles = store.connect(), store.config(), store.roles()
        if who and who != "user" and who not in self.roles:
            raise Stop(f"没有 {who} 这个岗位。运行 python .desk/desk.py roles 看全部岗位")
        self.who = who

    # ---- 读 ----
    def task(self, key):
        row = self.db.execute("select * from task where num=?", (number(key),)).fetchone()
        if not row:
            raise Stop(f"没有任务 {key}")
        return dict(row)

    def tasks(self, *status):
        mark = ",".join("?" * len(status))
        where = f" where status in({mark})" if status else ""
        return [dict(r) for r in self.db.execute("select * from task" + where + " order by layer,prio,num", status)]

    def needs(self, num):
        return [dict(r) for r in self.db.execute("select t.* from need n join task t on t.num=n.onto where n.task=? order by t.num", (num,))]

    def unlocks(self, num):
        return [dict(r) for r in self.db.execute(
            "select t.* from need n join task t on t.num=n.task where n.onto=? and t.status not in('done','closed') order by t.num", (num,))]

    def notes(self, num):
        return [dict(r) for r in self.db.execute("select * from note where task=? order by num", (num,))]

    def asks(self, target=None, task=None):
        sql, arg = "select * from ask where answered is null", []
        if target:
            sql, arg = sql + " and target=?", arg + [target]
        if task:
            sql, arg = sql + " and task=?", arg + [task]
        return [dict(r) for r in self.db.execute(sql + " order by num", arg)]

    def queue(self):
        """可以开工的任务，按该做的先后。先底层，再优先级，再看能解开多少后续。"""
        ready = [t for t in self.tasks("todo") if all(n["status"] == "done" for n in self.needs(t["num"]))]
        return sorted(ready, key=lambda t: (-t["pinned"], t["layer"], t["prio"], -len(self.unlocks(t["num"])), t["num"]))

    def advice(self):
        """现在该做的一件事：(说明, 任务或 None)。"""
        mine = self.asks("lead")
        if mine:
            return f"先答复岗位的提问 Q{mine[0]['num']}：{mine[0]['question']}", None
        review, running, ready = self.tasks("review"), self.tasks("running"), self.queue()
        if review and self.conf["review_first"]:
            return "先验收", review[0]
        if len(running) >= self.conf["max_running"]:
            return "正在做，做完再开下一项", running[0]
        if self.retro_due():
            return f"该复盘了：上次复盘后又完成 {self.since_retro()} 项。运行 retro 看耗时和改进建议，再开下一项", None
        if ready:
            return "下一项", ready[0]
        if self.tasks("proposed"):
            return "有待定的提议，先决定做不做", self.tasks("proposed")[0]
        if self.tasks("blocked", "paused", "todo"):
            return "没有能开工的任务，看看卡住、暂停和等前置的", None
        return "任务都做完了", None

    # ---- 写的公共部分 ----
    def log(self, action, task=None, **detail):
        self.db.execute("insert into event(at,who,action,task,detail) values(?,?,?,?,?)",
                        (now(), self.who, action, task, json.dumps(detail, ensure_ascii=False)))

    def put(self, num, **values):
        values["updated"] = now()
        self.db.execute(f"update task set {','.join(k + '=?' for k in values)} where num=?", (*values.values(), num))

    def say(self, num, kind, body):
        self.db.execute("insert into note(task,at,who,kind,body) values(?,?,?,?,?)", (num, now(), self.who, kind, body))

    def named(self):
        if not self.who:
            raise Stop("要写明身份，例如 --as lead")

    def chief(self, what):
        self.named()
        if self.who not in CHIEF:
            raise Stop(f"{what}由负责人决定。你可以运行 ask 提出来")

    def expect(self, t, *status):
        if t["status"] not in status:
            raise Stop(f"T{t['num']} 现在是“{NAMES[t['status']]}”，这一步要求是“{'、'.join(NAMES[s] for s in status)}”")

    def holding(self, key):
        self.named()
        t = self.task(key)
        self.expect(t, "running")
        if t["holder"] != self.who:
            raise Stop(f"T{t['num']} 在 {t['holder']} 手上，你是 {self.who}")
        return t

    def text(self, value, what, least=2):
        value = (value or "").strip()
        if len(value) < least:
            raise Stop(f"要写清{what}" + (f"，现在只有“{value}”" if value else ""))
        return value

    # ---- 任务本身 ----
    def add(self, title, role="", goal="", accept="", layer=5, prio=2, needs=(), scope=()):
        self.named()
        role = role or ("worker" if len(self.roles) == 3 else "")
        with write(self.db):
            num = self._add(title, role, goal, accept, layer, prio, needs, scope)
        return self.task(num)

    def _add(self, title, role, goal, accept, layer, prio, needs, scope):
        if role not in self.roles:
            raise Stop(f"“{title}”没写清归哪个岗位（{role or '空'}）")
        if not 0 <= int(layer) <= 9 or not 0 <= int(prio) <= 3:
            raise Stop("层次是 0 至 9，0 最底层。优先级是 0 至 3，0 最急")
        status = "todo" if self.who in CHIEF else "proposed"
        num = self.db.execute(
            "insert into task(title,goal,accept,role,layer,prio,status,scope,created,updated) values(?,?,?,?,?,?,?,?,?,?)",
            (self.text(title, "标题"), goal.strip(), accept.strip(), role, int(layer), int(prio), status,
             json.dumps(list(scope), ensure_ascii=False), now(), now())).lastrowid
        for n in needs:
            self._need(num, number(n))
        self.log("add", num, title=title, role=role, status=status)
        return num

    def plan(self, items):
        """一次建一批。needs 可写已有编号，也可写同一批里的 key。"""
        self.chief("批量建任务")
        keys = {}
        with write(self.db):
            for i in items:
                num = self._add(i["title"], i["role"], i.get("goal", ""), i.get("accept", ""), i.get("layer", 5), i.get("prio", 2), (), i.get("scope", ()))
                if i.get("key"):
                    if i["key"] in keys:
                        raise Stop(f"key 重复：{i['key']}")
                    keys[i["key"]] = num
                i["_num"] = num
            for i in items:
                for n in i.get("needs", ()):
                    self._need(i["_num"], keys[n] if n in keys else number(n))
        return [self.task(i["_num"]) for i in items]

    def _need(self, num, onto):
        self.task(onto)
        self.db.execute("insert or ignore into need values(?,?)", (num, onto))
        if self.db.execute("with recursive up(n) as (select onto from need where task=? union select onto from need join up on task=n) select 1 from up where n=?",
                           (num, num)).fetchone():
            raise Stop(f"T{num} 和 T{onto} 会互相等待")

    def need(self, key, add=(), drop=()):
        self.chief("前置关系")
        t = self.task(key)
        self.expect(t, "proposed", "todo", "blocked", "paused")
        with write(self.db):
            for n in add:
                self._need(t["num"], number(n))
            for n in drop:
                self.db.execute("delete from need where task=? and onto=?", (t["num"], number(n)))
            self.log("need", t["num"], add=list(add), drop=list(drop))

    def edit(self, key, **values):
        self.chief("改任务内容")
        t = self.task(key)
        self.expect(t, "proposed", "todo", "blocked", "paused")
        values = {k: v for k, v in values.items() if k in EDIT and v is not None}
        if "role" in values and values["role"] not in self.roles:
            raise Stop(f"没有 {values['role']} 这个岗位")
        if not 0 <= int(values.get("layer", 0)) <= 9 or not 0 <= int(values.get("prio", 0)) <= 3:
            raise Stop("层次是 0 至 9，优先级是 0 至 3")
        if not values:
            raise Stop("没有要改的内容")
        with write(self.db):
            self.put(t["num"], **values)
            self.log("edit", t["num"], **{k: [t[k], v] for k, v in values.items()})

    def approve(self, key):
        self._move(key, "采纳提议", ("proposed",), "todo", "")

    def pause(self, key, why):
        self._move(key, "暂停", ("proposed", "todo", "blocked"), "paused", self.text(why, "暂停的原因"))

    def resume(self, key, why):
        self._move(key, "恢复", ("paused", "blocked"), "todo", self.text(why, "可以恢复的理由"))

    def close(self, key, why):
        t = self.task(key)
        if self.unlocks(t["num"]):
            raise Stop("还有任务在等它：" + "、".join(f"T{x['num']}" for x in self.unlocks(t["num"])) + "。先改它们的前置，或用 merge")
        self._move(key, "关闭", ("proposed", "todo", "blocked", "paused"), "closed", self.text(why, "关闭的原因"))

    def reopen(self, key, why):
        t = self.task(key)
        if t["merged"]:
            raise Stop(f"T{t['num']} 已并入 T{t['merged']}，要重做请另建任务")
        self._move(key, "重新打开", ("closed", "done"), "todo", self.text(why, "重新打开的原因"))

    def _move(self, key, what, old, new, why):
        self.chief(what)
        t = self.task(key)
        self.expect(t, *old)
        with write(self.db):
            self.put(t["num"], status=new, reason=why, holder="", pinned=0)
            if why:
                self.say(t["num"], what, why)
            self.log(new, t["num"], was=t["status"], why=why)

    def pick(self, key, why):
        self.chief("插队")
        t = self.task(key)
        self.expect(t, "todo")
        late = [n for n in self.needs(t["num"]) if n["status"] != "done"]
        if late:
            raise Stop("前置还没完成：" + "、".join(f"T{n['num']} {n['title']}" for n in late))
        with write(self.db):
            self.db.execute("update task set pinned=0 where pinned=1")
            self.put(t["num"], pinned=1)
            self.say(t["num"], "插队", self.text(why, "先做它的理由"))
            self.log("pick", t["num"], why=why)

    def merge(self, key, others, why):
        """把 others 并进 key：验收条件相加，前置和下游都改到 key。"""
        self.chief("合并")
        t, why = self.task(key), self.text(why, "合并的理由")
        self.expect(t, "proposed", "todo", "blocked", "paused")
        rest = [self.task(o) for o in others]
        if not rest or any(o["num"] == t["num"] for o in rest):
            raise Stop("写明要并进来的其他任务")
        with write(self.db):
            goal, accept = t["goal"], t["accept"]
            for o in rest:
                self.expect(o, "proposed", "todo", "blocked", "paused")
                if o["role"] != t["role"]:
                    raise Stop(f"T{o['num']} 归 {o['role']}，T{t['num']} 归 {t['role']}。一项任务只归一个岗位，不能合并")
                goal += f"\n\n并入 T{o['num']} {o['title']}\n{o['goal']}"
                accept += f"\n{o['accept']}"
                up = [n["num"] for n in self.needs(o["num"])]
                down = [r[0] for r in self.db.execute("select task from need where onto=?", (o["num"],))]
                self.db.execute("delete from need where task=? or onto=?", (o["num"], o["num"]))
                for n in up:
                    if n != t["num"]:
                        self._need(t["num"], n)
                for n in down:
                    if n != t["num"]:
                        self._need(n, t["num"])
                self.put(o["num"], status="closed", merged=t["num"], reason=why)
                self.say(o["num"], "合并", f"并入 T{t['num']}。{why}")
                self.log("merged", o["num"], into=t["num"], why=why)
            self.put(t["num"], goal=goal.strip(), accept=accept.strip())
            self.say(t["num"], "合并", "并入 " + "、".join(f"T{o['num']}" for o in rest) + f"。{why}")
            self.log("merge", t["num"], rest=[o["num"] for o in rest], why=why)

    def split(self, key, items, why):
        """拆成几项。原项保留总验收，等子项都完成后再做。"""
        self.chief("拆分")
        t, why = self.task(key), self.text(why, "拆分的理由")
        self.expect(t, "proposed", "todo", "blocked", "paused")
        if len(items) < 2:
            raise Stop("至少拆成两项")
        with write(self.db):
            made = []
            for i in items:
                num = self._add(i["title"], i.get("role", t["role"]), i.get("goal", ""), i.get("accept", ""), i.get("layer", t["layer"]), i.get("prio", t["prio"]), (), i.get("scope", ()))
                for n in self.needs(t["num"]):
                    if n["num"] not in made:
                        self._need(num, n["num"])
                made.append(num)
            for num in made:
                self._need(t["num"], num)
            self.say(t["num"], "拆分", "拆成 " + "、".join(f"T{n}" for n in made) + f"。{why}")
            self.log("split", t["num"], made=made, why=why)
        return [self.task(n) for n in made]

    # ---- 做 ----
    def take(self, key=None):
        self.named()
        base = changes.snapshot()       # 大仓库里要几秒，放在写入锁外面
        with write(self.db):
            running, review, ready = self.tasks("running"), self.tasks("review"), self.queue()
            if len(running) >= self.conf["max_running"]:
                raise Stop("同时只做 %d 项，现在在做：%s" % (self.conf["max_running"], "、".join(f"T{t['num']} {t['title']}（{t['holder']}）" for t in running)))
            if review and self.conf["review_first"]:
                raise Stop("先验收再开新的，待验收：" + "、".join(f"T{t['num']} {t['title']}" for t in review))
            if key is not None:
                t = self.task(key)
                self.expect(t, "todo")
                late = [n for n in self.needs(t["num"]) if n["status"] != "done"]
                if late:
                    raise Stop("前置还没完成：" + "、".join(f"T{n['num']} {n['title']}" for n in late))
            if not ready:
                raise Stop("没有能开工的任务")
            t = ready[0]
            if key is not None and number(key) != t["num"]:
                raise Stop(f"现在该做的是 T{t['num']} {t['title']}。要先做别的，由负责人运行 pick 并写理由")
            if t["role"] != self.who:
                r = self.roles[t["role"]]
                raise Stop(f"T{t['num']} {t['title']} 归 {r['name']}（{t['role']}），你是 {self.who}。各岗位只做自己的任务")
            if not t["accept"].strip():
                raise Stop(f"T{t['num']} 没写怎么算完成，请负责人先用 edit 补 --accept")
            self.put(t["num"], status="running", holder=self.who, started=now(), finished=None, base=json.dumps(base) if base else "", reason="", pinned=0)
            self.log("take", t["num"])
        return self.task(t["num"])

    def touched(self, t):
        """这项任务到目前为止改过的文件，包括中途停下之前的。不在 git 里时返回 None。"""
        fresh = changes.since(json.loads(t["base"]) if t["base"] else None)
        if fresh is None:
            return None
        return sorted(set(fresh) | set(json.loads(t["files"])))

    def note(self, key, body):
        t = self.holding(key)
        with write(self.db):
            self.say(t["num"], "进展", self.text(body, "进展"))
            self.put(t["num"])
            self.log("note", t["num"])

    def scope(self, key, add=(), drop=(), why=""):
        t = self.task(key)
        if self.who not in CHIEF:
            self.holding(key)
        have = json.loads(t["scope"])
        if add and t["status"] == "running":
            self.text(why, "为什么要扩大范围")
        new = [s for s in have if s not in drop] + [a for a in add if a not in have]
        with write(self.db):
            self.put(t["num"], scope=json.dumps(new, ensure_ascii=False))
            if why:
                self.say(t["num"], "范围", "、".join(add) + " " + why)
            self.log("scope", t["num"], add=list(add), drop=list(drop), why=why)
        return new

    def stop(self, key, kind, why, then):
        """handoff 交回待做，block 标为卡住。改过的文件记在任务上，接手时能看到。"""
        t = self.holding(key)
        why, then = self.text(why, "停在哪、为什么"), self.text(then, "接手后第一步" if kind == "handoff" else "什么条件下可以恢复")
        files = self.touched(t) or json.loads(t["files"])
        with write(self.db):
            self.put(t["num"], status="todo" if kind == "handoff" else "blocked", holder="", base="", reason=then,
                     files=json.dumps(files, ensure_ascii=False), spent=t["spent"] + now() - t["started"])
            self.say(t["num"], "交接" if kind == "handoff" else "卡住", f"{why}\n下一步：{then}")
            self.log(kind, t["num"], files=files)

    def finish(self, key, did, checked, untested, slow, outside="", files=()):
        t = self.holding(key)
        slow = self.text(slow, "慢在哪、卡在哪、建议怎么改，没有就写“无”", 1)
        did, checked = self.text(did, "做了什么"), self.text(checked, "核对了什么、结果如何")
        untested = self.text(untested, "哪些没测，都测了就写“无”", 1)
        changed = self.touched(t)
        if changed is None:
            changed = sorted(files)
            if not changed:
                raise Stop("这个文件夹不在 git 里，要用 --files 列出改过的文件，没改文件就写 --files 无")
            changed = [] if changed == ["无"] else changed
        scope = json.loads(t["scope"])
        extra = [f for f in changed if not changes.match(f, scope)]
        if extra and not outside.strip():
            shown = "\n  ".join(extra[:20]) + (f"\n  ……共 {len(extra)} 个" if len(extra) > 20 else "")
            raise Stop(f"这些改动不在任务范围内：\n  {shown}\n本来就该改的，用 scope 加进来并写理由。别的岗位的事要撤回，另提任务。不是你改的，用 --outside 写明")
        bad, waived = lint.check(changed)
        if bad:
            raise Stop("规则检查没通过：\n" + report(bad) + "\n改掉再交付。确实要例外就在那一行写 %s-ok: 原因" % bad[0]["tag"])
        runs = self.run_checks(changed, t["num"])
        result = {"did": did, "checked": checked, "untested": untested, "files": changed, "slow": slow, "outside": extra, "outside_why": outside,
                  "waived": waived, "runs": runs}
        with write(self.db):
            self.put(t["num"], status="review", finished=now(), base="", files=json.dumps(changed, ensure_ascii=False),
                     result=json.dumps(result, ensure_ascii=False), spent=t["spent"] + now() - t["started"])
            self.say(t["num"], "交付", f"做了什么：{did}\n核对：{checked}\n没测：{untested}\n慢在哪：{slow}")
            self.log("finish", t["num"], files=len(changed), waived=len(waived))
        return result

    def run_checks(self, changed, num):
        out = []
        for c in self.conf["checks"]:
            if not any(changes.match(f, c["when"]) for f in changed):
                continue
            start, limit = now(), int(c.get("minutes", 10)) * 60
            try:
                r = subprocess.run(c["cmd"], shell=True, cwd=store.ROOT, capture_output=True, timeout=limit)
            except subprocess.TimeoutExpired:
                self.clock("检查/" + c["name"], now() - start, False, num, c["cmd"], "超时")
                raise Stop(f"检查“{c['name']}”超过 {limit // 60} 分钟，已停止")
            self.clock("检查/" + c["name"], now() - start, not r.returncode, num, c["cmd"])
            tail = (r.stdout + r.stderr).decode("utf-8", "replace").strip()[-1500:]
            if r.returncode:
                raise Stop(f"检查“{c['name']}”没通过（{c['cmd']}）：\n{tail}")
            out.append({"name": c["name"], "seconds": round(now() - start, 1)})
        return out

    def verdict(self, key, passed, body):
        self.named()
        t = self.task(key)
        self.expect(t, "review")
        if self.who == t["holder"]:
            raise Stop("不能验收自己的交付")
        if self.who != "user" and not self.roles[self.who]["review"]:
            raise Stop(f"{self.who} 没有验收权限，由负责人、验收者或用户验收")
        body = self.text(body, "核对了哪些条件、怎么核对的" if passed else "哪条不成立、要改成什么样", 6)
        with write(self.db):
            self.put(t["num"], status="done" if passed else "todo", pinned=0 if passed else 1, reason="" if passed else body)
            self.say(t["num"], "验收通过" if passed else "退回", body)
            self.log("accept" if passed else "return", t["num"])

    # ---- 提问与经验 ----
    def ask(self, question, why="", options=(), task=None, user=False):
        self.named()
        if user and self.who != "lead":
            raise Stop("只有负责人能问用户。去掉 --user，问题会交给负责人")
        with write(self.db):
            num = self.db.execute("insert into ask(task,at,who,target,question,why,options) values(?,?,?,?,?,?,?)",
                                  (number(task) if task else None, now(), self.who, "user" if user else "lead", self.text(question, "问题"),
                                   why, json.dumps(list(options), ensure_ascii=False))).lastrowid
            self.log("ask", number(task) if task else None, ask=num)
        return num

    def one_ask(self, key):
        row = self.db.execute("select * from ask where num=?", (str(key).upper().removeprefix("Q"),)).fetchone()
        if not row:
            raise Stop(f"没有提问 {key}")
        if row["answered"]:
            raise Stop(f"Q{row['num']} 已经答复过：{row['answer']}")
        return dict(row)

    def answer(self, key, body, quoted=False):
        """quoted 表示负责人转记用户在对话里的原话。"""
        self.chief("答复")
        q, body = self.one_ask(key), self.text(body, "答复", 1)
        if q["target"] == "user" and self.who != "user" and not quoted:
            raise Stop(f"Q{q['num']} 要用户本人答复。用户已经在对话里说了，就加 --from-user 并记原话")
        with write(self.db):
            by = "user" if self.who == "user" or quoted else self.who
            self.db.execute("update ask set answer=?,by=?,answered=? where num=?", (body, by, now(), q["num"]))
            if q["task"]:
                self.say(q["task"], "答复", f"Q{q['num']} {q['question']}\n{'用户' if by == 'user' else '负责人'}：{body}")
            self.log("answer", q["task"], ask=q["num"], by=by)

    def escalate(self, key, why):
        self.chief("转给用户")
        q = self.one_ask(key)
        with write(self.db):
            self.db.execute("update ask set target='user',why=? where num=?", (self.text(why, "为什么必须用户决定、不决定的后果"), q["num"]))
            self.log("escalate", q["task"], ask=q["num"])

    def learn(self, key, title, body, bounds="", evidence="", level="confirmed", task=None):
        self.named()
        if level == "confirmed" and not evidence.strip():
            raise Stop("已核实的经验要写 --evidence。还没核实就用 --level lead")
        with write(self.db):
            self.db.execute("insert into fact(key,title,body,bounds,evidence,level,who,task,at) values(?,?,?,?,?,?,?,?,?)",
                            (self.text(key, "关键词").strip("/").lower(), self.text(title, "标题"), self.text(body, "内容"), bounds, evidence, level, self.who,
                             number(task) if task else None, now()))
            self.log("learn", number(task) if task else None, key=key)

    def recall(self, query=""):
        """每个关键词只取最新一条，撤回的不列。"""
        rows = [dict(r) for r in self.db.execute("select * from fact where num in(select max(num) from fact group by key) and level<>'withdrawn' order by num desc")]
        words = query.lower().split()
        return [r for r in rows if all(w in " ".join((r["key"], r["title"], r["body"], r["bounds"])).lower() for w in words)]

    # ---- 计时与改进 ----
    def clock(self, op, seconds, ok, task=None, cmd="", remark=""):
        with write(self.db):
            self.db.execute("insert into run(at,who,task,op,cmd,seconds,ok,remark) values(?,?,?,?,?,?,?,?)",
                            (now(), self.who, task, op, cmd[:500], round(seconds, 1), int(ok), remark))

    def known(self, op, fresh):
        """操作名要统一，才能前后比较。新名字要说明是什么。"""
        names = set(store.operations()) | {r[0] for r in self.db.execute("select distinct op from run")}
        if op not in names and not fresh:
            raise Stop(f"没有“{op}”这个操作名。已有：{'、'.join(sorted(names)) or '无'}。确实是新的就加 --new 说明")

    def current(self):
        mine = [t for t in self.tasks("running") if t["holder"] == self.who]
        return mine[0]["num"] if mine else None

    def median(self, op, start=0, end=None, last=10):
        rows = [r[0] for r in self.db.execute("select seconds from run where op=? and ok=1 and at>=? and at<? order by num desc limit ?", (op, start, end or now() + 1, last))]
        return (sorted(rows)[len(rows) // 2] if rows else None), len(rows)

    def slower(self, op):
        """最近一次成功的比平时慢一半以上，而且多出半分钟以上，才提醒。"""
        rows = [r[0] for r in self.db.execute("select seconds from run where op=? and ok=1 order by num desc limit 11", (op,))]
        if len(rows) < 4:
            return None
        usual = sorted(rows[1:])[len(rows[1:]) // 2]
        return (rows[0], usual) if rows[0] > usual * 1.5 and rows[0] - usual > 30 else None

    def ops(self, start=0):
        out = []
        for r in self.db.execute("select op,count(*) n,sum(seconds) total,sum(case when ok=0 then seconds else 0 end) lost,sum(1-ok) failed from run where at>=? group by op order by total desc", (start,)):
            r = dict(r)
            r["median"], r["slower"] = self.median(r["op"])[0], self.slower(r["op"])
            r["limit"] = self.conf["limits"].get(r["op"])
            r["title"] = store.operations().get(r["op"], {}).get("title", r["op"])
            out.append(r)
        return out

    def times(self, num):
        """一项任务的时间去向，单位秒。"""
        ev = [dict(r) for r in self.db.execute("select at,action from event where task=? order by num", (num,))]
        t, out = self.task(num), {"wait": 0, "work": 0, "review": 0, "stopped": 0, "returned": sum(e["action"] == "return" for e in ev)}
        state = {"add": "wait", "take": "work", "finish": "review", "return": "wait", "handoff": "wait", "block": "stopped", "paused": "stopped", "todo": "wait", "accept": None, "closed": None, "merged": None}
        at = where = None
        for e in ev + [{"at": now(), "action": None}]:
            if where:
                out[where] += e["at"] - at
            if e["action"] is None or e["action"] in state:
                at, where = e["at"], state.get(e["action"], where)
        out["machine"] = self.db.execute("select coalesce(sum(seconds),0) from run where task=?", (t["num"],)).fetchone()[0]
        return out

    def last_retro(self):
        return self.db.execute("select coalesce(max(at),0) from event where action='retro'").fetchone()[0]

    def since_retro(self):
        return self.db.execute("select count(distinct task) from event where action='accept' and at>?", (self.last_retro(),)).fetchone()[0]

    def retro_due(self):
        return self.conf["retro_every"] > 0 and self.since_retro() >= self.conf["retro_every"]

    def retro(self, body):
        self.chief("复盘")
        with write(self.db):
            self.log("retro", None, text=self.text(body, "复盘结论：时间主要花在哪、改什么、提示词改了哪条", 6))

    def improves(self, *status):
        rows = [dict(r) for r in self.db.execute("select * from improve order by num desc")]
        return [r for r in rows if not status or r["status"] in status]

    def one_improve(self, key, *status):
        row = self.db.execute("select * from improve where num=?", (str(key).upper().removeprefix("I"),)).fetchone()
        if not row or row["status"] not in status:
            raise Stop(f"没有处在这一步的改进 {key}")
        return dict(row)

    def suggest(self, title, kind, op=""):
        """谁都能提，由负责人决定试不试。"""
        self.named()
        with write(self.db):
            num = self.db.execute("insert into improve(at,who,kind,title,op,status) values(?,?,?,?,?,'proposed')", (now(), self.who, kind, self.text(title, "哪里慢或哪里不对，建议怎么改", 6), op)).lastrowid
            self.log("suggest", None, improve=num)
        return num

    def attempt(self, key):
        """开始试行。记下改之前的耗时，之后用同一个操作名比较。"""
        self.chief("试行改进")
        i = self.one_improve(key, "proposed")
        before, count = self.median(i["op"]) if i["op"] else (None, 0)
        if i["op"] and not count:
            raise Stop(f"“{i['op']}”还没有成功的计时，先量一次再改，否则没法比较")
        with write(self.db):
            self.db.execute("update improve set status='trying',before=?,started=? where num=?", (before, now(), i["num"]))
            self.log("try", None, improve=i["num"])

    def settle(self, key, keep, why):
        self.chief("改进的去留")
        i, why = self.one_improve(key, "proposed", "trying"), self.text(why, "结果和理由")
        after, count = self.median(i["op"], i["started"]) if i["op"] and i["started"] else (None, 0)
        if keep:
            if i["status"] != "trying":
                raise Stop("先用 try 开始试行，再决定保留")
            if i["op"] and not count:
                raise Stop(f"改了之后“{i['op']}”还没跑过，没有结果可比")
            if i["op"] and after >= i["before"]:
                raise Stop(f"没有变快：改前 {i['before']} 秒，改后 {after} 秒。用 --drop 退回，或换个办法")
        with write(self.db):
            self.db.execute("update improve set status=?,after=?,ended=?,result=? where num=?", ("kept" if keep else "dropped", after, now(), why, i["num"]))
            self.log("settle", None, improve=i["num"], keep=keep)
        return {**i, "after": after, "count": count}

    def stats(self):
        """按已验收的任务算速度。样本少于 5 项就不推算。"""
        done = [dict(r) for r in self.db.execute("select e.at,t.role,t.layer,t.spent,t.num from event e join task t on t.num=e.task where e.action='accept' and t.status='done'")]
        done = list({d["num"]: d for d in done}.values())
        left = [t for t in self.tasks("todo", "running", "review", "blocked")]
        spent = sorted(d["spent"] / 3600 for d in done)
        out = {"done": len(done), "left": len(left), "median_hours": round(spent[len(spent) // 2], 2) if spent else None, "per_day": None, "days": None}
        if len(done) >= 5:
            recent = [d for d in done if d["at"] > now() - 14 * 86400]
            span = max((now() - min(d["at"] for d in recent)) / 86400, 1) if recent else 0
            if recent:
                out["per_day"] = round(len(recent) / span, 1)
                out["days"] = round(len(left) / (len(recent) / span), 1)
        return out


def report(items):
    return "\n".join(f"  {i['path']}:{i['line']}  {i['why']}\n      {i['code']}" for i in items[:30]) + (f"\n  ……共 {len(items)} 处" if len(items) > 30 else "")
