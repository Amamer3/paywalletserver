package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"paywallet/internal/admin"
	"paywallet/internal/auth"
	"paywallet/internal/config"
	"paywallet/internal/deposit"
	"paywallet/internal/httpapi"
	"paywallet/internal/jobs"
	"paywallet/internal/notify"
	"paywallet/internal/paystack"
	"paywallet/internal/store"
	"paywallet/internal/transfer"
	"paywallet/internal/wallet"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	if err := runMigrations(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	st, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer st.Close()

	ps := paystack.New(cfg.PaystackSecretKey)
	n := notify.New(cfg, st)
	authSvc := auth.NewService(cfg, st, n)
	walletSvc := wallet.NewService(st)
	depositSvc := deposit.NewService(cfg, st, ps, walletSvc, n)
	transferSvc := transfer.NewService(st, ps, n)
	adminSvc := admin.NewService(st, ps, transferSvc, n)

	var runner *jobs.Runner
	if !cfg.IsTest() {
		runner = jobs.New(st, transferSvc, adminSvc, n)
		runner.Start()
		defer runner.Stop()
	}

	handler := httpapi.NewRouter(httpapi.Deps{
		Cfg: cfg, Auth: authSvc, Wallet: walletSvc, Deposit: depositSvc,
		Transfer: transferSvc, Admin: adminSvc, Notify: n,
	})

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("PayWallet API listening on port %d", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func runMigrations(databaseURL string) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	dir := "migrations"
	if _, err := os.Stat(dir); err != nil {
		dir = "/app/migrations"
	}
	return goose.Up(db, dir)
}
