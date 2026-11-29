// Command filmkvall runs the web app.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"filmkvall/internal/config"
	"filmkvall/internal/db"
	"filmkvall/internal/server"
)

func main() {
	health := flag.Bool("healthcheck", false, "check that the server on $PORT answers, then exit")
	flag.Parse()
	cfg := config.Load()
	if *health {
		c := http.Client{Timeout: 3 * time.Second}
		resp, err := c.Get("http://127.0.0.1:" + cfg.Port + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("config: %v", err)
	}
	for _, k := range config.Deprecated() {
		log.Printf("note: %s is no longer used and is ignored; accounts are created at /registrera or in /admin", k)
	}
	if cfg.PublicURL == "" {
		log.Printf("warning: PUBLIC_URL is not set; invite links and QR codes use the host of each request")
	}
	if cfg.TMDBAPIKey == "" {
		log.Printf("warning: TMDB_API_KEY is not set; search will not work")
	}
	if cfg.MDBListKey == "" {
		log.Printf("note: MDBLIST_API_KEY is not set; ratings are skipped")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}
	database, err := db.Open(cfg.DBPath())
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()

	srv, err := server.New(cfg, database)
	if err != nil {
		log.Fatalf("server: %v", err)
	}
	if n, err := srv.Auth.CountUsers(context.Background()); err == nil && n == 0 &&
		cfg.Signup != config.SignupOpen && (cfg.AdminUsername == "" || cfg.AdminPassword == "") {
		log.Printf("warning: no accounts yet, SIGNUP=%s and no admin login: nobody can sign up. Set ADMIN_USERNAME/ADMIN_PASSWORD or SIGNUP=open", cfg.Signup)
	}
	log.Printf("login: AUTH_MODE=%s, SIGNUP=%s", cfg.AuthMode, cfg.Signup)

	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("%s listening on :%s (data: %s)", config.AppName, cfg.Port, cfg.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
