package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

func testPackFiles(t *testing.T, f *Field) map[string]string {
	t.Helper()
	raw, err := makeFilePack(f)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, item := range z.File {
		stream, err := item.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(stream)
		stream.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[item.Name] = string(b)
	}
	return files
}
func testPackZip(t *testing.T, files map[string]string, plus func(*zip.Writer)) []byte {
	t.Helper()
	var b bytes.Buffer
	writer := zip.NewWriter(&b)
	for name, src := range files {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, src); err != nil {
			t.Fatal(err)
		}
	}
	if plus != nil {
		plus(writer)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func testPackPlan(t *testing.T, f *Field, files map[string]string) (*filePackPlan, error) {
	t.Helper()
	raw := testPackZip(t, files, nil)
	pack, ours, err := readFilePack(bytes.NewReader(raw), int64(len(raw)))
	if !ours {
		t.Fatal("not identified as workspace pack")
	}
	if err != nil {
		return nil, err
	}
	return planFilePack(f, pack)
}
func TestFilePackAllObjects(t *testing.T) {
	for _, f := range []Field{empty(), demo(now), personal()} {
		before := syncFingerprint(f)
		files := testPackFiles(t, &f)
		keys := entityFileKeys(&f)
		if len(files) != len(keys)+1 || files[portableIndex] != "" {
			t.Fatalf("files=%d keys=%d", len(files), len(keys))
		}
		for _, key := range keys {
			text, err := workspaceFileText(&f, key)
			if err != nil || files[filePackPath(key)] != text {
				t.Fatalf("key %v: %v", key, err)
			}
		}
		plan, err := testPackPlan(t, &f, files)
		if err != nil || len(plan.changes) != 0 || plan.unchanged != len(keys) || plan.prepared != nil || syncFingerprint(f) != before {
			t.Fatalf("reimport %+v err %v", plan, err)
		}
	}
}
func TestFilePackThreeWay(t *testing.T) {
	f := personal()
	key := entityFileKey{"track", "mini"}
	files := testPackFiles(t, &f)
	// Neither an omitted file nor an unmodified, stale one reverts the local state.
	delete(files, filePackPath(entityFileKey{"goal", "restart"}))
	f.entry("os").Note = "本地改动\n"
	f.entry(key.ID).Title = "改过的名称"
	files[filePackPath(key)] += "从包里改动\n"
	j := entityFileKey{"journal", "week/2026-12-28"}
	files[filePackPath(j)] += "新回顾\r\n"
	settings := entityFileKey{"settings", "workspace"}
	files[filePackPath(settings)] = strings.Replace(files[filePackPath(settings)], "compact: false", "compact: true", 1)
	files[filePackPath(j)] = strings.Replace(files[filePackPath(j)], "kind: journal", "# 计划\nkind: journal", 1)
	before := syncFingerprint(f)
	plan, err := testPackPlan(t, &f, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.changes) != 3 || !plan.changes[0].conflict || plan.changes[0].key != key || plan.omitted != 1 {
		t.Fatalf("unexpected plan %+v", plan)
	}
	if _, err = plan.result(&f); err == nil {
		t.Fatal("unresolved conflict applied")
	}
	plan.changes[0].choice = takeLocal
	next, err := plan.result(&f)
	if err != nil {
		t.Fatal(err)
	}
	if *next.entry(key.ID) != *f.entry(key.ID) || next.entry("os").Note != "本地改动\n" || next.entry("restart") == nil || next.Board.Periods[j.ID].Reflection != "新回顾\r\n" || !next.Settings.Compact || syncFingerprint(f) != before {
		t.Fatal("wrong selection or source changed")
	}
	if got, err := workspaceFileText(&next, j); err != nil || got != files[filePackPath(j)] {
		t.Fatalf("comment loss %v %q", err, got)
	}
	plan.changes[0].choice = takeRemote
	next, err = plan.result(&f)
	if err != nil || next.entry(key.ID).Title == f.entry(key.ID).Title || !strings.HasSuffix(next.entry(key.ID).Note, "从包里改动\n") {
		t.Fatalf("remote selection: %v", err)
	}
	repeated, err := testPackPlan(t, &next, files)
	if err != nil || len(repeated.changes) != 0 {
		t.Fatalf("same file applied twice: %+v %v", repeated, err)
	}
	f.entry("os").Title = "又有变化"
	if _, err = plan.result(&f); err == nil {
		t.Fatal("stale plan applied")
	}
}

func TestFilePackBadDocuments(t *testing.T) {
	f := personal()
	files := testPackFiles(t, &f)
	first := filePackPath(entityFileKey{"track", "mini"})
	files[first] += "已编辑"
	bad := filePackPath(entityFileKey{"track", "os"})
	original := files[bad]
	for _, src := range []string{
		"not markdown", strings.Replace(original, "id: os", "id: mini", 1), strings.Replace(original, "kind: track", "kind: goal", 1),
		strings.Replace(original, "kind: track", "kind: track\nstatus: unknown", 1), strings.Replace(original, "kind: track", "kind: track\nlinks: [{to: missing, rel: part}]", 1),
	} {
		files[bad] = src
		before := syncFingerprint(f)
		if plan, err := testPackPlan(t, &f, files); err == nil || plan != nil || syncFingerprint(f) != before {
			t.Fatalf("partial or invalid import %q err %v", src, err)
		}
	}
	files[bad] = original
	f.Bin = map[string]string{"os": "2026-12-28"}
	if _, err := testPackPlan(t, &f, files); err == nil {
		t.Fatal("reimported missing record")
	}
	delete(files, bad)
	theme := filePackPath(entityFileKey{"theme", "dark"})
	files[theme] += ":root { --ink: url(https://bad.example); }"
	if _, err := testPackPlan(t, &f, files); err == nil {
		t.Fatal("invalid theme accepted")
	}
}

func TestFilePackArchiveGuards(t *testing.T) {
	f := personal()
	files := testPackFiles(t, &f)
	bad := func(raw []byte) {
		t.Helper()
		if pack, ours, err := readFilePack(bytes.NewReader(raw), int64(len(raw))); !ours || err == nil || pack != nil {
			t.Fatalf("expected rejected package, ours=%v err=%v", ours, err)
		}
	}
	for _, name := range []string{"../extra", "/root.md", "C:/x.md", "root/../file", "files//bad.md", "files/track/new.md", "files/x\\x.md", "cal-index.json", "inner/" + filePackManifest, "./", "../"} {
		files[name] = ""
		bad(testPackZip(t, files, nil))
		delete(files, name)
	}
	bad(testPackZip(t, files, func(w *zip.Writer) { _, _ = w.Create(filePackManifest) }))
	name := filePackPath(entityFileKey{"track", "os"})
	bad(testPackZip(t, files, func(w *zip.Writer) { _, _ = w.Create(name) }))
	bad(testPackZip(t, files, func(w *zip.Writer) {
		h := &zip.FileHeader{Name: "files/link.md"}
		h.SetMode(os.ModeSymlink | 0777)
		_, _ = w.CreateHeader(h)
	}))
	meta := files[filePackManifest]
	var index filePackIndex
	if err := json.Unmarshal([]byte(meta), &index); err != nil {
		t.Fatal(err)
	}
	index.Documents = append(index.Documents, index.Documents[0])
	repeated, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{string(repeated), meta + "{}", "{}", strings.Replace(meta, "\"format\"", "\"format\": \"x\", \"format\"", 1), strings.Replace(meta, index.Documents[0].Base, "not a digest", 1), strings.Replace(meta, index.Documents[0].File, "../safe.md", 1), strings.Replace(meta, filePackFormat, portableVersion, 1)} {
		files[filePackManifest] = src
		bad(testPackZip(t, files, nil))
	}
	files[filePackManifest] = meta
	files[name] = strings.Repeat("a", workspaceFileLimit+1)
	bad(testPackZip(t, files, nil))
}

func TestFilePackDispatch(t *testing.T) {
	f := personal()
	raw, err := f.portableZip(f.portableAll("普通文稿", true))
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{raw, []byte("bad zip"), testPackZip(t, map[string]string{"article.md": "ordinary"}, nil)} {
		if _, ours, err := readFilePack(bytes.NewReader(b), int64(len(b))); ours || err != nil {
			t.Fatal("unrelated import claimed")
		}
	}
	files := testPackFiles(t, &f)
	wrapped := map[string]string{"__MACOSX/._archive": "", "外层/.DS_Store": "", "外层/": ""}
	for name, src := range files {
		wrapped[path.Join("外层", name)] = src
	}
	raw = testPackZip(t, wrapped, nil)
	pack, ours, err := readFilePack(bytes.NewReader(raw), int64(len(raw)))
	if !ours || err != nil || len(pack.files) != len(files)-1 {
		t.Fatalf("wrapper %v %v", ours, err)
	}
	k := entityFileKey{"track", "mini"}
	if !strings.HasSuffix(filePackPath(k), entityFileName(k)) || !slices.Contains(entityFileKeys(&f), k) {
		t.Fatal("filename not stable")
	}
}

func TestFilePackHeaderOnlyAndDefaultTemplates(t *testing.T) {
	f := personal()
	f.TemplateSets = map[string]TemplateSet{"idea": {Items: []NamedTemplate{
		{ID: "plain", Name: "随想", Source: defaultTemplate("idea")},
		{ID: "daily", Name: "每日记录", Source: defaultTemplate("idea")},
	}}}
	base := filePackPath(entityFileKey{"template", "idea"})
	named := filePackPath(entityFileKey{"template", "idea/plain"})
	other := filePackPath(entityFileKey{"template", "idea/daily"})
	files := testPackFiles(t, &f)
	for _, path := range []string{base, filePackPath(entityFileKey{"calendar", "local"}), filePackPath(entityFileKey{"journal-template", "week"})} {
		files[path] = strings.Replace(files[path], "kind:", "# 自己的说明\nkind:", 1)
	}
	plan, err := testPackPlan(t, &f, files)
	if err != nil {
		t.Fatal(err)
	}
	next, err := plan.result(&f)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.FileHeaders) != 3 {
		t.Fatalf("missing comments %+v", next.FileHeaders)
	}
	next.FileHeaders = nil
	if syncFingerprint(f) != syncFingerprint(next) {
		t.Fatal("annotations should not instantiate derived defaults")
	}
	files[base] = strings.Replace(files[base], "default: true", "default: false", 1)
	files[named] = strings.Replace(files[named], "default: false", "default: true", 1)
	plan, err = testPackPlan(t, &f, files)
	if err != nil {
		t.Fatal(err)
	}
	next, err = plan.result(&f)
	if err != nil || next.TemplateSets["idea"].Default != "plain" {
		t.Fatalf("switch default: %v", err)
	}
	for i, c := range plan.changes {
		if c.file == base {
			plan.changes[i].choice = takeLocal
		}
	}
	if _, err := plan.result(&f); err == nil {
		t.Fatal("cross-file override ignored keep-local decision")
	}
	files[other] = strings.Replace(files[other], "default: false", "default: true", 1)
	if _, err := testPackPlan(t, &f, files); err == nil {
		t.Fatal("conflicting default templates were applied")
	}
}

func TestFilePackDiffRows(t *testing.T) {
	rows := filePackRows("abc\n\nend", "abc\n\tadded\r\nend\n", "diff")
	if len(rows) != 5 || rows[0].marker != "" || rows[1].marker != "−" || rows[1].local != 2 || rows[3].marker != "+" || rows[3].incoming != 2 || !strings.Contains(rows[3].text, "CRLF") || rows[4].text != "end" {
		t.Fatalf("wrong line diff: %+v", rows)
	}
	rows = filePackRows(strings.Repeat("same\n", 60)+"before\n", strings.Repeat("same\n", 60)+"after\n", "diff")
	if len(rows) != 9 || rows[3].marker != "…" || rows[7].local != 61 || rows[8].incoming != 61 {
		t.Fatalf("collapse %v", rows)
	}
	long := strings.Repeat("🍎", 20000) + "\n"
	rows = filePackRows("", long, "incoming")
	var joined strings.Builder
	for _, row := range rows {
		joined.WriteString(row.text)
	}
	if joined.String()+"\n" != long {
		t.Fatal("split lost text")
	}
}
