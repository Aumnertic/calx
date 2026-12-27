package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The Field has a single query language shared by search, saved expressions,
// chips and the value counts next to suggestions. Keep the parser independent
// of the model so edits can reuse syntax even when the calendar has changed.
type queryFieldSpec struct {
	key, label, aliases string
	single              bool
}

var queryFields = []queryFieldSpec{
	{"type", "类型", "kind 类别", true},
	{"in", "集合", "collection 属于集合", false},
	{"updated", "最近活动", "date 活动时间 更新 时间", true},
	{"status", "状态", "state", true},
	{"tag", "标签", "tags", false},
	{"related", "关联", "related-to link 相关", false},
	{"group", "分组", "area 领域", true},
	{"created", "创建时间", "created-at 创建", true},
	{"due", "截止", "deadline 到期", true},
	{"review", "回看", "revisit 下次回看", true},
	{"part", "属于", "parent belongs-to", false},
	{"contains", "包含", "children", false},
	{"requires", "依赖", "needs depends-on", false},
	{"supports", "支持", "backs", false},
	{"progress", "推进", "advances", false},
	{"inspired", "灵感来自", "from", false},
	{"source", "来源", "by", true},
	{"title", "标题", "name 名称", false},
	{"note", "正文", "body content 内容", false},
	{"has", "含有", "with 有", false},
	{"count", "活动次数", "activities 活动数", true},
	{"sort", "排序", "order", true},
	{"bands", "聚合", "by-group 分栏", true},
}

type queryOption struct{ value, label string }

var queryChoices = map[string][]queryOption{
	"type":   {{"track", "主线"}, {"goal", "目标"}, {"idea", "想法"}, {"activity", "活动"}, {"todo", "待办"}, {"event", "日程"}},
	"status": {{"active", "进行中"}, {"paused", "暂停"}, {"done", "已完成"}, {"review", "待回看"}, {"overdue", "已逾期"}},
	"group":  {{"study", "学习"}, {"oss", "开源"}, {"project", "个人项目"}},
	"has":    {{"note", "正文"}, {"next", "下一步"}, {"link", "关联"}, {"tag", "标签"}, {"activity", "活动"}, {"proposal", "待确认"}, {"due", "截止日"}, {"review", "回看日期"}, {"tray", "暂存"}, {"pin", "置顶"}, {"url", "链接"}},
	"count":  {{">0", "有活动"}, {"=0", "无活动"}, {">=3", "至少三次"}, {">=5", "至少五次"}},
	"sort":   {{"relevance", "相关性"}, {"updated", "最近活动"}, {"created", "最近创建"}, {"title", "标题顺序"}, {"due", "截止在前"}, {"oldest", "最久未动"}, {"count", "活动最多"}},
	"bands":  {{"type", "按类型"}, {"group", "按分组"}, {"date", "按日期"}, {"status", "按状态"}, {"source", "按来源"}, {"none", "合并显示"}},
}
var queryDateOptions = []queryOption{
	{"today", "今天"}, {"yesterday", "昨天"}, {"this-week", "本周"}, {"last-week", "上周"}, {"7d", "近七天"}, {"this-month", "本月"}, {"last-month", "上月"}, {"30d", "近三十天"}, {"this-year", "今年"}, {"last-year", "去年"}, {"next-week", "下周"}, {"tomorrow", "明天"}, {"selected", "所选周"},
}
var querySpecByAlias = func() map[string]queryFieldSpec {
	all := make(map[string]queryFieldSpec, len(queryFields)*3)
	for _, field := range queryFields {
		for _, k := range strings.Fields(field.key + " " + field.label + " " + field.aliases) {
			all[k] = field
		}
	}
	return all
}()

func queryNorm(s string) string { return strings.ToLower(norm.NFKC.String(s)) }
func queryDateKey(k string) bool {
	switch k {
	case "updated", "due", "created", "review":
		return true
	}
	return false
}
func queryReference(k string) bool {
	switch k {
	case "related", "part", "contains", "requires", "supports", "progress", "inspired":
		return true
	}
	return false
}
func queryDisplayValue(key, val string) string {
	for _, item := range queryOptions(key) {
		if item.value == val {
			return item.label
		}
	}
	return val
}
func queryOptions(key string) []queryOption {
	if queryDateKey(key) {
		return queryDateOptions
	}
	return queryChoices[key]
}
func queryCanonicalValue(key, val string) string {
	val = queryNorm(strings.TrimSpace(val))
	for _, choice := range queryOptions(key) {
		if val == choice.value || val == choice.label {
			return choice.value
		}
	}
	return val
}
func queryQuote(s string) string {
	if s != "" && !strings.ContainsAny(s, "（）()|\"“”\\") && strings.IndexFunc(s, unicode.IsSpace) < 0 {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// A token records source offsets in bytes. Suggestions replace only the token
// being edited. Unicode input and quoted phrases survive round-tripping.
type queryToken struct {
	value            string
	first, last      int
	symbol           rune
	unclosed, quoted bool
}

func queryTokens(s string) []queryToken {
	var tokens []queryToken
	var word strings.Builder
	t := queryToken{}
	started := false
	var quote rune
	escaped := false
	finish := func(pos int) {
		if !started {
			return
		}
		t.value = word.String()
		t.last = pos
		t.unclosed = quote != 0
		if !t.quoted {
			switch strings.ToLower(t.value) {
			case "or", "或":
				t.symbol = '|'
			case "and", "且":
				t.symbol = '&'
			case "not", "非":
				t.symbol = '-'
			}
		}
		tokens = append(tokens, t)
		t = queryToken{}
		started = false
		word.Reset()
	}
	for i, ch := range s {
		if escaped {
			word.WriteRune(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			if !started {
				t.first = i
				started = true
			}
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			} else {
				word.WriteRune(ch)
			}
			continue
		}
		if unicode.IsSpace(ch) {
			finish(i)
			continue
		}
		var op rune
		switch ch {
		case '（', '(':
			op = '('
		case '）', ')':
			op = ')'
		case '｜', '|':
			op = '|'
		case '-', '!', '！':
			if !started {
				op = '-'
			}
		}
		if op != 0 {
			finish(i)
			tokens = append(tokens, queryToken{symbol: op, first: i, last: i + utf8.RuneLen(ch)})
			continue
		}
		if !started {
			t.first = i
			started = true
		}
		switch ch {
		case '"', '“', '「':
			quote = ch
			if ch == '“' {
				quote = '”'
			}
			if ch == '「' {
				quote = '」'
			}
			if i == t.first {
				t.quoted = true
			}
		default:
			word.WriteRune(ch)
		}
	}
	if escaped {
		word.WriteRune('\\')
	}
	finish(len(s))
	return tokens
}

type queryRule struct {
	key, value string
	negative   bool
}

func (c queryRule) string() string {
	prefix := "$"
	if c.negative {
		prefix = "-$"
	}
	return prefix + c.key + ":" + queryQuote(c.value)
}
func queryIdentifier(text string) (key, value string, hasSep, prefixed bool) {
	if strings.HasPrefix(text, "#") || strings.HasPrefix(text, "＃") {
		_, size := utf8.DecodeRuneInString(text)
		return "tag", text[size:], true, true
	}
	if strings.HasPrefix(text, "$") || strings.HasPrefix(text, "＄") {
		_, size := utf8.DecodeRuneInString(text)
		text = text[size:]
		prefixed = true
	}
	i := strings.IndexAny(text, ":：")
	if i >= 0 {
		_, size := utf8.DecodeRuneInString(text[i:])
		key = text[:i]
		hasSep = true
		value = text[i+size:]
	} else {
		key = text
	}
	key = queryNorm(key)
	if spec, ok := querySpecByAlias[key]; ok {
		key = spec.key
	}
	return
}

type queryNode struct {
	op            rune // '&', '|', '-', 'f' (condition), 't' (term), '*' (no filter)
	rule          queryRule
	term          string
	exact, approx bool
	nodes         []*queryNode
}
type searchSyntax struct {
	root                 *queryNode
	order, band, problem string
	refs                 []string
}
type queryReader struct {
	words  []queryToken
	at     int
	result searchSyntax
}

func (p *queryReader) fail(message string) {
	if p.result.problem == "" {
		p.result.problem = message
	}
}
func (p *queryReader) operator(sym rune) bool {
	if p.at == len(p.words) || p.words[p.at].symbol != sym {
		return false
	}
	p.at++
	return true
}
func (p *queryReader) sequence(depth int) *queryNode {
	if depth > 32 {
		p.fail("括号嵌套太深")
		p.at = len(p.words)
		return &queryNode{op: '*'}
	}
	any := &queryNode{op: '|'}
	for {
		all := &queryNode{op: '&'}
		for p.at < len(p.words) && p.words[p.at].symbol != '|' && p.words[p.at].symbol != ')' {
			if p.operator('&') {
				if len(all.nodes) == 0 || p.at == len(p.words) || p.words[p.at].symbol == '&' || p.words[p.at].symbol == '|' || p.words[p.at].symbol == ')' {
					p.fail("且的两侧需要条件")
				}
				continue
			}
			negative := false
			for p.operator('-') {
				negative = !negative
			}
			if p.at >= len(p.words) {
				p.fail("请补全排除条件")
				break
			}
			var node *queryNode
			if p.operator('(') {
				node = p.sequence(depth + 1)
				if !p.operator(')') {
					p.fail("缺少右括号")
				}
			} else {
				token := p.words[p.at]
				p.at++
				if token.symbol != 0 {
					p.fail("请补全条件")
					break
				}
				node = p.atom(token)
			}
			if negative {
				if node.op == '*' {
					p.fail("排序和聚合不支持排除")
				}
				node = &queryNode{op: '-', nodes: []*queryNode{node}}
			}
			all.nodes = append(all.nodes, node)
		}
		if len(all.nodes) == 0 && len(p.words) > 0 {
			p.fail("缺少检索条件")
		}
		any.nodes = append(any.nodes, all)
		if !p.operator('|') {
			break
		}
	}
	if len(any.nodes) == 1 {
		return any.nodes[0]
	}
	return any
}
func (p *queryReader) atom(t queryToken) *queryNode {
	if t.unclosed {
		p.fail("请补全引号")
	}
	key, val, colon, prefix := queryIdentifier(t.value)
	_, known := querySpecByAlias[key]
	if !t.quoted && (prefix || colon && known) {
		if !known {
			p.fail("未知条件，输入 $ 查看可用字段")
			return &queryNode{op: '*'}
		}
		if !colon || strings.TrimSpace(val) == "" {
			p.fail("请选择" + querySpecByAlias[key].label)
			return &queryNode{op: '*'}
		}
		v := queryCanonicalValue(key, val)
		if err := queryCheckValue(key, v); err != "" {
			p.fail(err)
		}
		switch key {
		case "sort":
			p.result.order = v
			return &queryNode{op: '*'}
		case "bands":
			p.result.band = v
			return &queryNode{op: '*'}
		case "in":
			p.result.refs = append(p.result.refs, v)
		}
		return &queryNode{op: 'f', rule: queryRule{key: key, value: v}}
	}
	word := queryNorm(t.value)
	n := &queryNode{op: 't', term: word}
	if !t.quoted && len(word) > 1 {
		if word[0] == '=' {
			n.exact = true
			n.term = word[1:]
		}
		if word[0] == '~' {
			n.approx = true
			n.term = word[1:]
		}
	}
	if n.term == "" {
		p.fail("请输入关键词")
	}
	return n
}
func parseSearchSyntax(s string) searchSyntax {
	if len(s) > 16384 {
		return searchSyntax{problem: "查询过长"}
	}
	p := queryReader{words: queryTokens(s)}
	if len(p.words) > 256 {
		return searchSyntax{problem: "条件过多"}
	}
	p.result.root = p.sequence(0)
	if p.at != len(p.words) {
		p.fail("多余的右括号")
	}
	return p.result
}

// Cache only parsed expressions, never their matching rows or clock values.
// A collection evaluates the same expression for every potential member.
var queryCache struct {
	sync.Mutex
	slots [48]struct {
		text   string
		syntax searchSyntax
	}
	cursor int
}

func queryParse(s string) searchSyntax {
	if len(s) > 16384 {
		return searchSyntax{problem: "查询过长"}
	}
	queryCache.Lock()
	defer queryCache.Unlock()
	for _, it := range queryCache.slots {
		if it.syntax.root != nil && it.text == s {
			return it.syntax
		}
	}
	parsed := parseSearchSyntax(s)
	i := queryCache.cursor
	queryCache.cursor = (i + 1) % len(queryCache.slots)
	queryCache.slots[i].text = s
	queryCache.slots[i].syntax = parsed
	return parsed
}
func queryCheckValue(key, val string) string {
	switch {
	case queryDateKey(key):
		if _, ok := queryIntervalFor(val, queryCalendarExample, queryCalendarExample); !ok {
			return "日期可用今天、本周、7d 或 2026-12"
		}
	case key == "count":
		if _, ok := queryNumberMatch(val, 0); !ok {
			return "次数可用 >=3、=0 或 1..5"
		}
	case len(queryOptions(key)) > 0:
		if !slices.ContainsFunc(queryOptions(key), func(c queryOption) bool { return val == c.value }) {
			return fmt.Sprintf("无效的%s条件", querySpecByAlias[key].label)
		}
	}
	return ""
}
func queryJoin(parts []queryRule, body string) string {
	words := make([]string, 0, len(parts)+1)
	for _, filter := range parts {
		words = append(words, filter.string())
	}
	if s := strings.TrimSpace(body); s != "" {
		root := queryParse(s).root
		if len(parts) > 0 && root != nil && root.op == '|' {
			s = "(" + s + ")"
		}
		words = append(words, s)
	}
	return strings.Join(words, " ")
}
func queryMerge(conditions []queryRule, rule queryRule) []queryRule {
	spec := querySpecByAlias[rule.key]
	rule.key = spec.key
	rule.value = queryCanonicalValue(rule.key, rule.value)
	for i, c := range conditions {
		if c.key == rule.key && (spec.single || c.value == rule.value) {
			conditions[i] = rule
			return conditions
		}
	}
	return append(conditions, rule)
}

// Only standalone conjuncts can be pulled out of the expression as chips.
// Reordering a Boolean branch into the global filters changes its meaning.
func querySeparate(s string) (rules []queryRule, body string) {
	if s == "" || strings.HasPrefix(s, ">") {
		return nil, s
	}
	syntax := queryParse(s)
	if syntax.problem != "" || syntax.root == nil || syntax.root.op == '|' {
		return nil, s
	}
	tokens := queryTokens(s)
	for i := 0; i < len(tokens); {
		first := tokens[i].first
		neg := tokens[i].symbol == '-'
		if neg {
			i++
		}
		if i == len(tokens) || tokens[i].symbol != 0 || tokens[i].quoted {
			return rules, s[first:]
		}
		key, val, colon, _ := queryIdentifier(tokens[i].value)
		_, known := querySpecByAlias[key]
		if !known || !colon || strings.TrimSpace(val) == "" {
			return rules, s[first:]
		}
		if i+1 < len(tokens) && tokens[i+1].symbol == '&' {
			return rules, s[first:]
		}
		rule := queryRule{key: key, value: queryCanonicalValue(key, val), negative: neg}
		// Reopening a typed query must not discard explicit compound tests.
		if slices.ContainsFunc(rules, func(r queryRule) bool { return r.key == rule.key && querySpecByAlias[key].single }) {
			return rules, s[first:]
		}
		rules = append(rules, rule)
		i++
	}
	return rules, ""
}
