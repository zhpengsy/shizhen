package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"jietuluping/internal/speech"
	"jietuluping/internal/testkit"
)

func TestModelSettings(t *testing.T) {
	d := testStudioView(t)
	d.models.init()
	d.models.store = speech.Store{Root: t.TempDir()}
	v := ui.NewTester(d.view, homeWidth, homeHeight)
	defer v.Close()
	homeClick(t, v, "设置")
	homeClick(t, v, "语音模型")
	for _, c := range []speech.Component{speech.Engine, speech.Base, speech.Small} {
		for _, action := range []string{"下载", "导入"} {
			if _, ok := v.Find(action + c.Name()); !ok {
				t.Fatal(action, c.Name(), v.Texts())
			}
		}
	}
	testkit.Snapshot(t, "models", v.Image())
	d.models.active.Set(int(speech.Base))
	v.Frame()
	if _, ok := v.Find("取消安装"); !ok {
		t.Fatal(v.Texts())
	}
	d.models.active.Set(-1)
	// Model discovery only reads metadata. A placeholder must never be run.
	path := filepath.Join(d.models.store.Root, speech.Base.Filename())
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(59707625)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	homeClick(t, v, "刷新")
	homeClick(t, v, "删除轻量版 Base")
	homeClick(t, v, "取消")
	if !d.models.store.Installed(speech.Base) {
		t.Fatal("cancel removed file")
	}
	homeClick(t, v, "删除轻量版 Base")
	homeClick(t, v, "确认删除")
	if d.models.store.Installed(speech.Base) {
		t.Fatal("model was not removed")
	}
	v.Key(0, ui.KeyEscape)
	if d.page.Peek() != "settings" {
		t.Fatal("back to settings", d.page.Peek())
	}
}
