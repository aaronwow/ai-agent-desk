package task

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"gandi.icu/agent-desk/utility/apperror"
)

const kindFile = "file"

var kindPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,30}$`)

// resource 是一个被占用的对象。file 类的 key 统一为小写并以 / 结尾，便于判断父子目录。
type resource struct {
	kind string
	key  string
}

func (r resource) String() string {
	return r.kind + ":" + strings.TrimSuffix(r.key, "/")
}

// lockRules 来自 project 设置。
type lockRules struct {
	// SharedPaths 是人人要改的文件，可以并领，规则按顺序匹配，! 开头表示排除，后写的优先。
	SharedPaths []string `json:"shared_paths"`
	// WidePaths 是不能随手占用的大目录，需要写成 !路径 明确表示。
	WidePaths []string `json:"wide_paths"`
}

func normalizePath(value string) (string, error) {
	value = strings.ReplaceAll(norm.NFC.String(value), `\`, "/")
	parts := strings.Split(strings.TrimSuffix(value, "/"), "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.Contains(part, ":") ||
			strings.TrimLeft(part, " ") != part || strings.TrimRight(part, ". ") != part {
			return "", apperror.InvalidInput("路径 %s 无效，请用相对仓库根目录的路径", value)
		}
	}
	return cases.Fold().String(strings.Join(parts, "/")), nil
}

// parseResource 接受 类型:键，省略类型时按文件处理。
func (rules lockRules) parseResource(raw string) (resource, error) {
	value := strings.TrimSpace(raw)
	deliberate := strings.HasPrefix(value, "!")
	value = strings.TrimPrefix(value, "!")
	kind, key, typed := strings.Cut(value, ":")
	if !typed {
		kind, key = kindFile, value
	}
	key = strings.TrimSpace(key)
	if strings.HasPrefix(key, "!") {
		deliberate, key = true, strings.TrimPrefix(key, "!")
	}
	if !kindPattern.MatchString(kind) || key == "" || len(key) > 400 {
		return resource{}, apperror.InvalidInput("资源 %s 无效，请写成 类型:键，例如 file:src/a.go 或 theme:staging", raw)
	}
	if kind != kindFile {
		return resource{kind: kind, key: norm.NFC.String(key)}, nil
	}
	normalized, err := normalizePath(key)
	if err != nil {
		return resource{}, err
	}
	if !deliberate && rules.isWide(key, normalized) {
		return resource{}, apperror.InvalidInput("范围过大 %s，请列出实际要改的文件。确需占整个目录时写成 !%s", key, key)
	}
	return resource{kind: kindFile, key: normalized + "/"}, nil
}

// isWide 拦下误占整个目录：写明是目录的、没有扩展名的顶层名称，以及 project 列出的大目录。
func (rules lockRules) isWide(raw, normalized string) bool {
	if strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, `\`) {
		return true
	}
	if !strings.ContainsAny(normalized, "/.") {
		return true
	}
	return slices.ContainsFunc(rules.WidePaths, func(wide string) bool {
		value, err := normalizePath(wide)
		return err == nil && value == normalized
	})
}

func (rules lockRules) parse(raw []string) ([]resource, error) {
	var out []resource
	for _, value := range raw {
		if strings.TrimSpace(value) == "" {
			continue
		}
		item, err := rules.parseResource(value)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	if len(out) > 200 {
		return nil, apperror.InvalidInput("一次最多占用 200 项资源")
	}
	return out, nil
}

func (rules lockRules) isShared(r resource) bool {
	if r.kind != kindFile {
		return false
	}
	shared, target := false, strings.TrimSuffix(r.key, "/")
	for _, pattern := range rules.SharedPaths {
		exclude := strings.HasPrefix(pattern, "!")
		pattern = cases.Fold().String(strings.TrimPrefix(pattern, "!"))
		if matchPath(strings.Split(pattern, "/"), strings.Split(target, "/")) {
			shared = !exclude
		}
	}
	return shared
}

// matchPath 支持 *、? 和跨目录的 **。
func matchPath(pattern, target []string) bool {
	if len(pattern) == 0 {
		return len(target) == 0
	}
	if pattern[0] == "**" {
		for i := range len(target) + 1 {
			if matchPath(pattern[1:], target[i:]) {
				return true
			}
		}
		return false
	}
	if len(target) == 0 {
		return false
	}
	ok, err := path.Match(pattern[0], target[0])
	return err == nil && ok && matchPath(pattern[1:], target[1:])
}

// conflicts：文件看是否同一路径或父子目录，其他类型看是否完全相同。
// 两者中较深的那个属于共享文件时不算冲突，所以占着目录也不妨碍别人改其中的共享文件。
func (rules lockRules) conflicts(a, b resource) bool {
	if a.kind != b.kind {
		return false
	}
	if a.kind != kindFile {
		return a.key == b.key
	}
	if !strings.HasPrefix(a.key, b.key) && !strings.HasPrefix(b.key, a.key) {
		return false
	}
	deeper := a
	if len(b.key) > len(a.key) {
		deeper = b
	}
	return !rules.isShared(deeper)
}
