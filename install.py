#!/usr/bin/env python3
"""把任务系统装进一个项目，或升级已装的。

    python install.py 项目文件夹 --ext game      安装，带游戏开发扩展
    python install.py 项目文件夹                 只装通用部分，或升级已装的全部内容

只写项目里的 .desk 文件夹，并在 AGENTS.md 加一小段引用。任务数据和项目自己的配置不会被覆盖。
"""
import argparse, hashlib, json, shutil, subprocess, sys, time
from pathlib import Path

KIT = Path(__file__).resolve().parent


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def sources(names):
    out = {}
    for base, into in [(KIT / "desk", "")] + [(KIT / "extensions" / n, f"ext/{n}/") for n in names]:
        for p in sorted(base.rglob("*")):
            if p.is_file() and "__pycache__" not in p.parts:
                out[into + p.relative_to(base).as_posix()] = p
    return out


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("project")
    ap.add_argument("--ext", nargs="*", default=[])
    ap.add_argument("--force", action="store_true", help="项目里改过的系统文件也覆盖，旧的先备份")
    a = ap.parse_args()
    root = Path(a.project).resolve()
    if not root.is_dir():
        sys.exit(f"没有这个文件夹：{root}")
    home, listing = root / ".desk", root / ".desk" / "manifest.json"
    if home.exists() and not listing.exists():
        sys.exit(f"{home} 已存在，但不是本系统建的，没有动它")
    old = json.loads(listing.read_text("utf-8")) if listing.exists() else {"ext": [], "files": {}}
    ext = sorted(set(old["ext"]) | set(a.ext))
    unknown = [e for e in ext if not (KIT / "extensions" / e / "extension.json").exists()]
    if unknown:
        sys.exit("没有这个扩展：" + "、".join(unknown))
    new = sources(ext)
    changed = [n for n, h in old["files"].items() if (home / n).exists() and digest(home / n) != h and (n not in new or digest(home / n) != digest(new[n]))]
    if changed and not a.force:
        sys.exit("这些系统文件在项目里改过，没有升级：\n  " + "\n  ".join(changed) + "\n要保留就把改动移到项目自己的文件里，不要了就加 --force，旧文件会备份")
    if changed:
        keep = home / "data" / ("replaced-" + time.strftime("%Y%m%d-%H%M%S"))
        for n in changed:
            (keep / n).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(home / n, keep / n)
        print(f"改过的 {len(changed)} 个文件备份在 {keep}")
    for n, p in new.items():
        (home / n).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(p, home / n)
    for n in set(old["files"]) - set(new):
        (home / n).unlink(missing_ok=True)
    (home / ".gitignore").write_text("data/\n__pycache__/\n", "utf-8")
    listing.write_text(json.dumps({"ext": ext, "files": {n: digest(p) for n, p in new.items()}}, ensure_ascii=False, indent=1), "utf-8")
    subprocess.run([sys.executable, "-B", str(home / "desk.py"), "attach"], check=True)
    print(f"{'升级' if old['files'] else '安装'}完成：{home}，扩展 {'、'.join(ext) or '无'}")
    if old["files"]:
        print("看板正开着的话，关掉重开才会用上新版")
    print("看板：在项目文件夹运行 python .desk/desk.py serve")


if __name__ == "__main__":
    main()
