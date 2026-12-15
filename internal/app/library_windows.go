package app

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"jietuluping/internal/media"
)

func (s *Studio) Recent() ([]media.Item, error) {
	return media.Recent(context.Background(), s.config().Folder)
}

func (s *Studio) file(name string) (string, error) {
	if !media.IsCaptureName(name) {
		return "", errors.New("无效的文件名")
	}
	path := filepath.Join(s.config().Folder, name)
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return "", errors.New("文件已移动或删除")
	}
	return path, nil
}

func (s *Studio) Reveal(name string) error {
	path, err := s.file(name)
	if err != nil {
		return err
	}
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

func (s *Studio) OpenFile(name string) error {
	path, err := s.file(name)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(path)
}

func (s *Studio) readImage(name string) (image.Image, error) {
	path, err := s.file(name)
	if err != nil {
		return nil, err
	}
	if !media.IsScreenshot(path) {
		return nil, errors.New("请选择一张截图")
	}
	return media.ReadFirstFrame(path)
}
