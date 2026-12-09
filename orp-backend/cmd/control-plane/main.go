package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"net.daoke/orp-backend/internal/config"
	"net.daoke/orp-backend/internal/httpapi"
	"net.daoke/orp-backend/internal/store"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "orp:", err)
		os.Exit(1)
	}
}

func runServer() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	configuration, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "配置缺失或不完整：%v\n", err)
		fmt.Fprintln(os.Stderr, "首次部署可执行 `orp install`（终端问答）或 `orp setup`（浏览器向导）完成配置。")
		return err
	}
	// 迁移使用单独的连接（DSN 带 multiStatements），业务连接不带该选项。
	migrationDatabase, err := store.Open(configuration.MySQLMigrationDSN)
	if err != nil {
		return err
	}
	if err := store.Migrate(migrationDatabase); err != nil {
		_ = migrationDatabase.Close()
		return err
	}
	if err := migrationDatabase.Close(); err != nil {
		return fmt.Errorf("close migration connection: %w", err)
	}
	database, err := store.Open(configuration.MySQLDSN)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := store.SeedAdmin(database); err != nil {
		return err
	}
	if err := store.SeedSettingGroups(database); err != nil {
		return err
	}
	if err := store.SeedRuntimeSettings(database); err != nil {
		return err
	}
	runtimeSettings, err := config.LoadRuntimeSettings(ctx, database)
	if err != nil {
		return err
	}
	configuration, err = runtimeSettings.Apply(configuration)
	if err != nil {
		return err
	}
	if err := httpapi.RecoverPendingPublishes(database); err != nil {
		return err
	}

	httpapi.StartNodeSampler(ctx, database)
	httpapi.StartTLSExpiryAlertScheduler(ctx, database)
	// Candidate jobs reuse the fixed local Quickstart validator and the Agent's
	// allowlisted validate operation. Neither executor activates configuration.
	httpapi.StartCandidateValidationWorker(ctx, database, httpapi.NewCandidateValidationExecutor(database))

	redisClient := redis.NewClient(&redis.Options{
		Addr: configuration.RedisAddress, Password: configuration.RedisPassword, DB: configuration.RedisDB,
		DialTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 2 * time.Second,
	})
	redisCtx, cancelRedis := context.WithTimeout(ctx, 2*time.Second)
	redisErr := redisClient.Ping(redisCtx).Err()
	cancelRedis()
	if redisErr != nil {
		log.Printf("Redis unavailable; dashboard will use direct snapshots: %v", redisErr)
		_ = redisClient.Close()
		redisClient = nil
	} else {
		defer redisClient.Close()
	}
	httpapi.StartKafkaLogConsumer(ctx, database, httpapi.KafkaLogConfig{
		Brokers: configuration.KafkaBrokers,
		Topic:   configuration.KafkaTopic,
		GroupID: configuration.KafkaConsumerID,
	})

	server := &http.Server{
		Addr: configuration.HTTPAddress, Handler: httpapi.RecoverPanics(httpapi.AccessLog(httpapi.NewWithRuntimeSettings(database, redisClient, runtimeSettings))),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		// WriteTimeout 故意保持未设置：控制面用 SSE 长连接推送大盘、日志和指标，
		// 统一的写超时会在流式响应中途断开连接。
	}
	var agentServer *http.Server
	if configuration.AgentHTTPSAddress != "" {
		caPEM, err := os.ReadFile(configuration.AgentClientCAFile)
		if err != nil {
			return fmt.Errorf("read Agent client CA: %w", err)
		}
		clientCAs := x509.NewCertPool()
		if !clientCAs.AppendCertsFromPEM(caPEM) {
			return errors.New("Agent client CA contains no certificates")
		}
		agentServer = &http.Server{
			Addr: configuration.AgentHTTPSAddress, Handler: httpapi.RecoverPanics(httpapi.NewAgentMux(database)),
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
			WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
			TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: clientCAs},
		}
	}

	serverErrors := make(chan error, 2)
	go func() {
		log.Printf("orp listening on %s", configuration.HTTPAddress)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("HTTP listener: %w", err)
		}
	}()
	if agentServer != nil {
		go func() {
			log.Printf("orp Agent mTLS listener on %s", configuration.AgentHTTPSAddress)
			if err := agentServer.ListenAndServeTLS(configuration.TLSCertFile, configuration.TLSKeyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErrors <- fmt.Errorf("Agent HTTPS listener: %w", err)
			}
		}()
	}

	// 首次启动（库中尚无节点）时打印接入向导：ORP 本身不依赖同机 OpenResty，
	// 节点通过 Agent 主动心跳接入。读取节点数失败不影响启动。
	printFirstRunGuide(database, configuration)

	select {
	case err := <-serverErrors:
		cancel()
		return shutdownServers(server, agentServer, err)
	case <-ctx.Done():
		return shutdownServers(server, agentServer, nil)
	}
}

func shutdownServers(server, agentServer *http.Server, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var shutdownErr error
	if err := server.Shutdown(ctx); err != nil {
		shutdownErr = errors.Join(shutdownErr, fmt.Errorf("shutdown HTTP listener: %w", err))
	}
	if agentServer != nil {
		if err := agentServer.Shutdown(ctx); err != nil {
			shutdownErr = errors.Join(shutdownErr, fmt.Errorf("shutdown Agent listener: %w", err))
		}
	}
	return errors.Join(cause, shutdownErr)
}
