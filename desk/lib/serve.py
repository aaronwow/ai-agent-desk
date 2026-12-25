"""看板。只在本机打开，身份是用户本人，所有写入走与命令行相同的规则。"""
import json, sys, webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from .flow import NAMES, Desk
from .store import HOME, ROOT, Stop, departments, extensions

FILES = {"/": ("index.html", "text/html"), "/app.js": ("app.js", "text/javascript"), "/style.css": ("style.css", "text/css")}
# 网页能做的事。领取、交付和计时属于岗位，不在网页里做。
ACTIONS = {"add", "edit", "need", "approve", "pick", "pause", "resume", "close", "reopen", "merge", "split", "scope", "verdict", "ask", "answer", "escalate", "learn", "suggest", "attempt", "settle", "retro"}


def state(d):
    note, task = d.advice()
    rows = d.tasks()
    done = {t["num"] for t in rows if t["status"] == "done"}
    links = {}
    for r in d.db.execute("select task,onto from need"):
        links.setdefault(r["task"], []).append(r["onto"])
    keep = ("num", "title", "goal", "accept", "role", "layer", "prio", "pinned", "status", "holder", "reason", "merged", "started", "updated")
    return {
        "project": ROOT.name, "names": NAMES, "layers": next((e["layers"] for e in extensions() if e.get("layers")), []),
        "roles": [{k: r[k] for k in ("id", "name", "dept", "review")} for r in d.roles.values()],
        "departments": [{"id": x["id"], "title": x["title"]} for x in departments()],
        "tasks": [{**{k: t[k] for k in keep}, "needs": links.get(t["num"], []), "waits": [n for n in links.get(t["num"], []) if n not in done]} for t in rows],
        "queue": [t["num"] for t in d.queue()], "advice": {"note": note, "task": task and task["num"]},
        "asks": d.asks(), "facts": d.recall(), "stats": d.stats(), "ops": d.ops(), "improves": d.improves(),
        "retro": {"since": d.since_retro(), "every": d.conf["retro_every"], "last": d.last_retro()},
    }


def detail(d, key):
    from desk import brief, handbooks, message
    t = d.task(key)
    return {"task": t, "notes": d.notes(t["num"]), "times": d.times(t["num"]), "needs": [n["num"] for n in d.needs(t["num"])],
            "unlocks": [n["num"] for n in d.unlocks(t["num"])], "brief": brief(d, t),
            "message": message(d, t) if t["role"] in d.roles else "", "docs": handbooks(d, t["role"]) if t["role"] in d.roles else []}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def reply(self, code, body, kind="application/json"):
        data = body if isinstance(body, bytes) else json.dumps(body, ensure_ascii=False).encode()
        self.send_response(code)
        for k, v in (("Content-Type", kind + "; charset=utf-8"), ("Content-Length", str(len(data))), ("Cache-Control", "no-store"),
                     ("X-Content-Type-Options", "nosniff"), ("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")):
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(data)

    def local(self):
        """挡住别的网站借用户的浏览器来访问本机看板。"""
        port = self.server.server_address[1]
        hosts = {f"127.0.0.1:{port}", f"localhost:{port}"}
        origin = self.headers.get("Origin")
        return self.headers.get("Host") in hosts and (origin is None or origin in {"http://" + h for h in hosts})

    def work(self, call):
        d = None
        try:
            d = Desk("user")
            self.reply(200, call(d))
        except Stop as e:
            self.reply(400, {"error": str(e)})
        except (KeyError, TypeError, ValueError) as e:
            self.reply(400, {"error": f"参数不对：{e}"})
        finally:
            if d:
                d.db.close()

    def do_GET(self):
        path, _, query = self.path.partition("?")
        if not self.local():
            return self.reply(403, {"error": "只能在本机打开"})
        if path in FILES:
            name, kind = FILES[path]
            return self.reply(200, (HOME / "web" / name).read_bytes(), kind)
        if path == "/api/state":
            return self.work(state)
        if path == "/api/task":
            return self.work(lambda d: detail(d, query.removeprefix("num=")))
        self.reply(404, {"error": "没有这个页面"})

    def do_POST(self):
        if not self.local() or self.headers.get("X-Desk") != "1" or self.path != "/api/do":
            return self.reply(403, {"error": "不接受这个请求"})
        size = int(self.headers.get("Content-Length") or 0)
        if size > 1_000_000:
            return self.reply(413, {"error": "内容太长"})
        body = self.rfile.read(size)

        def call(d):
            data = json.loads(body)
            if data["do"] not in ACTIONS:
                raise Stop("网页不能做这一步")
            getattr(d, data["do"])(*data.get("args", []), **data.get("with", {}))
            return {"ok": True}
        self.work(call)


def run(port, show=True):
    try:
        server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    except OSError:
        raise Stop(f"端口 {port} 被占用。看板可能已经开着，或用 --port 换一个")
    url = f"http://127.0.0.1:{port}"
    print(f"看板：{url}  按 Ctrl+C 关闭", flush=True)
    if show:
        webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
