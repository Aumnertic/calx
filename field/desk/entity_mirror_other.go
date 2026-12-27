//go:build !darwin && !linux

package main

import "errors"

var errMirrorUnavailable = errors.New("当前平台无法挂载本地实体目录，请使用桌面版或手动导出文件")

func mirrorDirectory() (string, error) { return "", errMirrorUnavailable }
func syncEntityMirror(*Field) (entityMirrorReport, error) {
	return entityMirrorReport{}, errMirrorUnavailable
}
func readEntityMirror(entityFileKey) (string, error)         { return "", errMirrorUnavailable }
func acceptEntityMirror(entityFileKey, string, *Field) error { return errMirrorUnavailable }
func restoreMissingEntityMirror(entityFileKey, *Field) error { return errMirrorUnavailable }
