package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed webcam.html
var page string

// webcam takes one short recording from the browser on this machine.
func webcam(ctx context.Context, t *tracker) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	origin := "http://" + listener.Addr().String()
	view := template.Must(template.New("webcam").Parse(page))
	fmt.Println("Open", origin, "and click the material to record.")
	done := make(chan error, 1)
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		_ = view.Execute(w, struct{ Size, Frames, Delay int }{t.size, cycle, delay * 10})
	})
	mux.HandleFunc("POST /frame", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != origin {
			http.Error(w, "local preview only", http.StatusForbidden)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if len(t.animation.Image) >= cycle {
			http.Error(w, "recording complete", http.StatusConflict)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		cfg, decodeErr := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || decodeErr != nil || cfg.Width != 320 || cfg.Height != 240 {
			http.Error(w, "expected a 320 by 240 PNG", http.StatusBadRequest)
			return
		}
		if t.previous == nil {
			t.seed, err = parseSeed(r.URL.Query().Get("seed"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		if err := t.add(r.Context(), bytes.NewReader(data)); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			done <- err
			return
		}
		w.Header().Set("Content-Type", "image/png")
		n := len(t.animation.Image)
		err = png.Encode(w, t.animation.Image[n-1])
		if err != nil || n == cycle {
			done <- err
		}
	})
	server := &http.Server{Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			done <- err
		}
	}()
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	return errors.Join(err, server.Shutdown(context.Background()))
}
