"""接入与剥离。只在 AGENTS.md（和已有的 CLAUDE.md）里加一小段，剥离时原文一字不差地恢复。"""
from .store import CONFIG, ROOT, Stop, config, save_config

BEGIN = "<!-- desk:begin 由 .desk 写入，运行 python .desk/desk.py detach 可移除 -->"
END = "<!-- desk:end -->"
BLOCK = f"""{BEGIN}
## 任务管理

本项目的任务由 `.desk` 管理。开工前先读 [.desk/START.md](.desk/START.md) 并照做：先领任务再改文件，做完交付等验收，要拍板的事问负责人。技术规范以本文件其他内容为准，`.desk` 只管任务怎么流转。
{END}
"""


def targets():
    """AGENTS.md 必写。CLAUDE.md 只在已经存在、又没有引用 AGENTS.md 时才写。"""
    out = ["AGENTS.md"]
    claude = ROOT / "CLAUDE.md"
    if claude.exists() and b"AGENTS.md" not in claude.read_bytes():
        out.append("CLAUDE.md")
    return out


def attach():
    done = dict(config().get("attached", {}))
    for name in targets():
        path = ROOT / name
        old = path.read_bytes() if path.exists() else None
        if old is not None and BEGIN.encode() in old:
            if name not in done:
                raise Stop(f"{name} 里已有引用，但没有记录。先手工删掉 desk:begin 到 desk:end 这一段")
            continue
        nl = b"\r\n" if old and b"\r\n" in old else b"\n"
        gap = b"" if not old else nl if old.endswith(nl) else nl * 2
        path.write_bytes((old or b"") + gap + BLOCK.encode().replace(b"\n", nl))
        done[name] = {"created": old is None, "gap": gap.decode()}
        save_config(attached=done)      # 每写一个就记一个，中途断了也能剥离
    return list(done)


def detach():
    done, out = dict(config().get("attached", {})), []
    for name, info in list(done.items()):
        path = ROOT / name
        if path.exists():
            data = path.read_bytes()
            a, b = data.find(BEGIN.encode()), data.find(END.encode())
            if a >= 0 and b > a:
                b += len(END)
                b += 2 if data[b:b + 2] == b"\r\n" else 1 if data[b:b + 1] == b"\n" else 0
                gap = info["gap"].encode()
                if gap and data[:a].endswith(gap):
                    a -= len(gap)
                rest = data[:a] + data[b:]
                if info["created"] and not rest.strip():
                    path.unlink()
                    out.append(f"{name}：接入时新建的，已删除")
                else:
                    path.write_bytes(rest)
                    out.append(f"{name}：引用已移除，其余内容没动")
            else:
                out.append(f"{name}：没有找到引用，没有改动")
        done.pop(name)
        save_config(attached=done)
    return out
