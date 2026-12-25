"""规则检查：某类文件里不许出现某些写法。规则写在扩展的 rules.json 和项目的 .desk/rules.json，交付时自动检查改过的文件。

作用范围有两种：文件名符合 files，或文件里用注释标出的一段：
    // hot:begin   ...   // hot:end      这一段按规则检查
    // cold:begin  ...   // cold:end     在整份受检的文件里排除一段，例如启动时的预分配
确实要例外时，在同一行或上一行写  hot-ok: 原因 。没有原因不算。
"""
import json, re
from .changes import match, tracked
from .store import HOME, ROOT, extensions

CLIKE = "rs c cc cpp h hpp inl cs js jsx mjs ts tsx go java kt swift glsl hlsl usf ush".split()
HASH = "py sh rb gd toml yaml yml".split()
DASH = "lua sql".split()
STRING = r'"(?:\\.|[^"\\\n])*"|(?<![0-9A-Za-z])' + r"'(?:\\.|[^'\\\n])*'"
SKIP = {
    "rs": re.compile(r'//[^\n]*|/\*.*?\*/|\bb?r(?P<h>#*)".*?"(?P=h)|"(?:\\.|[^"\\])*"|' + r"'(?:\\[^'\n]+|[^\\'\n])'", re.S),
    "c": re.compile(r'//[^\n]*|/\*.*?\*/|\bR"(?P<h>[^(\s]*)\(.*?\)(?P=h)"|`(?:\\.|[^`\\])*`|' + STRING, re.S),
    "hash": re.compile(r'""".*?"""|' + r"'''.*?'''|#[^\n]*|" + STRING, re.S),
    "dash": re.compile(r"--\[\[.*?\]\]|--[^\n]*|" + STRING, re.S),
}


def blank(text, ext):
    """把注释和字符串换成空格，保留行号，避免把说明文字当成代码。"""
    kind = "rs" if ext == "rs" else "c" if ext in CLIKE else "hash" if ext in HASH else "dash" if ext in DASH else None
    if not kind:
        return text
    return SKIP[kind].sub(lambda m: re.sub(r"[^\n]", " ", m.group()), text)


def rules():
    out = []
    files = [e["dir"] / "rules.json" for e in extensions()] + [HOME / "rules.json"]
    for file in files:
        if file.exists():
            out += json.loads(file.read_text("utf-8"))
    off = {r["id"] for r in out if r.get("off")}
    final = {r["id"]: r for r in out if not r.get("off")}     # 同编号时以项目自己的为准
    return [r for r in final.values() if r["id"] not in off]


def lines_in(rule, path, raw):
    """返回受检的行号集合和标记错误。"""
    tag, whole = rule.get("tag", "hot"), match(path, rule.get("files", [])) or match(path.rsplit("/", 1)[-1], rule.get("files", []))
    on, wrong, inside_, cold = set(), [], None, None
    for n, line in enumerate(raw, 1):
        found = re.search(r"(?:^|[^\w])(%s|cold):(begin|end)\b" % re.escape(tag), line)
        if found:
            name, act = found.groups()
            if name == "cold":
                cold = n if act == "begin" else None
            elif act == "begin":
                inside_ = n
            elif inside_ is None:
                wrong.append((n, f"{tag}:end 前面没有 {tag}:begin"))
            else:
                inside_ = None
            continue
        if (whole or inside_) and not cold:
            on.add(n)
    if inside_:
        wrong.append((inside_, f"{tag}:begin 没有对应的 {tag}:end"))
    if cold:
        wrong.append((cold, "cold:begin 没有对应的 cold:end"))
    return on, wrong


def check(paths=None):
    """返回 (违规, 例外)，每条是 dict(path,line,rule,why,code,tag)。"""
    bad, waived, table = [], [], rules()
    for path in paths if paths is not None else tracked():
        ext = path.rsplit(".", 1)[-1].lower() if "." in path else ""
        mine = [(r, [f for f in r["forbid"] if ext in f.get("ext", [ext])]) for r in table]
        mine = [(r, f) for r, f in mine if f]
        file = ROOT / path
        if not mine or not file.is_file() or ext not in CLIKE + HASH + DASH or file.stat().st_size > 2_000_000:
            continue
        text = file.read_text("utf-8", "replace")
        raw, code = text.split("\n"), None
        for rule, forbid in mine:
            on, wrong = lines_in(rule, path, raw)
            bad += [dict(path=path, line=n, rule=rule["id"], why=why, code=raw[n - 1].strip()[:120], tag=rule.get("tag", "hot")) for n, why in wrong]
            if not on:
                continue
            code = code or blank(text, ext).split("\n")
            ok = re.compile(re.escape(rule.get("tag", "hot")) + r"-ok:\s*(\S.{3,})")
            for n in sorted(on):
                hits = [f for f in forbid if re.search(f["pattern"], code[n - 1])]
                if not hits:
                    continue
                excuse = ok.search(raw[n - 1])
                if not excuse and n > 1 and not code[n - 2].strip():     # 上一行只有注释
                    excuse = ok.search(raw[n - 2])
                item = dict(path=path, line=n, rule=rule["id"], why=hits[0]["why"], code=raw[n - 1].strip()[:120], tag=rule.get("tag", "hot"))
                if excuse:
                    waived.append({**item, "why": excuse.group(1).strip()})
                else:
                    bad.append(item)
    return bad, waived
