"""领取时记下工作区的样子，交付时算出这项任务实际改了哪些文件。同时只做一项，所以这段时间的改动都算它的。"""
import fnmatch, subprocess
from .store import ROOT, Stop

EMPTY = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"     # git 的空目录树，仓库还没有提交时用


def git(*args, ok=False):
    try:
        r = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, timeout=180)
    except FileNotFoundError:
        return None
    if r.returncode and not ok:
        raise Stop("git 出错：" + r.stderr.decode("utf-8", "replace").strip()[:300])
    return None if r.returncode else r.stdout.decode("utf-8", "surrogateescape")


def stamp(path):
    try:
        s = (ROOT / path).stat()
        return [s.st_mtime_ns, s.st_size]
    except OSError:
        return None


def snapshot():
    prefix = git("rev-parse", "--show-prefix", ok=True)
    if prefix is None:
        return None
    prefix = prefix.strip()
    head = (git("rev-parse", "-q", "--verify", "HEAD", ok=True) or "").strip()
    parts, dirty = git("status", "--porcelain=v1", "-z", "-uall", "--", ".").split("\0"), {}
    while parts:
        item = parts.pop(0)
        if not item:
            continue
        names = [item[3:]]
        if item[0] in "RC":
            names.append(parts.pop(0))
        for name in names:
            path = inside(name, prefix)
            if path:
                dirty[path] = stamp(path)
    return {"head": head, "dirty": dirty}


def inside(name, prefix):
    if not name.startswith(prefix):
        return None
    name = name[len(prefix):]
    return None if name.startswith(".desk/") else name


def since(base):
    """base 是领取时的 snapshot()。返回之后真正变过的文件，不在 git 里时返回 None。"""
    now = snapshot()
    if not base or now is None:
        return None
    before, after = base["dirty"], now["dirty"]
    names = set(before) | set(after)
    if base["head"] != now["head"]:
        prefix = git("rev-parse", "--show-prefix").strip()
        old = base["head"] or EMPTY
        listed = git("diff", "--name-only", "--no-renames", "-z", old, now["head"], "--", ".").split("\0")
        names |= {p for p in (inside(n, prefix) for n in listed if n) if p}
    out = []
    for name in sorted(names):
        if name in before:
            if before[name] == stamp(name):
                continue        # 领取前就是这样，只是中途被提交或原样留着
        out.append(name)
    return out


def match(path, patterns):
    path = path.replace("\\", "/")
    for p in patterns:
        p = p.replace("\\", "/").removeprefix("./").rstrip("/")
        if p in ("", ".") or path == p or path.startswith(p + "/"):
            return True
        if any(c in p for c in "*?[") and (fnmatch.fnmatchcase(path, p) or fnmatch.fnmatchcase(path, p.replace("**/", ""))):
            return True
    return False


def tracked():
    out = git("ls-files", "-z", "-co", "--exclude-standard", ok=True)
    if out is not None:
        return sorted({p for p in out.split("\0") if p and not p.startswith(".desk/") and (ROOT / p).is_file()})
    skip = {".git", ".desk", "node_modules", "target", "Intermediate", "Saved", "Binaries", "DerivedDataCache"}
    out = []
    for path in ROOT.rglob("*"):
        parts = path.relative_to(ROOT).parts
        if path.is_file() and not skip.intersection(parts):
            out.append("/".join(parts))
    return sorted(out)
