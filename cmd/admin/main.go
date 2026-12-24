package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"

	a "go-llm-inspector/internal/apperror"
	"go-llm-inspector/internal/catalog"
	"go-llm-inspector/internal/config"
	"go-llm-inspector/internal/database"
	"go-llm-inspector/internal/store"
	"go-llm-inspector/internal/user"
	"gorm.io/gorm"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "create" && os.Args[1] != "setup") {
		fmt.Println("usage: admin create|setup")
		os.Exit(2)
	}
	err := run(os.Args[1] == "setup")
	if errors.Is(err, a.Conflict) && os.Args[1] == "create" {
		fmt.Println("admin already exists; unchanged")
		return
	}
	if err != nil {
		fmt.Println("initialization failed; check migration and password (12-72 bytes)")
		os.Exit(1)
	}
	if os.Args[1] == "create" {
		fmt.Println("admin initialized")
	}
}

func run(setup bool) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(c)
	if err != nil {
		return err
	}
	p, err := db.DB()
	if err != nil {
		return err
	}
	defer p.Close()
	if setup {
		var count int64
		if err := db.Model(&store.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			fmt.Println("Existing accounts detected. No password or catalog changes.")
			return nil
		}
	}
	var b []byte
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Print("Set password for admin (12-72 UTF-8 bytes): ")
		b, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
	} else {
		b, err = io.ReadAll(io.LimitReader(os.Stdin, 75))
		if len(b) > 0 && b[len(b)-1] == '\n' {
			b = b[:len(b)-1]
		}
		if len(b) > 0 && b[len(b)-1] == '\r' {
			b = b[:len(b)-1]
		}
	}
	if err != nil {
		return err
	}
	defer clear(b)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !setup {
		return user.New(store.New(db), nil).Bootstrap(ctx, string(b))
	}
	if err := initialize(ctx, db, string(b), os.Getenv("MOCK_ORIGIN")); err != nil {
		return err
	}
	fmt.Println("Initialized admin and three Local Mock models.")
	return nil
}

// 首次安装在同一事务内创建账号和模拟资源。Mock 未就绪时回滚，重试不会留下半套数据。
func initialize(ctx context.Context, db *gorm.DB, password, origin string) error {
	if origin != "http://mock:9090" {
		return errors.New("setup requires the Compose mock service")
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := store.New(tx)
		var count int64
		if err := tx.Model(&store.User{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return a.Conflict
		}
		if err := user.New(repo, nil).Bootstrap(ctx, password); err != nil {
			return err
		}
		u, err := repo.ByName(ctx, "admin")
		if err != nil {
			return err
		}
		svc, err := catalog.New(repo, origin, "")
		if err != nil {
			return err
		}
		defer svc.Close()
		actor := store.Actor{ID: u.ID, Version: u.TokenVersion, RequestID: "setup-mock"}
		p, err := svc.SaveProvider(ctx, actor, 0, &catalog.ProviderInput{Name: "Local Mock", Protocol: "openai_compatible", URL: origin, Enabled: true, Timeout: 30000, Priority: 100}, nil)
		if err != nil {
			return err
		}
		result, err := svc.Sync(ctx, actor, p.ID)
		if err != nil {
			return err
		}
		if result.Added != 3 || result.Failed != 0 {
			return errors.New("unexpected mock catalog")
		}
		return nil
	})
}
