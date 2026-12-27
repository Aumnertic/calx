//go:build !js

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func saveDocument(name, mime string, data []byte) (string, error) {
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	file, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title: "导出到本机", DefaultPath: name, CreateDirectories: true,
		Filters: []mygo.FileFilter{{Name: "calx", Extensions: []string{ext}}},
	})
	if err != nil || file == "" {
		return "", err
	}
	if filepath.Ext(file) == "" {
		file += "." + ext
	}
	if !strings.EqualFold(filepath.Ext(file), "."+ext) {
		return "", fmt.Errorf("请保留 .%s 扩展名", ext)
	}
	if err := writeDownload(file, data); err != nil {
		return "", err
	}
	return "已保存 " + filepath.Base(file), nil
}

// Never replace the user's workspace or clobber an existing export.
// Link a fully written private file into place. A competing writer can
// win the name but cannot have its file truncated.
func writeDownload(file string, data []byte) error {
	dir := filepath.Dir(file)
	tmp, err := os.CreateTemp(dir, ".cal-export-*")
	if err != nil {
		return errors.New("无法在选择的目录保存，请检查权限")
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	_, writeErr := tmp.Write(data)
	if writeErr == nil {
		writeErr = tmp.Sync()
	}
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		return errors.New("未能保存完整文件，请检查可用空间")
	}
	got, err := os.ReadFile(tmpName)
	if err != nil || !bytes.Equal(got, data) {
		return errors.New("导出校验失败")
	}
	if err := os.Link(tmpName, file); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("已有同名文件，请另选名称")
		}
		return errors.New("此目录不支持安全保存，请另选本机目录")
	}
	return nil
}
