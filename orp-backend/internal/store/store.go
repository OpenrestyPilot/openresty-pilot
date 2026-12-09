package store

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// Open 打开 MySQL 连接池并按环境变量设置池参数。
//
// 历史上连接池完全没有配置，用的是 database/sql 的默认值（连接数无上限、
// 连接长期存活），并发请求与 MySQL wait_timeout 之间容易积累失效连接；
// 这里给出保守默认值并允许通过环境变量调整。
func Open(dsn string) (*sql.DB, error) {
	database, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	database.SetMaxOpenConns(envInt("ORP_DB_MAX_OPEN_CONNS", 25))
	database.SetMaxIdleConns(envInt("ORP_DB_MAX_IDLE_CONNS", 10))
	database.SetConnMaxLifetime(time.Duration(envInt("ORP_DB_CONN_MAX_LIFETIME_SECONDS", 1800)) * time.Second)
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}
	return database, nil
}

// envInt 读取正整数环境变量，缺省或非法时使用回退值。
func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
