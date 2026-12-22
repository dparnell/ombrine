package otvar

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	rethrowPanics = true
	os.Exit(m.Run())
}
