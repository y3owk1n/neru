package app

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/config"
)

func TestNewConfigService_NoWrittenConfig(t *testing.T) {
	running := config.DefaultConfig()

	app := &App{config: running}

	service := app.newConfigService(zap.NewNop())

	if service.Written() != running {
		t.Error("Written() did not fall back to the running configuration")
	}
}
