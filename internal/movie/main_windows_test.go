package movie

import (
	"encoding/json"
	"os"
	"testing"

	"jietuluping/internal/testkit"
	"jietuluping/internal/worker"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == worker.Filmstrip {
		WriteFilmstrip(json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout))
		return
	}
	testkit.Run(m)
}
