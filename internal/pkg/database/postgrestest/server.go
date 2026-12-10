//go:build integration

package postgrestest

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Server is one PostgreSQL container on which tests create databases of their own.
type Server struct {
	addr      string
	password  string
	databases int
}

// NewServer starts PostgreSQL as its superuser and stops it when t ends.
func NewServer(t *testing.T) *Server {
	t.Helper()
	ctx := context.Background()
	const password = "jimu"
	container, err := postgres.Run(ctx, image,
		postgres.WithDatabase("postgres"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword(password),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}
	return &Server{addr: net.JoinHostPort(host, port.Port()), password: password}
}

// Database creates a database of its own, runs script in it, and returns a pool on it with the script's error.
func (s *Server) Database(t *testing.T, script string) (*pgxpool.Pool, error) {
	t.Helper()
	ctx := context.Background()
	s.databases++
	name := fmt.Sprintf("schema_%d", s.databases)
	if _, err := s.open(t, "postgres").Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	db := s.open(t, name)
	if !hasStatements(script) {
		return db, nil
	}
	_, err := db.Exec(ctx, script)
	return db, err
}

func (s *Server) open(t *testing.T, database string) *pgxpool.Pool {
	t.Helper()
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("postgres", s.password),
		Host:     s.addr,
		Path:     "/" + database,
		RawQuery: "sslmode=disable",
	}
	pool, err := pgxpool.New(context.Background(), dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
