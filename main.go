package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type config struct {
	secret          string
	dockerImage     string
	dockerContainer string
	port            string
}

func loadConfig() (config, error) {
	cfg := config{
		secret:          os.Getenv("WEBHOOK_SECRET"),
		dockerImage:     os.Getenv("DOCKER_IMAGE"),
		dockerContainer: os.Getenv("DOCKER_CONTAINER"),
		port:            os.Getenv("PORT"),
	}
	if cfg.port == "" {
		cfg.port = "8080"
	}

	var missing []string
	if cfg.secret == "" {
		missing = append(missing, "WEBHOOK_SECRET")
	}
	if cfg.dockerImage == "" {
		missing = append(missing, "DOCKER_IMAGE")
	}
	if cfg.dockerContainer == "" {
		missing = append(missing, "DOCKER_CONTAINER")
	}
	if len(missing) > 0 {
		return cfg, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /update_container", authMiddleware(cfg.secret, webhookHandler(cfg)))

	srv := &http.Server{
		Addr:         ":" + cfg.port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 5 * time.Minute, // pulling images can be slow
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("listening on :%s  container=%s  image=%s", cfg.port, cfg.dockerContainer, cfg.dockerImage)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}

func authMiddleware(secret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		token, found := strings.CutPrefix(authHeader, "Bearer ")
		if !found || token != secret {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func webhookHandler(cfg config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Printf("webhook triggered: image=%s container=%s", cfg.dockerImage, cfg.dockerContainer)

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()

		if err := RedeployContainer(ctx, cfg.dockerImage, cfg.dockerContainer); err != nil {
			log.Printf("redeploy error: %v", err)
			http.Error(w, fmt.Sprintf("redeploy failed: %v", err), http.StatusInternalServerError)
			return
		}

		log.Printf("redeploy complete: container=%s", cfg.dockerContainer)
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "redeployed %s\n", cfg.dockerContainer)
	}
}
