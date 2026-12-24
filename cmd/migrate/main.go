package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"go-llm-inspector/internal/config"
	"go-llm-inspector/internal/database"
	"go-llm-inspector/migrations"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Println("usage: migrate up|version|down")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Println("migration stopped; check database, action and schema version")
		os.Exit(1)
	}
}

func run(action string) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	if action == "down" && (!strings.HasSuffix(c.Name, "_test") || os.Getenv("INSPECTOR_INTEGRATION") != "1") {
		return errors.New("test only")
	}
	db, err := database.Open(c)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return err
	}
	src, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return err
	}
	driver, err := mysql.WithInstance(pool, &mysql.Config{})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "mysql", driver)
	if err != nil {
		return err
	}
	defer m.Close()
	v, dirty, err := m.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return err
	}
	fmt.Printf("before tables=%d version=%d dirty=%t\n", len(tables), v, dirty)
	if action == "version" {
		return nil
	}
	if dirty {
		return errors.New("dirty")
	}
	for i, n := range []string{"users", "providers", "models", "audit_logs", "llm_call_logs", "inspection_tasks", "inspection_executions", "inspection_results", "quotas", "", "model_grants", "charges"} {
		if n == "" {
			continue
		}
		if db.Migrator().HasTable(n) != (i < int(v)) {
			return errors.New("schema mismatch")
		}
	}
	switch action {
	case "up":
		err = m.Up()
	case "down":
		err = m.Down()
	default:
		return errors.New("bad action")
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	v, dirty, err = m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		err = nil
	}
	fmt.Printf("after version=%d dirty=%t\n", v, dirty)
	return err
}
