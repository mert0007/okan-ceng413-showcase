package main

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type PageData struct {
	Lang             string
	Path             string
	Title            string
	Disclaimer       string
	AIConfigured     bool
	MailConfigured   bool
	AuthConfigured   bool
	AuthURL          string
	AuthPath         string
	LoggedIn         bool
	LinkedComponents map[string]bool
	ChatReply        string
	MailStatus       string
}

var pageTmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>{{.Title}} — Okan CENG413 Showcase</title>
  <link rel="stylesheet" href="/static/css/app.css">
</head>
<body>
  <header class="hdr">
    <div class="hdr-inner">
      <a class="brand" href="/">
        <svg class="seal" viewBox="0 0 64 64" aria-hidden="true">
          <circle cx="32" cy="32" r="29" fill="none" stroke="#fff" stroke-width="2.5"/>
          <rect x="16" y="20" width="6" height="24" fill="#fff"/>
          <rect x="29" y="16" width="6" height="32" fill="#c8102e"/>
          <rect x="42" y="20" width="6" height="24" fill="#fff"/>
        </svg>
        <span>Okan CENG413</span>
      </a>
      <nav class="main-nav">
        <a href="/">Ana Sayfa</a>
        <a href="/chat">Chat</a>
        <a href="/mail">Mail</a>
        <a href="/app">App</a>
      </nav>
      <nav class="sec-nav">
        <a href="?lang=tr">TR</a>
        <a href="?lang=en">EN</a>
        <a href="/login">Login</a>
        <a href="/logout">Logout</a>
      </nav>
    </div>
  </header>
  <div class="faculty-strip">Bilgisayar Mühendisliği / Computer Engineering — Faculty PCB Showcase</div>
  <main class="wrap">
    {{if eq .Path "/"}}
      <section class="hero">
        <h1>Okan Üniversitesi Bilgisayar Mühendisliği</h1>
        <p>Resmi olmayan öğrenci vitrini — Faculty PCB Showcase</p>
        <svg class="pcb" viewBox="0 0 800 180" aria-label="PCB">
          <rect width="800" height="180" rx="10" fill="#0c1b2a"/>
          <path d="M40 50 H260 L300 90 H520 L560 50 H760" stroke="#c8102e" stroke-width="3" fill="none"/>
          <path d="M40 130 H220 L260 90" stroke="#5b8fb9" stroke-width="3" fill="none"/>
          <rect x="340" y="55" width="120" height="70" rx="6" fill="#162d47" stroke="#fff"/>
          <text x="400" y="96" fill="#fff" text-anchor="middle" font-size="18">PCB-413</text>
        </svg>
      </section>
      <section class="console">
        <div class="line">[OK] boot: net/http stdlib ready</div>
        <div class="line">[OK] probes: /healthz and /readyz registered</div>
        <div class="line">[INFO] lang: {{.Lang}} | sso: {{if .AuthConfigured}}enabled{{else}}skipped{{end}}</div>
      </section>
    {{else if eq .Path "/chat"}}
      <h1>AI Chat</h1>
      {{if .AIConfigured}}
        <form method="post"><input name="prompt" placeholder="Mesaj yaz..."><button type="submit">Gönder</button></form>
        {{if .ChatReply}}<p>{{.ChatReply}}</p>{{end}}
      {{else}}
        <p>AI not configured</p>
      {{end}}
    {{else if eq .Path "/mail"}}
      <h1>Contact / Mail</h1>
      {{if .MailConfigured}}
        <form method="post"><input name="email" placeholder="E-posta"><button type="submit">Gönder</button></form>
        {{if .MailStatus}}<p>{{.MailStatus}}</p>{{end}}
      {{else}}
        <fieldset disabled><legend>Disabled</legend><input placeholder="VK_MAIL_* missing"><button>Gönder</button></fieldset>
      {{end}}
    {{else if eq .Path "/app"}}
      <h1>App Control Panel</h1>
      <ul>
        {{range $k, $v := .LinkedComponents}}
          <li>{{$k}}: {{if $v}}configured{{else}}missing{{end}}</li>
        {{end}}
      </ul>
    {{else}}
      <h1>{{.Title}}</h1>
      <p>SSO active only when VK_AUTH_URL and VK_AUTH_PATH are set.</p>
    {{end}}
  </main>
  <footer class="ftr">{{.Disclaimer}}</footer>
</body>
</html>`))

func main() {
	port := envOrDefault("PORT", "8080")
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	authURL := strings.TrimSpace(os.Getenv("VK_AUTH_URL"))
	authPath := strings.TrimSpace(os.Getenv("VK_AUTH_PATH"))
	authEnabled := authURL != "" && authPath != ""

	appMux := http.NewServeMux()
	appMux.HandleFunc("/", handlePage("Home"))
	appMux.HandleFunc("/chat", handleChat)
	appMux.HandleFunc("/mail", handleMail)
	appMux.HandleFunc("/app", handleApp)
	appMux.HandleFunc("/login", handleLogin(authEnabled, authURL, authPath))
	appMux.HandleFunc("/logout", handleLogout(authEnabled))

	if authEnabled {
		mux.Handle("/", authMiddleware(authURL, authPath, appMux))
	} else {
		mux.Handle("/", appMux)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	select {
	case sig := <-sigCh:
		log.Printf("received %s, shutting down gracefully", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	}
}

func resolveLang(w http.ResponseWriter, r *http.Request) string {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
	if q == "en" || q == "tr" {
		http.SetCookie(w, &http.Cookie{Name: "lang", Value: q, Path: "/", MaxAge: 86400 * 30, SameSite: http.SameSiteLaxMode})
		return q
	}
	if c, err := r.Cookie("lang"); err == nil {
		v := strings.ToLower(strings.TrimSpace(c.Value))
		if v == "en" || v == "tr" {
			return v
		}
	}
	return "tr"
}

func authMiddleware(authURL, authPath string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" || r.URL.Path == "/logout" || strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie("vk_session"); err != nil || strings.TrimSpace(c.Value) == "" {
			target := strings.TrimRight(authURL, "/") + "/" + strings.TrimLeft(authPath, "/")
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handleLogin(enabled bool, authURL, authPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lang := resolveLang(w, r)
		if !enabled {
			render(w, buildData(lang, "/login", "SSO Disabled", false, authURL, authPath, false))
			return
		}
		target := strings.Trim
