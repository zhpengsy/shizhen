package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkRecentFiles(b *testing.B) {
	dir := b.TempDir()
	s := &Studio{cfg: testConfig(dir)}
	for i := range 1500 {
		name := fmt.Sprintf("拾帧_20261215_%06d_000.png", i)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		list, err := s.Recent()
		if err != nil || len(list) != 40 {
			b.Fatal(len(list), err)
		}
	}
}
