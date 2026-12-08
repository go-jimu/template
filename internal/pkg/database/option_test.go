package database_test

import (
	"strings"
	"testing"
	"time"

	"github.com/go-jimu/template/internal/pkg/database"
	"github.com/go-sql-driver/mysql"
)

func TestOptionValidate(t *testing.T) {
	valid := database.Option{
		Host: "localhost", Port: 3306, User: "root", Database: "jimu",
		MaxOpenConns: 12, MaxIdleConns: 12,
		MaxIdleTime: "5m", MaxLifetime: "30m",
	}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}

	invalid := valid
	invalid.MaxIdleConns = invalid.MaxOpenConns + 1
	if err := invalid.Validate(); err == nil {
		t.Fatal("Validate() error = nil for invalid connection limits")
	}

	invalid = valid
	invalid.User = "a:b"
	if err := invalid.Validate(); err == nil {
		t.Fatal("Validate() error = nil for a user the DSN cannot hold")
	}
}

// Intent: the driver parses DSN back to the option's exact values, whatever
// characters they hold and whether the host is IPv6.
func TestOptionDSN(t *testing.T) {
	cases := []struct {
		name string
		opt  database.Option
		addr string
	}{
		{"plain", database.Option{Host: "localhost", Port: 3306, User: "root", Password: "secret", Database: "jimu"}, "localhost:3306"},
		{"password with separators", database.Option{Host: "db", Port: 3307, User: "app", Password: "p@ss:word/1?a=b&c", Database: "jimu"}, "db:3307"},
		{"ipv6 host", database.Option{Host: "::1", Port: 3306, User: "root", Database: "jimu"}, "[::1]:3306"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := mysql.ParseDSN(c.opt.DSN())
			if err != nil {
				t.Fatalf("ParseDSN(%q) = %v", c.opt.DSN(), err)
			}
			if cfg.User != c.opt.User || cfg.Passwd != c.opt.Password || cfg.DBName != c.opt.Database ||
				cfg.Net != "tcp" || cfg.Addr != c.addr {
				t.Fatalf("parsed user=%q password=%q db=%q net=%q addr=%q, want %q %q %q tcp %q",
					cfg.User, cfg.Passwd, cfg.DBName, cfg.Net, cfg.Addr, c.opt.User, c.opt.Password, c.opt.Database, c.addr)
			}
			if !cfg.ParseTime || cfg.Loc != time.UTC {
				t.Fatalf("parsed parseTime=%v loc=%v, want true UTC", cfg.ParseTime, cfg.Loc)
			}
			// The connection charset is unexported in the parsed Config, and a
			// charset left in Params would be sent as a system variable.
			if _, ok := cfg.Params["charset"]; ok || !strings.Contains(cfg.FormatDSN(), "charset=utf8mb4") {
				t.Fatalf("parsed DSN %q, want connection charset utf8mb4", cfg.FormatDSN())
			}
		})
	}
}
