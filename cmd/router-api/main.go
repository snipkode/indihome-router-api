// Command router-api serves a local REST API + web dashboard for an IndiHome
// Huawei ONT, and provides a `probe` helper to check which endpoints a
// particular firmware exposes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"indihome-router-api/internal/api"
	"indihome-router-api/internal/config"
	"indihome-router-api/internal/huawei"
)

func main() {
	log.SetFlags(log.LstdFlags)
	if len(os.Args) > 1 && os.Args[1] == "probe" {
		runProbe(os.Args[2:])
		return
	}
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if args[0] == "serve" {
			args = args[1:]
		} else {
			fmt.Fprintf(os.Stderr, "perintah tidak dikenal: %s\n\n", args[0])
			usage()
			os.Exit(2)
		}
	}
	runServe(args)
}

func usage() {
	fmt.Fprintf(os.Stderr, `Pemakaian:
  router-api [serve] [-listen 127.0.0.1:8787]   jalankan API + dashboard web
  router-api probe                               cek endpoint router (butuh kredensial di env/.env)

Konfigurasi lewat environment atau file .env (lihat .env.example).
`)
}

func isLoopbackListen(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfg := config.Load()
	listenDefault := cfg.ListenAddr
	listen := fs.String("listen", listenDefault, "alamat listen HTTP (default 127.0.0.1:8787)")
	demo := fs.Bool("demo", cfg.Demo, "jalankan dengan data demo tanpa menghubungi router")
	_ = fs.Parse(args)

	cfg.ListenAddr = strings.TrimSpace(*listen)
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = listenDefault
	}

	if cfg.APIKey != "" {
		_ = os.Setenv("API_KEY", cfg.APIKey)
	}

	var backend api.Backend
	var routerURL string
	if *demo {
		backend = api.NewDemoBackend()
		routerURL = cfg.RouterURL
		log.Printf("Mode DEMO aktif: data palsu, tidak ada koneksi ke router.")
	} else {
		client, err := huawei.NewClient(cfg.RouterURL, cfg.Language, cfg.Timeout)
		if err != nil {
			log.Fatalf("konfigurasi router tidak valid: %v", err)
		}
		if cfg.HasCredentials() {
			client.SetCredentials(cfg.Username, cfg.PasswordB64)
			log.Printf("Kredensial dari environment/.env ditemukan untuk user %q; login otomatis saat data pertama diminta.", cfg.Username)
		} else {
			log.Printf("Belum ada kredensial router di environment/.env. Login lewat halaman web di browser.")
		}
		backend = client
		routerURL = cfg.RouterURL
	}

	srv := api.New(backend, routerURL, *demo)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	if !isLoopbackListen(cfg.ListenAddr) {
		log.Printf("PERINGATAN: server mendengarkan di %s (bukan loopback). Siapa pun di jaringan yang bisa mengakses alamat ini dapat memakai sesi router Anda. Gunakan hanya di jaringan tepercaya.", cfg.ListenAddr)
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		log.Fatalf("gagal mendengarkan di %s: %v", cfg.ListenAddr, err)
	}
	shown := cfg.ListenAddr
	if host, port, err := net.SplitHostPort(cfg.ListenAddr); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
		shown = "127.0.0.1:" + port
	}
	log.Printf("Dashboard & API berjalan di http://%s  (router: %s, demo=%v)", shown, routerURL, *demo)
	log.Printf("Tekan Ctrl+C untuk berhenti.")

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
		log.Printf("Menghentikan server...")
	case err := <-errCh:
		log.Fatalf("server berhenti karena error: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

// probePages lists candidate firmware paths for exploratory QA. Each entry is
// only GET-read; nothing is modified.
var probePages = []string{
	"/html/ssmp/deviceinfo/deviceinfo.asp",
	"/html/amp/opticinfo/opticinfo.asp",
	"/html/ssmp/opticinfo/opticinfo.asp",
	"/html/bbsp/common/wan_list_cache_wan.asp",
	"/html/bbsp/common/getwanlist.asp",
	"/html/bbsp/common/ontstate.asp",
	"/html/bbsp/macfilter/macfilter.asp",
	"/html/bbsp/userdevinfo/getuserdevinfo.asp",
	"/html/bbsp/common/GetLanUserDevInfo.asp",
	"/html/amp/common/wlan_list.asp",
	"/html/amp/wlaninfo/wlaninfo.asp",
	"/html/amp/wlaninfo/getassociateddeviceinfo.asp",
	"/CustomApp/mainpage.asp",
}

func runProbe(args []string) {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	cfg := config.Load()
	full := fs.Bool("full", false, "cetak cuplikan halaman lebih banyak")
	_ = fs.Parse(args)
	if !cfg.HasCredentials() {
		fmt.Fprintln(os.Stderr, "probe butuh kredensial: set ROUTER_USERNAME & ROUTER_PASSWORD (atau ROUTER_PASSWORD_B64) di environment/.env.")
		os.Exit(2)
	}
	client, err := huawei.NewClient(cfg.RouterURL, cfg.Language, cfg.Timeout)
	if err != nil {
		log.Fatalf("konfigurasi router tidak valid: %v", err)
	}
	log.Printf("Probe ke %s sebagai %q (satu percobaan login, tanpa retry otomatis)...", cfg.RouterURL, cfg.Username)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := client.Login(ctx, cfg.Username, cfg.PasswordB64); err != nil {
		cancel()
		fmt.Fprintf(os.Stderr, "LOGIN GAGAL: %v\n", err)
		if le := (*huawei.LoginError)(nil); errors.As(err, &le) && le.IsLoginPage {
			fmt.Fprintln(os.Stderr, "Router menampilkan halaman login lagi. Jangan langsung coba berulang: router mengunci halaman admin setelah 3 kegagalan.")
		}
		os.Exit(1)
	}
	cancel()
	log.Printf("Login berhasil (sesi lokal tersimpan di memori).")

	for _, p := range probePages {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		body, err := client.Raw(ctx, p)
		cancel()
		if err != nil {
			var he *huawei.HTTPError
			if errors.As(err, &he) {
				fmt.Printf("%-58s HTTP %d (%d bytes)\n", p, he.Status, len(he.Snippet))
			} else {
				fmt.Printf("%-58s ERROR %v\n", p, err)
			}
			continue
		}
		preview := strings.Join(strings.Fields(string(body)), " ")
		max := 140
		if *full {
			max = 400
		}
		runes := []rune(preview)
		if len(runes) > max {
			preview = string(runes[:max]) + "…"
		}
		fmt.Printf("%-58s HTTP 200 (%d bytes) %s\n", p, len(body), preview)
	}
	fmt.Println("\nSaran: setelah probe, jalankan `router-api serve`, buka dashboard, dan cek panel yang datanya kosong.")
}
