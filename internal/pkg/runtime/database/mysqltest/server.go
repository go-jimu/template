//go:build integration

package mysqltest

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/testcontainers/testcontainers-go"
	mysqlcontainer "github.com/testcontainers/testcontainers-go/modules/mysql"
)

// Server is one MySQL 8.4 container on which tests create databases of their own.
type Server struct {
	addr      string
	password  string
	databases int
}

// NewServer starts MySQL 8.4 as root and stops it when t ends.
func NewServer(t *testing.T) *Server {
	t.Helper()
	ctx := context.Background()
	const password = "jimu"
	container, err := mysqlcontainer.Run(ctx, "mysql:8.4",
		mysqlcontainer.WithDatabase("jimu"),
		mysqlcontainer.WithUsername("root"),
		mysqlcontainer.WithPassword(password),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := container.MappedPort(ctx, "3306/tcp")
	if err != nil {
		t.Fatal(err)
	}
	return &Server{addr: net.JoinHostPort(host, port.Port()), password: password}
}

// Database creates a database of its own, runs script in it, and returns a connection to it with the script's error.
func (s *Server) Database(t *testing.T, script string) (*sql.DB, error) {
	t.Helper()
	s.databases++
	name := fmt.Sprintf("schema_%d", s.databases)
	root := s.open(t, "")
	if _, err := root.Exec(fmt.Sprintf("CREATE DATABASE `%s` DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_unicode_ci", name)); err != nil {
		t.Fatal(err)
	}
	db := s.open(t, name)
	if !hasStatements(script) {
		return db, nil
	}
	_, err := db.Exec(script)
	return db, err
}

func (s *Server) open(t *testing.T, database string) *sql.DB {
	t.Helper()
	config := mysql.NewConfig()
	config.User = "root"
	config.Passwd = s.password
	config.Net = "tcp"
	config.Addr = s.addr
	config.DBName = database
	config.MultiStatements = true
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
