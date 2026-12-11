package task_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/task"
)

func TestConfigValidate(t *testing.T) {
	valid := task.Config{
		Redis:           task.RedisConfig{Addr: "localhost:6379"},
		Concurrency:     4,
		ShutdownTimeout: "8s",
	}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*task.Config){
		"missing redis addr":       func(c *task.Config) { c.Redis.Addr = "" },
		"negative redis db":        func(c *task.Config) { c.Redis.DB = -1 },
		"zero concurrency":         func(c *task.Config) { c.Concurrency = 0 },
		"invalid shutdown timeout": func(c *task.Config) { c.ShutdownTimeout = "soon" },
		"zero shutdown timeout":    func(c *task.Config) { c.ShutdownTimeout = "0s" },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := valid
			mutate(&invalid)
			if err := invalid.Validate(); err == nil {
				t.Fatal("Validate() = nil, want an error")
			}
		})
	}
}
