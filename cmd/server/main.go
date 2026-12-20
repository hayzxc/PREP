package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform"
)

const usage = `pakai: server <perintah>

perintah:
  serve          jalankan HTTP API
  migrate        jalankan migrasi database
  create-admin   buat akun admin pertama (-name, -email; password dari ADMIN_PASSWORD atau stdin)`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Getenv)
	stop()
	if err != nil {
		slog.Error("server", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "serve":
		return serve(ctx, getenv)
	case "migrate":
		return migrate(ctx, stdout, getenv)
	case "create-admin":
		return createAdmin(ctx, args[1:], stdin, stdout, getenv)
	default:
		return fmt.Errorf("perintah tidak dikenal %q\n%s", args[0], usage)
	}
}

func serve(ctx context.Context, getenv func(string) string) error {
	cfg, err := platform.LoadConfig(getenv)
	if err != nil {
		return err
	}
	if err := cfg.ValidateServe(); err != nil {
		return err
	}
	pool, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	storage, err := newStorage(cfg)
	if err != nil {
		return err
	}
	if err := storage.EnsureBucket(ctx); err != nil {
		return fmt.Errorf("ensure bucket: %w", err)
	}

	router, err := newRouter(cfg, pool, storage, file.NewClamAV(cfg.ClamAVAddr))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if trustProxyExposed(cfg) {
		slog.Warn("TRUST_PROXY=true while listening on a non-loopback address: make sure only the reverse proxy can reach this port, or X-Forwarded-For can bypass the per-IP login limit", "addr", cfg.ListenAddr)
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.ListenAddr, "origin", cfg.AppOrigin)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func migrate(ctx context.Context, stdout io.Writer, getenv func(string) string) error {
	cfg, err := platform.LoadConfig(getenv)
	if err != nil {
		return err
	}
	pool, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	applied, err := platform.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		_, err = fmt.Fprintln(stdout, "migrasi: tidak ada perubahan, database sudah terbaru")
		return err
	}
	for _, name := range applied {
		if _, err := fmt.Fprintf(stdout, "migrasi: %s diterapkan\n", name); err != nil {
			return err
		}
	}
	return nil
}

func createAdmin(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	fs := flag.NewFlagSet("create-admin", flag.ContinueOnError)
	name := fs.String("name", "", "nama admin")
	email := fs.String("email", "", "email admin")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("create-admin: %w", err)
	}
	if strings.TrimSpace(*name) == "" || strings.TrimSpace(*email) == "" {
		return errors.New("create-admin: -name dan -email wajib diisi")
	}
	plain, err := readAdminPassword(stdin, stdout, getenv)
	if err != nil {
		return err
	}

	cfg, err := platform.LoadConfig(getenv)
	if err != nil {
		return err
	}
	pool, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	svc, err := newServices(cfg, pool)
	if err != nil {
		return err
	}
	user, err := svc.org.CreateAdmin(ctx, *name, *email, plain)
	if errors.Is(err, org.ErrAdminExists) {
		return errors.New("create-admin: sudah ada admin aktif; kelola akun lewat aplikasi")
	}
	if err != nil {
		return fmt.Errorf("create-admin: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "admin dibuat: %s (%s)\n", user.Email, user.ID)
	return err
}

func readAdminPassword(stdin io.Reader, stdout io.Writer, getenv func(string) string) (string, error) {
	if v := getenv("ADMIN_PASSWORD"); v != "" {
		return v, nil
	}
	if _, err := fmt.Fprint(stdout, "Password admin (satu baris dari stdin): "); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password: %w", err)
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("create-admin: password kosong")
	}
	return line, nil
}
