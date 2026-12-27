package main

import (
	"crypto/sha256"
	encodinghex "encoding/hex"
	"errors"
	"strconv"
	"strings"
)

type entityMirrorReport struct {
	Written, Unchanged int
	Conflicts          []entityFileKey
}

var errEntityMirrorConflict = errors.New("实体文件已被其他程序修改，请重新查看文件")

// Do not use the title or interpolate a path. The prefix is a bounded,
// lowercase ASCII hint. The length-delimited original pair distinguishes
// case, normalization, separator, truncation and Windows device names.
func entityFileName(k entityFileKey) string {
	kind := mirrorSlug(k.Kind, 20)
	if kind == "" {
		kind = "entity"
	}
	if hint := mirrorSlug(k.ID, 44); hint != "" {
		kind += "-" + hint
	}
	sum := sha256.Sum256([]byte(strconv.Itoa(len(k.Kind)) + ":" + k.Kind + k.ID))
	return kind + "-" + encodinghex.EncodeToString(sum[:16]) + ".md"
}

func mirrorSlug(value string, limit int) string {
	var b strings.Builder
	separator := false
	for i := 0; i < len(value) && b.Len() < limit; i++ {
		ch := value[i]
		if ch >= 'A' && ch <= 'Z' {
			ch += 'a' - 'A'
		}
		if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9') {
			separator = b.Len() > 0
			continue
		}
		if separator {
			if b.Len()+1 >= limit {
				break
			}
			b.WriteByte('-')
			separator = false
		}
		b.WriteByte(ch)
	}
	return b.String()
}
