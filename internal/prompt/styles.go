package prompt

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/Pi3-l22/tactly/internal/domain"
)

//go:embed templates
var templates embed.FS

type builtinStyle struct {
	style   domain.Style
	order   int
	include string
	body    string
}

var (
	stylesOnce sync.Once
	styleList  []builtinStyle
	styleIndex map[string]*builtinStyle
	stylesErr  error
)

func loadStyles() {
	styleIndex = map[string]*builtinStyle{}
	entries, err := fs.ReadDir(templates, "templates/styles")
	if err != nil {
		stylesErr = err
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		data, err := templates.ReadFile("templates/styles/" + entry.Name())
		if err != nil {
			stylesErr = err
			return
		}
		parsed, err := parseStyle(strings.TrimSuffix(entry.Name(), ".md"), string(data))
		if err != nil {
			stylesErr = fmt.Errorf("%s: %w", entry.Name(), err)
			return
		}
		styleList = append(styleList, parsed)
	}
	sort.SliceStable(styleList, func(i, j int) bool { return styleList[i].order < styleList[j].order })
	for i := range styleList {
		styleIndex[styleList[i].style.ID] = &styleList[i]
	}
}

// parseStyle reads a minimal "key: value" front matter block followed by the
// prompt body. A YAML library is intentionally not required.
func parseStyle(id, data string) (builtinStyle, error) {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	if !strings.HasPrefix(data, "---\n") {
		return builtinStyle{}, fmt.Errorf("missing front matter")
	}
	end := strings.Index(data[4:], "\n---")
	if end < 0 {
		return builtinStyle{}, fmt.Errorf("unterminated front matter")
	}
	header, body := data[4:4+end], strings.TrimSpace(data[4+end+4:])
	meta := map[string]string{}
	for _, line := range strings.Split(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok {
			meta[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	order, _ := strconv.Atoi(meta["order"])
	style := domain.Style{
		ID: id, Name: meta["name"], NameEN: meta["name_en"], Summary: meta["summary"], SummaryEN: meta["summary_en"],
		Icon: meta["icon"], Category: domain.StyleCategory(meta["category"]), Policy: domain.StylePolicy(meta["policy"]),
		Builtin: true,
	}
	if style.Name == "" || body == "" {
		return builtinStyle{}, fmt.Errorf("name and body are required")
	}
	if style.Category != domain.StyleStandard && style.Category != domain.StyleFeatured {
		return builtinStyle{}, fmt.Errorf("invalid category %q", style.Category)
	}
	switch style.Policy {
	case domain.PolicyInherit, domain.PolicyAssist, domain.PolicyReplace:
	default:
		return builtinStyle{}, fmt.Errorf("invalid policy %q", style.Policy)
	}
	include := meta["include"]
	if include != "" {
		if _, err := templates.ReadFile(path.Join("templates", include)); err != nil {
			return builtinStyle{}, fmt.Errorf("include %q not found", include)
		}
	}
	return builtinStyle{style: style, order: order, include: include, body: body}, nil
}

// BuiltinStyles returns all built-in styles in display order.
func BuiltinStyles() ([]domain.Style, error) {
	stylesOnce.Do(loadStyles)
	if stylesErr != nil {
		return nil, stylesErr
	}
	result := make([]domain.Style, len(styleList))
	for i, entry := range styleList {
		result[i] = entry.style
	}
	return result, nil
}

// BuiltinStyle looks up a built-in style by id.
func BuiltinStyle(id string) (domain.Style, bool) {
	stylesOnce.Do(loadStyles)
	if entry, ok := styleIndex[id]; ok {
		return entry.style, true
	}
	return domain.Style{}, false
}

// builtinStyleText returns the full prompt text (include + body).
func builtinStyleText(id string) string {
	stylesOnce.Do(loadStyles)
	entry, ok := styleIndex[id]
	if !ok {
		return ""
	}
	parts := make([]string, 0, 2)
	if entry.body != "" {
		parts = append(parts, entry.body)
	}
	if entry.include != "" {
		parts = append(parts, asset(entry.include))
	}
	return strings.Join(parts, "\n\n")
}

// asset reads a template relative to templates/.
func asset(name string) string {
	data, err := templates.ReadFile(path.Join("templates", name))
	if err != nil {
		panic(fmt.Sprintf("prompt template %s missing: %v", name, err))
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}
