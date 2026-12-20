package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"fbMessages/internal/controller"
	"fbMessages/internal/model"
	"fbMessages/internal/view"
)

const (
	defaultAddr     = "127.0.0.1:8080"
	idleTimeout     = 10 * time.Second
	shutdownTimeout = 3 * time.Second
)

func main() {
	workDir, err := os.Getwd()
	if err != nil {
		log.Fatal("Töökausta lugemine ebaõnnestus:", err)
	}

	execDir := ""
	if execPath, execErr := os.Executable(); execErr == nil {
		execDir = filepath.Dir(execPath)
	}

	candidates := []string{workDir, execDir}
	if len(os.Args) > 1 && os.Args[1] != "" {
		candidates = append([]string{os.Args[1]}, candidates...)
	}

	store := model.NewAutoStore(workDir, candidates...)
	defer store.Close()

	renderer, err := view.NewRenderer()
	if err != nil {
		log.Fatal("Vaate laadimine ebaõnnestus:", err)
	}

	ln, err := listenLocal(defaultAddr)
	if err != nil {
		log.Fatal("Pordi avamine ebaõnnestus:", err)
	}
	appURL := "http://" + ln.Addr().String()

	var srv *http.Server
	var shutdownOnce sync.Once
	shutdown := func(reason string) {
		shutdownOnce.Do(func() {
			log.Println(reason)
			ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				log.Println("Sulgemise viga:", err)
			}
		})
	}

	watchdog := NewIdleWatchdog(idleTimeout, func() {
		shutdown("Jõudeaeg möödas, sulgen serveri...")
	})
	defer watchdog.Stop()

	ctrl := controller.New(store, renderer, watchdog.Touch)
	srv = &http.Server{
		Handler:           ctrl.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	go func() {
		<-sigCtx.Done()
		shutdown("Katkestussignaal saadud, sulgen serveri...")
	}()

	go func() {
		if err := openBrowser(appURL); err != nil {
			log.Println("Brauserit ei õnnestunud avada:", err)
		}
	}()

	log.Println("Kuulan aadressil", appURL)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	log.Println("Rakendus lõpetas.")
}

func listenLocal(preferredAddr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", preferredAddr)
	if err == nil {
		return ln, nil
	}
	// Fallback to an OS-assigned localhost port if the default port is busy.
	return net.Listen("tcp", "127.0.0.1:0")
}
