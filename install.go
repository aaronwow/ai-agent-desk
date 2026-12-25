package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 安装、升级、接入和剥离。

//go:embed assets
var assets embed.FS

const BEGIN = "<!-- desk:begin 由任务系统写入，运行 desk detach 可移除 -->"
const END = "<!-- desk:end -->"
const block = BEGIN + `
## 任务管理

本项目用 .desk 管理任务。要规划、领取、施工或验收时，先读 [.desk/START.md](.desk/START.md) 并照做。用户提到任务系统、任务看板或 project desk，指的也是它。只是问问题、不改文件时不用管它。技术规范以本文件其他内容为准，.desk 只管任务怎么流转。
` + END + "\n"

func sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// install 装进当前文件夹。已装过就升级：只换系统自己的文件，任务、设置、notes 和 skills 都不动。
func install() string {
	cwd, err := os.Getwd()
	must(err)
	if filepath.Base(cwd) == ".desk" {
		cwd = filepath.Dir(cwd)
	}
	home := filepath.Join(cwd, ".desk")
	if other, _ := locate(); other != "" && filepath.Dir(other) != cwd {
		halt("%s 已经装了任务系统，这里会用同一份，不用再装", filepath.Dir(other))
	}
	old := installed(home)
	if list, _ := os.ReadDir(home); !old && len(list) > 0 {
		halt("这里已有一个 .desk 文件夹，但不是任务系统的。先看看它是什么，移走后再装")
	}
	if same, _ := filepath.EvalSymlinks(cwd); same == filepath.VolumeName(cwd)+string(filepath.Separator) {
		halt("不能装在磁盘根目录，先进项目文件夹")
	}
	for _, x := range []string{"data", "notes", "skills", "prompts"} {
		must(os.MkdirAll(filepath.Join(home, x), 0o755))
	}
	list := filepath.Join(home, "data", "manifest.json")
	before, after, kept := map[string]string{}, map[string]string{}, []string{}
	if data, err := os.ReadFile(list); err == nil {
		must(json.Unmarshal(data, &before))
	}
	backup := filepath.Join(home, "data", "replaced-"+time.Now().Format("20060102-150405"))
	replace := func(name string, fresh []byte) {
		path := filepath.Join(home, filepath.FromSlash(name))
		if now, err := os.ReadFile(path); err == nil && sum(now) != before[name] && !bytes.Equal(now, fresh) { // 项目里改过，先留一份
			to := filepath.Join(backup, filepath.FromSlash(name))
			must(os.MkdirAll(filepath.Dir(to), 0o755))
			must(os.WriteFile(to, now, 0o644))
			kept = append(kept, name)
		}
		if fresh == nil {
			os.Remove(path)
			return
		}
		must(os.WriteFile(path, fresh, 0o644))
		after[name] = sum(fresh)
	}
	must(fs.WalkDir(assets, "assets", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasPrefix(p, "assets/web/") {
			return err
		}
		data, err := assets.ReadFile(p)
		must(err)
		replace(strings.TrimPrefix(p, "assets/"), bytes.ReplaceAll(data, []byte("{desk}"), []byte(".desk/"+exeName())))
		return nil
	}))
	for name := range before {
		if _, ok := after[name]; !ok {
			replace(name, nil)
		}
	}
	must(os.WriteFile(filepath.Join(home, ".gitignore"), []byte("/data/\n/desk\n/desk.exe\n"), 0o644))
	copySelf(home)
	if !exists(filepath.Join(home, "config.json")) {
		readConfig(home).save(home)
	}
	where := attach(home)
	must(os.WriteFile(list, pretty(after), 0o644)) // 放最后，中途断了重装也不会漏备份
	out := []string{map[bool]string{true: "已升级：", false: "已装进："}[old] + cwd, "引用写在：" + strings.Join(where, "、")}
	if len(kept) > 0 {
		out = append(out, "这些文件在项目里改过，旧的放在 "+filepath.ToSlash(backup)+"："+strings.Join(kept, "、")+"。以后项目自己的规则写进 .desk/notes")
	}
	if old {
		out = append(out, "看板开着的话关掉重开，才会用上新版")
	} else {
		out = append(out, "", "接下来：", "1. 有 skill 就把整个文件夹放进 .desk/skills", "2. 在这个项目里开一个 AI 对话，说一句“用任务系统管理这个项目”", "3. 看板：双击 .desk/"+exeName()+"，或运行 .desk/"+exeName()+" serve")
	}
	return strings.Join(out, "\n")
}

// copySelf 把程序自己放进 .desk。旧的可能正在运行，Windows 上不能覆盖但可以改名。
func copySelf(home string) {
	self, err := os.Executable()
	must(err)
	to := filepath.Join(home, exeName())
	a, err := os.Stat(self)
	must(err)
	if b, err := os.Stat(to); err == nil {
		if os.SameFile(a, b) {
			return
		}
		must(os.Rename(to, filepath.Join(home, "data", fmt.Sprintf("old-%d.exe", time.Now().UnixNano()))))
	}
	data, err := os.ReadFile(self)
	must(err)
	must(os.WriteFile(to, data, 0o755))
	stale, _ := filepath.Glob(filepath.Join(home, "data", "old-*.exe"))
	for _, f := range stale {
		os.Remove(f) // 还在运行的删不掉，下次升级再删
	}
}

// attach 在 AGENTS.md（和已有的、没引用 AGENTS.md 的 CLAUDE.md）末尾加一小段。
func attach(home string) []string {
	root, c := filepath.Dir(home), readConfig(home)
	targets := []string{"AGENTS.md"}
	if data, err := os.ReadFile(filepath.Join(root, "CLAUDE.md")); err == nil && !bytes.Contains(data, []byte("AGENTS.md")) {
		targets = append(targets, "CLAUDE.md")
	}
	for _, name := range targets {
		path := filepath.Join(root, name)
		old, err := os.ReadFile(path)
		created := os.IsNotExist(err)
		if !created {
			must(err)
		}
		if bytes.Contains(old, []byte(BEGIN)) {
			if _, ok := c.Attached[name]; !ok {
				halt("%s 里已有引用，但没有记录。先手工删掉 desk:begin 到 desk:end 这一段", name)
			}
			continue
		}
		nl, gap := "\n", ""
		if bytes.Contains(old, []byte("\r\n")) {
			nl = "\r\n"
		}
		if len(old) > 0 {
			gap = nl
			if !bytes.HasSuffix(old, []byte(nl)) {
				gap += nl
			}
		}
		must(os.WriteFile(path, append(old, gap+strings.ReplaceAll(block, "\n", nl)...), 0o644))
		c.Attached[name] = Attached{created, gap}
		c.save(home) // 每写一个就记一个，中途断了也能剥离
	}
	return sortedKeys(c.Attached)
}

// detach 只删标记之间的内容，原文一字不差地恢复。
func detach(home string) (out []string) {
	root, c := filepath.Dir(home), readConfig(home)
	for _, name := range sortedKeys(c.Attached) {
		info, path := c.Attached[name], filepath.Join(root, name)
		data, err := os.ReadFile(path)
		a, b := bytes.Index(data, []byte(BEGIN)), bytes.Index(data, []byte(END))
		if err != nil || a < 0 || b < a {
			out = append(out, name+"：没有找到引用，没有改动")
		} else {
			tail := data[b+len(END):]
			if t, ok := bytes.CutPrefix(tail, []byte("\r\n")); ok {
				tail = t
			} else {
				tail = bytes.TrimPrefix(tail, []byte("\n"))
			}
			rest := append(bytes.TrimSuffix(bytes.Clone(data[:a]), []byte(info.Gap)), tail...)
			if info.Created && len(bytes.TrimSpace(rest)) == 0 {
				must(os.Remove(path))
				out = append(out, name+"：接入时新建的，已删除")
			} else {
				must(os.WriteFile(path, rest, 0o644))
				out = append(out, name+"：引用已移除，其余内容没动")
			}
		}
		delete(c.Attached, name)
		c.save(home)
	}
	return
}
