package database_test

import (
	"testing"

	"github.com/go-jimu/template/internal/pkg/runtime/database"
	"github.com/jackc/pgx/v5"
)

func TestOptionValidate(t *testing.T) {
	valid := database.Option{
		Host: "localhost", Port: 5432, User: "postgres", Database: "jimu", SSLMode: "prefer",
		MaxConns: 12, MinConns: 2,
		MaxIdleTime: "5m", MaxLifetime: "30m",
		IdleInTransactionTimeout: "30s", StatementTimeout: "0",
	}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}

	invalid := valid
	invalid.MinConns = invalid.MaxConns + 1
	if err := invalid.Validate(); err == nil {
		t.Fatal("Validate() error = nil for invalid connection limits")
	}

	invalid = valid
	invalid.SSLMode = "on"
	if err := invalid.Validate(); err == nil {
		t.Fatal("Validate() error = nil for an ssl-mode libpq does not know")
	}

	for _, timeout := range []string{"", "30", "-1s", "1500us"} {
		invalid = valid
		invalid.StatementTimeout = timeout
		if err := invalid.Validate(); err == nil {
			t.Fatalf("Validate() error = nil for statement-timeout %q", timeout)
		}
		invalid = valid
		invalid.IdleInTransactionTimeout = timeout
		if err := invalid.Validate(); err == nil {
			t.Fatalf("Validate() error = nil for idle-in-transaction-timeout %q", timeout)
		}
	}
}

// pgx parses ConnString back to the option's exact values, IPv6 hosts and
// separators in the password included.
func TestOptionConnString(t *testing.T) {
	cases := []struct {
		name string
		opt  database.Option
		host string
	}{
		{"plain", database.Option{Host: "localhost", Port: 5432, User: "postgres", Password: "secret", Database: "jimu", SSLMode: "disable"}, "localhost"},
		{"password with separators", database.Option{Host: "db", Port: 5433, User: "app", Password: "p@ss:word/1?a=b&c d", Database: "jimu", SSLMode: "disable"}, "db"},
		{"ipv6 host", database.Option{Host: "::1", Port: 5432, User: "postgres", Database: "jimu", SSLMode: "disable"}, "::1"},
		{"user and database with separators", database.Option{Host: "db", Port: 5432, User: "a:b", Password: "x", Database: "my db", SSLMode: "disable"}, "db"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := pgx.ParseConfig(c.opt.ConnString())
			if err != nil {
				t.Fatalf("ParseConfig() = %v", err)
			}
			if cfg.User != c.opt.User || cfg.Password != c.opt.Password || cfg.Database != c.opt.Database ||
				cfg.Host != c.host || int(cfg.Port) != c.opt.Port {
				t.Fatalf("parsed user=%q password=%q db=%q host=%q port=%d, want %q %q %q %q %d",
					cfg.User, cfg.Password, cfg.Database, cfg.Host, cfg.Port,
					c.opt.User, c.opt.Password, c.opt.Database, c.host, c.opt.Port)
			}
			if cfg.TLSConfig != nil {
				t.Fatal("parsed a TLS configuration for ssl-mode disable")
			}
		})
	}
}
