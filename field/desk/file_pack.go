package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	encodinghex "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// Keep this format disjoint from aumn.markdown.v1. Portable articles are
// title/body pairs. Here each file is an editable workspace document.
const (
	filePackFormat   = "aumn.workspace-files.v1"
	filePackManifest = "cal-workspace.json"
	filePackMaxBytes = 32 << 20
	filePackMaxDocs  = 12000
)

type filePackMember struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	File  string `json:"file"`
	Base  string `json:"sha256"`
	Title string `json:"title,omitempty"`
}

func (m filePackMember) key() entityFileKey { return entityFileKey{m.Kind, m.ID} }

type filePackIndex struct {
	Format    string           `json:"format"`
	Documents []filePackMember `json:"documents"`
}

func filePackPath(k entityFileKey) string { return path.Join("files", k.Kind, entityFileName(k)) }
func filePackDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return encodinghex.EncodeToString(sum[:])
}

// A snapshot reuses one ID index, and only scans a given entry's outgoing
// edges. A document always comes from the same source as the file editor.
type filePackSource struct {
	view     Field
	outgoing map[string][]Link
}

func newFilePackSource(f *Field) *filePackSource {
	src := &filePackSource{view: *f, outgoing: map[string][]Link{}}
	src.view.entry("")
	for _, l := range f.Board.Links {
		if !l.Proposed {
			src.outgoing[l.From] = append(src.outgoing[l.From], l)
		}
	}
	return src
}
func (s *filePackSource) text(k entityFileKey) (string, error) {
	view := s.view
	if fileIsEntry(k) {
		view.Board.Links = s.outgoing[k.ID]
	}
	return workspaceFileText(&view, k)
}

func makeFilePack(f *Field) ([]byte, error) {
	src := newFilePackSource(f)
	keys := entityFileKeys(&src.view)
	if len(keys) > filePackMaxDocs {
		return nil, fmt.Errorf("工作区超过 %d 份文件", filePackMaxDocs)
	}
	index := filePackIndex{Format: filePackFormat, Documents: make([]filePackMember, 0, len(keys))}
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	seen := map[string]bool{}
	total := 0
	put := func(name, text string) error {
		if seen[name] {
			return fmt.Errorf("文件路径重复，%s", name)
		}
		seen[name] = true
		total += len(text)
		if len(text) > workspaceFileLimit {
			return fmt.Errorf("%s 超过单份文件的 8 MiB 限制", name)
		}
		if total > filePackMaxBytes {
			return errors.New("文件包展开后超过 32 MiB")
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(0600)
		dst, err := writer.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.WriteString(dst, text)
		return err
	}
	for _, k := range keys {
		name := filePackPath(k)
		text, err := src.text(k)
		if err != nil {
			return nil, fmt.Errorf("%s，%w", name, err)
		}
		identity, err := workspaceFileIdentity(text)
		if err != nil {
			return nil, fmt.Errorf("%s，%w", name, err)
		}
		if identity != k {
			return nil, fmt.Errorf("%s 的文件头和工作区不一致", name)
		}
		if err := put(name, text); err != nil {
			return nil, err
		}
		index.Documents = append(index.Documents, filePackMember{Kind: k.Kind, ID: k.ID, File: name, Title: shortAgendaText(fileTitle(&src.view, k), 100), Base: filePackDigest(text)})
	}
	manifest, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := put(filePackManifest, string(manifest)+"\n"); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > filePackMaxBytes {
		return nil, errors.New("压缩包超过 32 MiB")
	}
	return buf.Bytes(), nil
}

func (a *state) exportWorkspaceFiles() (string, error) {
	data, err := makeFilePack(&a.field)
	if err != nil {
		return "", err
	}
	return saveDocument("calx-工作区文稿-"+time.Now().Format("20060102-150405")+".zip", "application/zip", data)
}

// ZIP paths are identifiers only. We never extract a member to disk.
func validFilePackPath(name string) bool {
	if name == "" || !utf8.ValidString(name) || strings.HasPrefix(name, "/") || strings.ContainsAny(name, ":\\\x00\r\n") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimSpace(part) != part || strings.HasSuffix(part, ".") {
			return false
		}
	}
	return true
}

type filePackContents struct {
	index filePackIndex
	files map[string]string
}

// The dedicated manifest is the sole discriminator. A generic ZIP, an old
// article package or an unrelated drop must reach the existing importer.
func readFilePack(reader io.ReaderAt, size int64) (*filePackContents, bool, error) {
	z, err := zip.NewReader(reader, size)
	if z == nil {
		return nil, false, nil
	}
	root := ""
	found := false
	for _, item := range z.File {
		cleaned := strings.ReplaceAll(item.Name, "\\", "/")
		if path.Base(cleaned) == filePackManifest && !strings.HasPrefix(cleaned, "__MACOSX/") {
			if found {
				return nil, true, errors.New("文件包中出现多份工作区清单")
			}
			found = true
			root = strings.TrimSuffix(cleaned, filePackManifest)
		}
	}
	if !found {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, errors.New("压缩包路径不安全或文件已损坏")
	}
	if size > filePackMaxBytes || len(z.File) > filePackMaxDocs+100 {
		return nil, true, errors.New("文件包过大或包含过多项目")
	}
	pack := &filePackContents{files: map[string]string{}}
	seen := map[string]bool{}
	remaining := uint64(filePackMaxBytes)
	for _, part := range z.File {
		name := strings.TrimSuffix(part.Name, "/")
		if !validFilePackPath(name) {
			return nil, true, fmt.Errorf("不安全的文件路径 %q", name)
		}
		folded := strings.ToLower(name)
		if seen[folded] {
			return nil, true, fmt.Errorf("压缩包路径重复，%s", name)
		}
		seen[folded] = true
		if part.UncompressedSize64 > workspaceFileLimit || part.UncompressedSize64 > remaining {
			return nil, true, errors.New("单个文件超过 8 MiB 或展开后总计超过 32 MiB")
		}
		remaining -= part.UncompressedSize64
		if part.Mode().Type() == fs.ModeDir && strings.HasSuffix(part.Name, "/") && part.UncompressedSize64 == 0 && part.Flags&1 == 0 {
			continue
		}
		if !part.Mode().IsRegular() || part.Flags&1 != 0 {
			return nil, true, errors.New("仅支持普通、未加密的文稿文件")
		}
		if strings.HasPrefix(name, "__MACOSX/") || path.Base(name) == ".DS_Store" {
			continue
		}
		if !strings.HasPrefix(name, root) {
			return nil, true, errors.New("所有文稿须与工作区清单位于同一目录中")
		}
		relative := strings.TrimPrefix(name, root)
		if relative != filePackManifest && (!strings.HasPrefix(relative, "files/") || !strings.HasSuffix(relative, ".md")) {
			return nil, true, fmt.Errorf("文件包中含有未登记文件 %s", relative)
		}
		text, err := readFilePackPart(part)
		if err != nil {
			return nil, true, fmt.Errorf("%s，%w", relative, err)
		}
		if relative == filePackManifest {
			if err := pack.readIndex(text); err != nil {
				return nil, true, err
			}
		} else {
			pack.files[relative] = text
		}
	}
	if pack.index.Format != filePackFormat {
		return nil, true, errors.New("缺少可用的工作区清单")
	}
	byPath := make(map[string]bool, len(pack.index.Documents))
	for _, doc := range pack.index.Documents {
		byPath[doc.File] = true
	}
	for name := range pack.files {
		if !byPath[name] {
			return nil, true, fmt.Errorf("工作区清单未登记 %s，请保留原文件名", name)
		}
	}
	return pack, true, nil
}

func readFilePackPart(z *zip.File) (string, error) {
	r, err := z.Open()
	if err != nil {
		return "", errors.New("无法打开压缩包内的文件")
	}
	defer r.Close()
	body, err := io.ReadAll(io.LimitReader(r, int64(z.UncompressedSize64)+1))
	if err != nil || uint64(len(body)) != z.UncompressedSize64 {
		return "", errors.New("文件损坏或长度不符")
	}
	if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return "", errors.New("文件须为 UTF-8 文本")
	}
	return string(body), nil
}

func (p *filePackContents) readIndex(text string) error {
	if err := checkFilePackJSON(json.NewDecoder(strings.NewReader(text)), 0); err != nil {
		return errors.New("工作区清单存在重复键或格式有误")
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if dec.Decode(&p.index) != nil || dec.Decode(new(any)) != io.EOF || p.index.Format != filePackFormat {
		return errors.New("清单格式或版本不匹配，请使用 calx 工作区文稿包")
	}
	if len(p.index.Documents) == 0 || len(p.index.Documents) > filePackMaxDocs {
		return errors.New("清单为空或文稿数超过上限")
	}
	seen := map[string]bool{}
	for _, item := range p.index.Documents {
		k := item.key()
		if !coreFile(k) && workspaceKinds[k.Kind] == "" || strings.TrimSpace(k.ID) == "" || strings.ContainsAny(k.ID, "\r\n\x00") || item.File != filePackPath(k) {
			return fmt.Errorf("清单中的编号或文稿路径无效，%s", item.File)
		}
		if seen[item.File] {
			return fmt.Errorf("清单重复登记 %s", item.File)
		}
		seen[item.File] = true
		if len(item.Base) != 64 || strings.ToLower(item.Base) != item.Base {
			return fmt.Errorf("%s 的原文摘要无效", item.File)
		}
		if _, err := encodinghex.DecodeString(item.Base); err != nil {
			return fmt.Errorf("%s 的原文摘要无效", item.File)
		}
	}
	return nil
}

// encoding/json accepts repeated object keys. A manifest must point each
// file at exactly one baseline, with no overwritten or case-folded keys.
func checkFilePackJSON(d *json.Decoder, level int) error {
	bad := errors.New("清单结构无效")
	token, err := d.Token()
	if err != nil || level > 3 {
		return bad
	}
	if level == 3 {
		if _, ok := token.(string); !ok {
			return bad
		}
		return nil
	}
	if level == 1 && token != json.Delim('[') || level != 1 && token != json.Delim('{') {
		return bad
	}
	seen := map[string]bool{}
	for d.More() {
		if level == 1 {
			if err := checkFilePackJSON(d, level+1); err != nil {
				return err
			}
			continue
		}
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || name != strings.ToLower(name) || seen[name] {
			return bad
		}
		seen[name] = true
		next := level + 1
		if level == 0 && name == "format" {
			next = 3
		}
		if err := checkFilePackJSON(d, next); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
