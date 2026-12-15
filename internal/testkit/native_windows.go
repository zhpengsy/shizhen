// Package testkit supplies generated fixtures and the MyGo event loop to native tests.
package testkit

import (
	"os"
	"testing"

	"github.com/egoist/mygo"
)

func Native() bool { return os.Getenv("SHIZHEN_NATIVE_TEST") == "1" }

// Run keeps the event loop alive between tests that close their last window.
func Run(m *testing.M) {
	if !Native() {
		os.Exit(m.Run())
	}
	mygo.App.SetName("拾帧原生测试")
	mygo.App.OnWindowAllClosed(func() {})
	exit := make(chan int, 1)
	mygo.App.WhenReady(func() { go func() { exit <- m.Run(); mygo.App.Quit() }() })
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-exit)
}
