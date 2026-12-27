package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
)

const maxPaletteCSSBytes = 64 << 10

// This is the format's vocabulary as well as its stable export order. An
// arbitrary key from an imported workspace can never become part of CSS.
var paletteCSSKeys = []string{
	"paper", "page", "hover", "inset",
	"ink", "title", "body", "muted", "dim",
	"border", "edge", "accent", "strong", "today",
	"iris", "blue", "orange", "mint", "rose", "sky", "gray", "purple",
}

type paletteDeclaration struct {
	line    int
	literal col
	ref     string
	refLine int
}

type paletteReader struct {
	text         string
	pos, line    int
	declarations map[string]paletteDeclaration
	order        []string
}

func paletteError(line int, format string, args ...any) error {
	return fmt.Errorf("第 %d 行，%s", line, fmt.Sprintf(format, args...))
}

// compileThemeCSS accepts a single declaration block. The source is never
// installed in a browser or passed to a system CSS engine, even for preview.
// Parse the entire source before resolving any aliases or changing colors.
func compileThemeCSS(source string, base map[string]col) (map[string]col, error) {
	if len(source) > maxPaletteCSSBytes {
		return nil, paletteError(1, "主题文件超过 64 KiB，请只保留颜色设置")
	}
	text := strings.TrimPrefix(source, "\uFEFF")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n").Replace(text)
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		for i, line := range strings.Split(text, "\n") {
			if !utf8.ValidString(line) || strings.IndexByte(line, 0) >= 0 {
				return nil, paletteError(i+1, "请使用不含空字符的 UTF-8 文本")
			}
		}
	}
	r := paletteReader{text: text, line: 1, declarations: make(map[string]paletteDeclaration)}
	if err := r.read(); err != nil {
		return nil, err
	}
	return r.resolve(base)
}

// Only constant names and numeric channel bytes enter the exported text.
// References are flattened, making an exported palette independent of the
// particular light or dark defaults on the device reading it later.
func renderThemeCSS(p map[string]col) string {
	var out strings.Builder
	out.WriteString(":root {\n")
	for _, key := range paletteCSSKeys {
		if c, ok := p[key]; ok && c.A == 255 {
			fmt.Fprintf(&out, "  --%s: #%02x%02x%02x;\n", key, c.R, c.G, c.B)
		}
	}
	out.WriteString("}\n")
	return out.String()
}

func (r *paletteReader) peek() byte {
	if r.pos >= len(r.text) {
		return 0
	}
	return r.text[r.pos]
}
func (r *paletteReader) take(c byte) bool {
	if r.peek() != c {
		return false
	}
	r.pos++
	return true
}
func (r *paletteReader) fail(format string, args ...any) error {
	return paletteError(r.line, format, args...)
}

// Comments separate tokens. In particular "--pa/**/per" and "u/**/rl"
// must never be rewritten into identifiers by a comment-stripping pass.
func (r *paletteReader) space() error {
	for {
		switch r.peek() {
		case ' ', '\t':
			r.pos++
		case '\n':
			r.line++
			r.pos++
		case '/':
			if !strings.HasPrefix(r.text[r.pos:], "/*") {
				return nil
			}
			rest := r.text[r.pos+2:]
			end := strings.Index(rest, "*/")
			if end < 0 {
				return r.fail("注释缺少结尾 */")
			}
			r.line += strings.Count(rest[:end], "\n")
			r.pos += end + 4
		case '@':
			return r.fail("不支持 @ 规则或外部资源，只可使用 :root")
		case '\\':
			return r.fail("不支持转义字符，请直接填写变量和颜色")
		default:
			return nil
		}
	}
}
func (r *paletteReader) word() string {
	start := r.pos
	for {
		c := r.peek()
		if c != '-' && c != '_' && !paletteDigit(c) && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') {
			break
		}
		r.pos++
	}
	return r.text[start:r.pos]
}
func (r *paletteReader) variable() (string, error) {
	if !r.take('-') || !r.take('-') {
		return "", r.fail("只可填写以 -- 开头的主题变量")
	}
	key := r.word()
	if key == "" {
		return "", r.fail("缺少变量名")
	}
	if !slices.Contains(paletteCSSKeys, key) {
		if len(key) > 52 {
			return "", r.fail("无法识别主题变量，名称过长")
		}
		return "", r.fail("未知主题变量 --%s", key)
	}
	return key, nil
}
func (r *paletteReader) read() error {
	if err := r.space(); err != nil {
		return err
	}
	if r.peek() == 0 {
		return nil
	}
	if !r.take(':') || r.word() != "root" {
		return r.fail("主题须以 :root 开头")
	}
	if err := r.space(); err != nil {
		return err
	}
	if !r.take('{') {
		return r.fail(":root 后需要左花括号 {")
	}
	for {
		if err := r.space(); err != nil {
			return err
		}
		if r.take('}') {
			break
		}
		if r.peek() == 0 {
			return r.fail("主题缺少右花括号 }")
		}
		if r.take(';') {
			continue
		}
		line := r.line
		key, err := r.variable()
		if err != nil {
			return err
		}
		if prior, exists := r.declarations[key]; exists {
			return r.fail("--%s 重复定义，首次出现在第 %d 行", key, prior.line)
		}
		if err = r.space(); err != nil {
			return err
		}
		if !r.take(':') {
			return r.fail("--%s 后需要冒号 :", key)
		}
		if err = r.space(); err != nil {
			return err
		}
		decl := paletteDeclaration{line: line}
		if err = r.value(&decl); err != nil {
			return err
		}
		r.declarations[key] = decl
		r.order = append(r.order, key)
		if err = r.space(); err != nil {
			return err
		}
		if r.take('}') {
			break
		}
		if r.peek() == 0 {
			return r.fail("主题缺少右花括号 }")
		}
		if !r.take(';') {
			return r.fail("--%s 的颜色后只允许分号或右花括号", key)
		}
	}
	if err := r.space(); err != nil {
		return err
	}
	if r.peek() != 0 {
		return r.fail("只允许一个 :root 区块，请删除其他选择器或代码")
	}
	return nil
}
func (r *paletteReader) value(d *paletteDeclaration) error {
	if r.take('#') {
		raw := r.word()
		if len(raw) == 4 || len(raw) == 8 {
			return r.fail("不支持透明通道，请使用 #RGB 或 #RRGGBB")
		}
		if len(raw) != 3 && len(raw) != 6 {
			return r.fail("十六进制颜色须为 #RGB 或 #RRGGBB")
		}
		color, err := s.ParseHex("#" + raw)
		if err != nil {
			return r.fail("十六进制颜色只可使用 0–9 和 A–F")
		}
		d.literal = color
		return nil
	}
	fn := strings.ToLower(r.word())
	switch fn {
	case "url", "image", "image-set", "src":
		return r.fail("主题不能引用 URL、文件或外部资源")
	case "transparent", "rgba", "hsla":
		return r.fail("不支持透明色或透明通道")
	case "var", "rgb", "hsl":
	default:
		return r.fail("请填写 #RGB、#RRGGBB、rgb()、hsl() 或 var()")
	}
	if !r.take('(') {
		return r.fail("%s 后需要紧接左括号 (", fn)
	}
	if err := r.space(); err != nil {
		return err
	}
	if fn == "var" {
		d.refLine = r.line
		name, err := r.variable()
		if err != nil {
			return err
		}
		d.ref = name
		if err = r.space(); err != nil {
			return err
		}
		if !r.take(')') {
			return r.fail("var() 只接受一个主题变量，不支持回退值")
		}
		return nil
	}
	c, err := r.colorFunction(fn)
	if err != nil {
		return err
	}
	d.literal = c
	return nil
}

func (r *paletteReader) resolve(base map[string]col) (map[string]col, error) {
	output := make(map[string]col, len(base)+len(r.declarations))
	maps.Copy(output, base)
	// A reference to a declared name always sees its final value, even if
	// base already contains that name. Only an omitted declaration inherits.
	resolved := make(map[string]bool)
	var path []string
	var visit func(string, int) (col, error)
	visit = func(name string, line int) (col, error) {
		if resolved[name] {
			return output[name], nil
		}
		if i := slices.Index(path, name); i >= 0 {
			loop := append(slices.Clone(path[i:]), name)
			return col{}, paletteError(line, "变量循环引用，--%s", strings.Join(loop, " → --"))
		}
		d, declared := r.declarations[name]
		c, have := output[name]
		if declared {
			c = d.literal
			if d.ref != "" {
				path = append(path, name)
				v, err := visit(d.ref, d.refLine)
				if err != nil {
					return col{}, err
				}
				path = path[:len(path)-1]
				c = v
			}
		} else if !have {
			return col{}, paletteError(line, "当前配色缺少 --%s，请先定义它", name)
		}
		if c.A != 255 {
			return col{}, paletteError(line, "--%s 必须是不透明的颜色", name)
		}
		output[name] = c
		resolved[name] = true
		return c, nil
	}
	for _, key := range r.order {
		if _, err := visit(key, r.declarations[key].line); err != nil {
			return nil, err
		}
	}
	return output, nil
}
