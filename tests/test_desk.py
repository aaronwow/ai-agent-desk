"""装进临时项目，用真实命令跑。python -B tests/test_desk.py"""
import http.client, json, os, shutil, subprocess, sys, tempfile, threading, time, unittest
from pathlib import Path

KIT = Path(__file__).resolve().parents[1]
ENV = {**os.environ, "PYTHONUTF8": "1", "PYTHONDONTWRITEBYTECODE": "1", "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
       "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"}


class Base(unittest.TestCase):
    ext = ()
    git = True

    def setUp(self):
        self.dir = Path(tempfile.mkdtemp(prefix="desk-"))
        self.addCleanup(shutil.rmtree, self.dir, True)
        self.write("AGENTS.md", "# 规范\n\n用制表符。\n")
        self.write("src/a.txt", "1\n")
        if self.git:
            self.sh("git", "init", "-q")
            self.commit()
        self.install(*self.ext)

    def sh(self, *cmd, ok=True, text=None):
        r = subprocess.run(cmd, cwd=self.dir, capture_output=True, env=ENV, input=text and text.encode())
        out = (r.stdout + r.stderr).decode()
        if ok is not None:
            self.assertEqual(r.returncode == 0, ok, f"{cmd}\n{out}")
        return out

    def install(self, *ext, ok=True, extra=()):
        return self.sh(sys.executable, str(KIT / "install.py"), str(self.dir), *(["--ext", *ext] if ext else []), *extra, ok=ok)

    def commit(self):
        self.sh("git", "add", "-A")
        self.sh("git", "commit", "-qm", "x")

    def write(self, name, text):
        p = self.dir / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(text if isinstance(text, bytes) else text.encode())

    def desk(self, *args, who="lead", ok=True, text=None):
        cmd = [sys.executable, "-B", ".desk/desk.py", args[0], *(["--as", who] if who else []), *args[1:]]
        return self.sh(*cmd, ok=ok, text=text)

    def no(self, *args, who="lead", has=""):
        out = self.desk(*args, who=who, ok=False)
        self.assertNotIn("Traceback", out)
        self.assertIn(has, out)
        return out

    def job(self, title="甲", role="worker", *more):
        return self.desk("add", "任务" + title, "--role", role, "--goal", "目标", "--accept", "a.txt 是 2", *more)

    def done(self, num=1, who="worker", *more, ok=True):
        return self.desk("finish", f"T{num}", "--did", "改了 a", "--checked", "看过文件", "--untested", "无", "--slow", "无", *more, who=who, ok=ok)


class Attach(Base):
    def test_restores_every_byte(self):
        """各种编码和换行，接入再剥离后一字不差。"""
        for old in (b"", b"# a", b"# a\n", b"# a\r\n\r\nb\r\n", b"\xef\xbb\xbf# bom\n", "中文\n\n\n".encode(), b"a\r\nb\nc"):
            self.desk("detach")
            self.write("AGENTS.md", old)
            self.write("CLAUDE.md", old)
            self.desk("attach")
            now = (self.dir / "AGENTS.md").read_bytes()
            self.assertTrue(now.startswith(old))
            self.assertIn(b".desk/START.md", now)
            self.assertIn(b".desk/START.md", (self.dir / "CLAUDE.md").read_bytes())
            self.desk("attach")
            self.assertEqual(now, (self.dir / "AGENTS.md").read_bytes(), "重复接入不应再加一段")
            self.desk("detach")
            self.assertEqual((self.dir / "AGENTS.md").read_bytes(), old)
            self.assertEqual((self.dir / "CLAUDE.md").read_bytes(), old)

    def test_edits_after_attach_survive(self):
        with open(self.dir / "AGENTS.md", "ab") as f:
            f.write("后来加的\n".encode())
        self.desk("detach")
        self.assertEqual((self.dir / "AGENTS.md").read_text("utf-8"), "# 规范\n\n用制表符。\n后来加的\n")

    def test_created_file_is_removed_and_claude_reference_left_alone(self):
        self.desk("detach")
        (self.dir / "AGENTS.md").unlink()
        self.write("CLAUDE.md", "@AGENTS.md\n")
        self.desk("attach")
        self.assertEqual((self.dir / "CLAUDE.md").read_text(), "@AGENTS.md\n")
        self.desk("detach")
        self.assertFalse((self.dir / "AGENTS.md").exists())

    def test_upgrade_keeps_project_files(self):
        self.job()
        self.write(".desk/notes/all.md", "只属于本项目\n")
        self.write(".desk/rules.json", "[]")
        self.install("game")
        self.assertIn("甲", self.desk("list"))
        self.assertIn(".desk/notes/all.md", self.desk("start"))
        self.assertIn("策划组", self.desk("roles"))
        self.write(".desk/START.md", "改过")
        self.assertIn("START.md", self.install(ok=False))
        self.assertEqual((self.dir / ".desk/START.md").read_text("utf-8"), "改过")
        self.install(extra=("--force",))
        self.assertTrue(list((self.dir / ".desk/data").glob("replaced-*/START.md")))
        self.assertIn("策划组", self.desk("roles"), "升级后扩展还在")

    def test_foreign_folder_untouched(self):
        other = self.dir / "other"
        (other / ".desk").mkdir(parents=True)
        self.sh(sys.executable, str(KIT / "install.py"), str(other), ok=False)
        self.assertEqual(list((other / ".desk").iterdir()), [])
        self.assertFalse((other / "AGENTS.md").exists())


class Flow(Base):
    def test_whole_life(self):
        self.assertIn("还没有任务", self.desk("status"))
        self.job()
        self.assertIn("take T1 --as worker", self.desk("start", who="worker"))
        self.assertIn("不要问用户", self.desk("send", "1"))
        self.desk("take", "T1", who="worker")
        self.write("src/a.txt", "2\n")
        self.assertIn("范围外 src/a.txt", self.desk("changes", "1"))
        self.assertIn("src/a.txt", self.done(ok=False))
        self.no("scope", "1", "--add", "src", who="worker", has="为什么")
        self.desk("scope", "1", "--add", "src", "--why", "就是改它", who="worker")
        self.done()
        self.assertIn("不归你", self.desk("next", who="worker"))
        self.assertNotIn("不归你", self.desk("next", who="reviewer"))
        self.no("accept", "1", "我自己看过了没问题", who="worker", has="不能验收自己")
        self.desk("return", "1", "数字应该是 3，现在是 2", who="reviewer")
        self.job("乙", "worker", "--layer", "0")
        self.assertIn("T1", self.desk("next"), "退回的排最前，层次更低的也要等")
        self.desk("take", who="worker")
        self.write("src/a.txt", "3\n")
        self.commit()
        self.done()
        self.assertIn("T2", self.desk("accept", "1", "打开文件看过，是 3", who="reviewer"))
        self.assertIn("退回 1 次", self.desk("times", "1"))

    def test_one_at_a_time_and_order(self):
        self.job("上层", "worker", "--layer", "5", "--scope", "src")
        self.job("底层", "worker", "--layer", "1", "--scope", "src")
        self.no("take", "T1", who="worker", has="T2")
        self.no("take", "T2", who="reviewer", has="各岗位只做自己的任务")
        self.desk("pick", "1", "急用")
        self.desk("take", "T1", who="worker")
        self.no("take", "T2", who="worker", has="同时只做 1 项")
        self.done()
        self.no("take", "T2", who="worker", has="先验收")

    def test_changes_present_before_take_are_not_blamed(self):
        self.write("old.txt", "别人没提交的")
        self.write("src/a.txt", "别人改到一半")
        self.job("甲", "worker", "--scope", "src")
        self.desk("take", who="worker")
        self.assertIn("没有改动", self.desk("changes", "1"))
        self.write("src/b.txt", "新")
        (self.dir / "src/a.txt").unlink()
        out = self.desk("changes", "1")
        self.assertIn("src/a.txt", out)
        self.assertIn("src/b.txt", out)
        self.assertNotIn("old.txt", out)

    def test_handoff_keeps_file_list(self):
        self.job("甲", "worker", "--scope", "src")
        self.desk("take", who="worker")
        self.write("extra.txt", "1")
        self.desk("handoff", "1", "先停在这里", "--then", "接着改 a", who="worker")
        self.commit()
        self.desk("take", who="worker")
        self.assertIn("extra.txt", self.done(ok=False))
        self.done(1, "worker", "--outside", "临时文件，下一步删")

    def test_no_accept_no_take(self):
        self.desk("add", "甲甲", "--role", "worker")
        self.no("take", who="worker", has="没写怎么算完成")

    def test_needs_merge_split(self):
        for n in "甲乙丙":
            self.job(n)
        self.desk("need", "2", "--add", "1")
        self.desk("need", "3", "--add", "2")
        self.no("need", "1", "--add", "3", has="互相等待")
        self.no("pick", "3", "想先做", has="前置还没完成")
        self.no("close", "1", "不要了", has="T2")
        self.desk("merge", "1", "2", "--why", "同一件事")
        self.assertIn("并入 T2", self.desk("show", "1"))
        self.assertIn("等前置 T1", self.desk("list"))
        self.no("reopen", "2", "再来", has="已并入")
        self.desk("split", "3", "-", "--why", "太大", text=json.dumps([{"title": "前半", "accept": "好"}, {"title": "后半", "accept": "好"}]))
        self.assertIn("等前置 T1、T4、T5", self.desk("list", "-q", "丙"))
        self.job("别的岗位", "reviewer")
        self.no("merge", "1", "6", "--why", "试试", has="只归一个岗位")
        self.assertIn("T6", self.desk("list"), "失败的合并不留下一半")

    def test_only_lead_reaches_user(self):
        self.no("ask", "用红色吗", "--user", who="worker", has="只有负责人能问用户")
        self.desk("ask", "用红色吗", "--options", "红", "蓝", who="worker")
        self.assertIn("先答复岗位的提问", self.desk("next"))
        self.no("answer", "1", "红", who="worker", has="负责人决定")
        self.desk("escalate", "1", "只有他知道喜好")
        self.no("answer", "1", "红", has="用户本人")
        self.desk("answer", "1", "红", "--from-user")
        self.assertIn("没有等答复", self.desk("asks"))

    def test_worker_can_only_propose(self):
        self.desk("add", "顺便发现的", "--role", "worker", who="worker")
        self.assertIn("待定", self.desk("list"))
        self.no("approve", "1", who="worker", has="负责人决定")
        self.no("pause", "1", "不想做", who="worker", has="负责人决定")
        self.no("add", "没身份", who="", has="身份")
        self.desk("approve", "1")

    def test_checks_block_delivery(self):
        conf = json.loads((self.dir / ".desk/config.json").read_text("utf-8"))
        conf["checks"] = [{"name": "数字", "when": ["src/**"], "cmd": f'"{sys.executable}" -c "import sys;sys.exit(open(\'src/a.txt\').read()!=\'2\\n\')"'}]
        self.write(".desk/config.json", json.dumps(conf))
        self.job("甲", "worker", "--scope", "src")
        self.desk("take", who="worker")
        self.write("src/a.txt", "9\n")
        self.assertIn("没通过", self.done(ok=False))
        self.write("src/a.txt", "2\n")
        self.done()
        self.assertIn("检查/数字", self.desk("times"))

    def test_facts(self):
        self.no("learn", "build/cache", "缓存", "可以复用", has="evidence")
        self.desk("learn", "build/cache", "缓存", "可以复用", "--evidence", "量过两次")
        self.desk("learn", "build/cache", "缓存", "换版本后不能复用", "--evidence", "量过三次")
        out = self.desk("recall", "缓存")
        self.assertIn("换版本后", out)
        self.assertNotIn("可以复用", out)

    def test_doctor_and_backup(self):
        self.job()
        self.assertNotIn("有问题", self.desk("doctor"))
        self.desk("backup", "copy.sqlite3")
        self.no("backup", "copy.sqlite3", has="已存在")


class Improve(Base):
    def run_op(self, seconds, *more, ok=True, who="worker"):
        return self.desk("run", "build", *more, "--seconds", str(seconds), who=who, ok=ok)

    def test_run_keeps_exit_code_and_time(self):
        self.job("甲", "worker", "--scope", "src")
        self.desk("take", who="worker")
        self.no("run", "build", "--", sys.executable, "-c", "pass", who="worker", has="没有“build”这个操作名")
        self.desk("run", "build", "--new", "整个工程", "--", sys.executable, "-c", "print('hi')", who="worker")
        r = subprocess.run([sys.executable, "-B", ".desk/desk.py", "run", "--as", "worker", "build", "--", sys.executable, "-c", "raise SystemExit(7)"], cwd=self.dir, env=ENV, capture_output=True)
        self.assertEqual(r.returncode, 7)
        out = self.desk("times", "1")
        self.assertIn("build", out)
        self.assertIn("失败", out)

    def test_slow_warning_and_limit(self):
        self.run_op(100, "--new", "编译")
        for _ in range(3):
            self.run_op(100)
        self.assertNotIn("慢很多", self.run_op(120))
        self.assertIn("慢很多", self.run_op(300))
        conf = json.loads((self.dir / ".desk/config.json").read_text("utf-8"))
        self.write(".desk/config.json", json.dumps({**conf, "limits": {"build": 90}}))
        self.assertIn("超过上限", self.run_op(100))

    def test_improvement_needs_numbers(self):
        self.no("improve", "编译重复跑", "--op", "build", who="worker", has="操作名")
        self.run_op(100, "--new", "编译")
        self.desk("improve", "编译重复跑，改成只编改过的", "--op", "build", who="worker")
        self.no("try", "1", who="worker", has="负责人决定")
        self.no("settle", "1", "感觉快了", "--keep", has="try")
        self.desk("try", "1")
        self.no("settle", "1", "感觉快了", "--keep", has="还没跑过")
        self.run_op(110)
        self.no("settle", "1", "感觉快了", "--keep", has="没有变快")
        self.run_op(40)
        self.run_op(40)
        self.assertIn("改后 40 秒", self.desk("settle", "1", "只编改过的", "--keep"))

    def test_retro_reminder(self):
        conf = json.loads((self.dir / ".desk/config.json").read_text("utf-8"))
        self.write(".desk/config.json", json.dumps({**conf, "retro_every": 1}))
        self.job("甲", "worker", "--scope", "src")
        self.job("乙", "worker")
        self.desk("take", who="worker")
        self.desk("finish", "1", "--did", "做了", "--checked", "看了", "--untested", "无", "--slow", "等编译等了两次", who="worker")
        self.assertIn("该复盘了", self.desk("accept", "1", "逐条看过，都成立"))
        out = self.desk("retro")
        self.assertIn("等编译等了两次", out)
        self.no("retro", "--done", "编译占大头，先改它", who="worker", has="负责人决定")
        self.assertIn("T2", self.desk("retro", "--done", "编译占大头，先改它"))


class NoGit(Base):
    git = False

    def test_files_listed_by_hand(self):
        self.job("甲", "worker", "--scope", "src")
        self.desk("take", who="worker")
        self.assertIn("--files", self.done(ok=False))
        self.done(1, "worker", "--files", "src/a.txt")


class Game(Base):
    ext = ("game",)

    def test_seed_roles_and_handbooks(self):
        out = self.desk("seed")
        self.assertIn("T23", out)
        self.assertIn("T1 ", self.desk("next"))
        self.no("seed", has="已经有任务")
        self.assertIn("departments/design.md", self.desk("start", who="design-systems"))
        self.assertIn("producer.md", self.desk("start"))
        self.assertIn("没轮到你", self.desk("start", who="env-water"))
        self.assertNotIn("不归你", self.desk("next", who="design-systems"))
        self.assertNotIn("有问题", self.desk("doctor"))

    def test_links_and_role_names(self):
        """手册里的相对链接都打得开，提到的岗位编号都存在。"""
        import re
        home = self.dir / ".desk"
        ids = set(re.findall(r"^  (\S+)", self.desk("roles"), re.M))
        dead = []
        for f in home.rglob("*.md"):
            text = f.read_text("utf-8")
            if f.name.startswith("_FORMAT"):
                continue
            for link in re.findall(r"\]\(([^)#]+)\)", text):
                if not link.startswith("http") and not (f.parent / link).exists():
                    dead.append(f"{f.relative_to(home)} -> {link}")
            for path in re.findall(r"\.desk/[\w./-]+\.(?:md|py)", text):
                if not (self.dir / path).exists() and "notes/" not in path:
                    dead.append(f"{f.relative_to(home)} -> {path}")
            for path in re.findall(r"(?<![\w(])\.\./(?:skills|departments|roles)/[\w-]+\.md", text):
                if not (f.parent / path).exists():
                    dead.append(f"{f.relative_to(home)} -> {path}")
            for name in re.findall(r"\b(?:design|eng|env|art|qa)-[a-z]+(?:-[a-z]+)?\b", text):
                if name not in ids and name not in ("art-source",):
                    dead.append(f"{f.relative_to(home)} 岗位 {name}")
        self.assertEqual(sorted(set(dead)), [])

    def test_hot_rules(self):
        cases = [
            ("a_hot.rs", "let v = Vec::new();", True), ("a_hot.rs", "let x = a + b; // Vec::new()", False), ("a_hot.rs", 'let s = "Vec::new()";', False),
            ("a_hot.rs", "let v = Vec::new(); // hot-ok: 只在第一帧执行", False), ("a_hot.rs", "let v = Vec::new(); // hot-ok:", True),
            ("a_hot.rs", "let n = items.len();", False), ("a_hot.rs", "state.lock().unwrap()", True), ("a.rs", "let v = Vec::new();", False),
            ("a_hot.rs", "// cold:begin\nlet v = Vec::new();\n// cold:end", False), ("b.rs", "// hot:begin\nlet v = vec![1];\n// hot:end", True),
            ("b.rs", "// hot:begin\nlet v = 1;", True),
            ("M.hot.cpp", "auto* A = new FThing();", True), ("M.hot.cpp", "TArray<int32> Out;", True), ("M.hot.cpp", "TArray<int32, TInlineAllocator<8>> Out;", False),
            ("M.hot.cpp", "const FVector Next = Position + Velocity * Dt;", False), ("M.hot.cpp", "GetWorld()->SpawnActor<AThing>(C);", True),
            ("M.hot.cpp", "void Step(const TArray<FVector>& In, float Dt)", False),
            ("m.hot.ts", "const p = new Vec3();", True), ("m.hot.ts", "for (let i = 0; i < n; i++) { x[i] += v[i]; }", False), ("m.hot.ts", "const o = {x: 1};", True),
            ("m.hot.ts", "list.map(f)", True), ("m.ts", "const p = new Vec3();", False),
            ("M.hot.cs", "var v = new Vector3(1, 2, 3);", False), ("M.hot.cs", "var v = new List<int>();", True),
            ("server/rules/hit.rs", "let t = Instant::now();", True), ("server/host/net.rs", "let t = Instant::now();", False),
            ("server/rules/hit.rs", "let t = Instant::now(); // pure-ok: 只用于日志", False),
        ]
        for i, (name, code, bad) in enumerate(cases):
            path = f"c{i}/{name}" if "/" not in name else name
            self.write(path, code + "\n")
            with self.subTest(name=name, code=code):
                out = self.desk("lint", path, ok=not bad)
                self.assertNotIn("Traceback", out)

    def test_finish_stops_on_hot_rule(self):
        self.desk("add", "移动", "--role", "eng-server-gameplay", "--accept", "能走", "--scope", "server")
        self.desk("take", who="eng-server-gameplay")
        self.write("server/move_hot.rs", "fn step() { let v: Vec<u8> = Vec::new(); }\n")
        self.assertIn("move_hot.rs:1", self.done(1, "eng-server-gameplay", ok=False))
        self.write("server/move_hot.rs", "fn step(x: &mut f32) { *x += 1.0; }\n")
        self.done(1, "eng-server-gameplay")
        self.desk("accept", "1", "跑过一遍，能走", who="qa-function")


class Web(Base):
    def setUp(self):
        super().setUp()
        self.port = 18766 + os.getpid() % 2000
        self.server = subprocess.Popen([sys.executable, "-B", ".desk/desk.py", "serve", "--no-open", "--port", str(self.port)], cwd=self.dir, env=ENV, stdout=subprocess.PIPE)
        self.server.stdout.readline()

    def tearDown(self):
        self.server.kill()
        self.server.wait()
        self.server.stdout.close()

    def call(self, method, path, data=None, **head):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=20)
        c.request(method, path, data and json.dumps(data), {k.replace("_", "-"): v for k, v in head.items()})
        r = c.getresponse()
        body = r.read()
        c.close()
        return r.status, body

    def do(self, name, *args, **extra):
        return self.call("POST", "/api/do", {"do": name, "args": args, "with": extra}, X_Desk="1")

    def test_pages_and_actions(self):
        for path in ("/", "/app.js", "/style.css"):
            self.assertEqual(self.call("GET", path)[0], 200)
        self.assertEqual(self.call("GET", "/../desk.py")[0], 404)
        self.assertEqual(self.do("add", title="甲甲", role="worker", accept="好", goal="", layer=1, prio=1, needs=[])[0], 200)
        code, body = self.do("add", title="乙乙", role="nobody")
        self.assertEqual(code, 400)
        self.assertIn("哪个岗位", json.loads(body)["error"])
        self.assertEqual(self.do("take", 1)[0], 400)
        state = json.loads(self.call("GET", "/api/state")[1])
        self.assertEqual([t["title"] for t in state["tasks"]], ["甲甲"])
        self.assertIn("T1", json.loads(self.call("GET", "/api/task?num=1")[1])["message"])
        self.desk("ask", "选哪个颜色", "--user")
        self.assertEqual(self.do("answer", 1, "红")[0], 200)
        self.assertIn("没有等答复", self.desk("asks"))

    def test_other_sites_are_refused(self):
        good = {"do": "add", "with": {"title": "坏坏", "role": "worker"}}
        self.assertEqual(self.call("POST", "/api/do", good)[0], 403)
        self.assertEqual(self.call("POST", "/api/do", good, X_Desk="1", Origin="http://evil.example")[0], 403)
        self.assertEqual(self.call("GET", "/api/state", Host="evil.example")[0], 403)
        self.assertEqual(json.loads(self.call("GET", "/api/state")[1])["tasks"], [])


def suite():
    return unittest.defaultTestLoader.loadTestsFromModule(sys.modules[__name__])


if __name__ == "__main__":
    # 每个用例有自己的临时项目，互不影响，所以分到几个线程一起跑。
    from concurrent.futures import ThreadPoolExecutor
    pick = sys.argv[1:]
    cases = [c for group in suite() for c in group if not pick or any(p in c.id() for p in pick)]
    begin = time.time()

    def one(case):
        r = unittest.TestResult()
        case.run(r)
        return case, r
    failed = 0
    with ThreadPoolExecutor(8) as pool:
        for case, r in pool.map(one, cases):
            for who, trace in r.errors + r.failures:
                failed += 1
                print(f"没通过 {who}\n{trace}")
    print(f"{len(cases)} 项，{failed} 处没通过，{time.time() - begin:.0f} 秒")
    raise SystemExit(1 if failed or not cases else 0)
