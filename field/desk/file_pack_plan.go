package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
	"go.yaml.in/yaml/v3"
)

type filePackChange struct {
	key             entityFileKey
	title, file     string
	local, incoming string
	conflict        bool
	choice          mergeDecision
}
type filePackPlan struct {
	initial            string
	omitted, unchanged int
	changes            []filePackChange
	prepared           *Field
}

// Compare the incoming bytes against their original digest before looking
// at the local text. A stale, unedited file must never revert a later edit.
func planFilePack(f *Field, p *filePackContents) (*filePackPlan, error) {
	plan := &filePackPlan{initial: syncFingerprint(f)}
	source := newFilePackSource(f)
	available := map[entityFileKey]bool{}
	for _, k := range entityFileKeys(&source.view) {
		available[k] = true
	}
	for _, item := range p.index.Documents {
		incoming, ok := p.files[item.File]
		if !ok {
			plan.omitted++
			continue
		}
		k := item.key()
		if !available[k] {
			return nil, fmt.Errorf("%s 对应的对象已不在工作区，不能通过文稿包新建或恢复", item.File)
		}
		identity, err := workspaceFileIdentity(incoming)
		if err != nil {
			return nil, fmt.Errorf("%s，%w", item.File, err)
		}
		if identity != k {
			return nil, fmt.Errorf("%s 的 kind 或 id 与清单不符", item.File)
		}
		if filePackDigest(incoming) == item.Base {
			plan.unchanged++
			continue
		}
		local, err := source.text(k)
		if err != nil {
			return nil, fmt.Errorf("%s，%w", item.File, err)
		}
		if local == incoming {
			plan.unchanged++
			continue
		}
		change := filePackChange{key: k, title: fileTitle(&source.view, k), file: item.File, local: local, incoming: incoming, choice: takeRemote}
		if filePackDigest(local) != item.Base {
			change.conflict = true
			change.choice = undecided
		}
		plan.changes = append(plan.changes, change)
	}
	if len(plan.changes) == 0 {
		return plan, nil
	}
	// Show each conflict first. Never let a pending choice default to remote.
	slices.SortStableFunc(plan.changes, func(a, b filePackChange) int {
		if a.conflict == b.conflict {
			return 0
		}
		if a.conflict {
			return -1
		}
		return 1
	})
	// Preflight the whole package, including conflicting files. The validated
	// draft is consumed at confirmation unless some files were deselected.
	draft, err := plan.stage(f, true)
	if err != nil {
		return nil, err
	}
	plan.prepared = &draft
	return plan, nil
}

func (p *filePackPlan) counts() (apply, pending int) {
	for _, c := range p.changes {
		switch c.choice {
		case takeRemote:
			apply++
		case undecided:
			pending++
		}
	}
	return
}

func (p *filePackPlan) result(f *Field) (Field, error) {
	if p.initial != syncFingerprint(f) {
		return Field{}, errors.New("工作区已变化，请重新拖入文件包后再对照")
	}
	count, pending := p.counts()
	if pending > 0 {
		return Field{}, fmt.Errorf("还有 %d 份冲突需要选择", pending)
	}
	if count == 0 {
		return Field{}, errors.New("没有选择要采用的文件")
	}
	// A failed persistence attempt can consume transient schedule markers.
	// Never reuse a draft that has reached the publication layer.
	prepared := p.prepared
	p.prepared = nil
	if count == len(p.changes) && prepared != nil {
		return *prepared, nil
	}
	return p.stage(f, false)
}

func (p *filePackPlan) stage(f *Field, all bool) (Field, error) {
	next := f.clone()
	// A named template can first take the default from the base. The
	// reverse order would reject a simultaneous "default: false" on it.
	templateState := map[entityFileKey]string{}
	for _, last := range []bool{false, true} {
		for i := range p.changes {
			c := &p.changes[i]
			base := c.key.Kind == "template" && !strings.Contains(c.key.ID, "/")
			if base != last || !all && c.choice != takeRemote {
				continue
			}
			if err := c.apply(&next); err != nil {
				return Field{}, fmt.Errorf("%s，%w", c.file, err)
			}
			if c.key.Kind == "template" {
				text, err := canonicalFile(&next, c.key)
				if err != nil {
					return Field{}, err
				}
				templateState[c.key] = filePackDigest(text)
			}
		}
	}
	// Some shared settings describe more than one file (e.g. the default
	// template). Do not let an adopted sibling override an explicit "keep".
	for _, c := range p.changes {
		if prior, ok := templateState[c.key]; ok {
			text, err := canonicalFile(&next, c.key)
			if err != nil {
				return Field{}, err
			}
			if filePackDigest(text) != prior {
				return Field{}, fmt.Errorf("「%s」与同类模板的默认设置冲突，请只指定一份默认模板", c.title)
			}
		}
		if !all && c.choice == takeLocal {
			text, err := workspaceFileText(&next, c.key)
			if err != nil {
				return Field{}, err
			}
			if text != c.local {
				return Field{}, fmt.Errorf("其他文件同时改动了「%s」，请调整取舍后重试", c.title)
			}
		}
	}
	if err := next.validateTemplates(); err != nil {
		return Field{}, err
	}
	if err := next.validateWeekPlans(); err != nil {
		return Field{}, err
	}
	if err := next.validateSchedules(); err != nil {
		return Field{}, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Field{}, err
	}
	if len(raw) > calfeed.Limit {
		return Field{}, errors.New("合并后的工作区超过 15 MiB，请减少采用的文稿")
	}
	return next, nil
}

func (c *filePackChange) apply(next *Field) error {
	if coreFile(c.key) {
		d, err := parseEntityFile(c.incoming, &c.key)
		if err != nil {
			return err
		}
		if err := d.applyTo(next); err != nil {
			return err
		}
	} else {
		head, body, err := fileParts(c.incoming)
		if err != nil {
			return err
		}
		if err := safeFront(head); err != nil {
			return err
		}
		dec := yaml.NewDecoder(strings.NewReader(head))
		var node yaml.Node
		if err := dec.Decode(&node); err != nil {
			return yamlFileProblem(err)
		}
		if dec.Decode(&node) != io.EOF {
			return errors.New("只允许一组 YAML 文件头")
		}
		switch c.key.Kind {
		case "theme", "template", "journal-template", "plan":
		default:
			if strings.TrimSpace(body) != "" {
				return &fileProblem{strings.Count(head, "\n") + 3, "这份文件只接受 YAML，请保留正文为空"}
			}
		}
		// Preserve implicit defaults when the user only annotated YAML.
		// Applying an otherwise identical file can create a new explicit
		// template or calendar and lock in what was a derived value.
		existing, err := canonicalFile(next, c.key)
		if err != nil {
			return err
		}
		previous, oldBody, err := fileParts(existing)
		if err != nil {
			return err
		}
		var original yaml.Node
		if body == oldBody && yaml.Unmarshal([]byte(previous), &original) == nil && filePackSameYAML(&node, &original) {
			return rememberFileHeader(next, c.key, c.incoming)
		}
		if err := applyFileConfig(next, c.key, head, body); err != nil {
			return err
		}
	}
	return rememberFileHeader(next, c.key, c.incoming)
}

func filePackSameYAML(a, b *yaml.Node) bool {
	if a.Kind != b.Kind || a.Tag != b.Tag || a.Value != b.Value || len(a.Content) != len(b.Content) {
		return false
	}
	for i, child := range a.Content {
		if !filePackSameYAML(child, b.Content[i]) {
			return false
		}
	}
	return true
}
