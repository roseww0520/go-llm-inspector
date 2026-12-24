package database

import (
	"context"
	"net"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-llm-inspector/internal/config"
)

func Open(c config.Config) (*gorm.DB, error) {
	d := driver.NewConfig()
	d.User, d.Passwd, d.DBName = c.User, c.Password, c.Name
	d.Net, d.Addr = "tcp", net.JoinHostPort(c.Host, c.DBPort)
	d.ParseTime = true
	d.Timeout, d.ReadTimeout, d.WriteTimeout = 2*time.Second, 5*time.Second, 5*time.Second
	// Defer the first network operation to the readiness check.
	dialect := mysql.New(mysql.Config{DSNConfig: d, SkipInitializeWithVersion: true})
	db, err := gorm.Open(dialect, &gorm.Config{
		NowFunc:              func() time.Time { return time.Now().UTC() },
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(20)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

func Ping(ctx context.Context, db *gorm.DB) error {
	pool, err := db.DB()
	if err != nil {
		return err
	}
	return pool.PingContext(ctx)
}
