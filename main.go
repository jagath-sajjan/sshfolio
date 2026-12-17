package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	terminal "golang.org/x/term"

	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	"github.com/charmbracelet/wish/activeterm"
	"github.com/charmbracelet/wish/logging"
	"github.com/charmbracelet/wish/ratelimiter"

	"github.com/jagath-sajjan/sshfolio/boot"
	"github.com/jagath-sajjan/sshfolio/commands"
	"github.com/jagath-sajjan/sshfolio/db"
	"github.com/jagath-sajjan/sshfolio/ui"
)

func sessionHandler(s ssh.Session) {
	commands.TrackConnection()
	addr := s.RemoteAddr().String()
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	// Set client IP for rate limiting in commands
	os.Setenv("SSH_CLIENT_IP", host)
	
	log.Printf("session open user=%q remote=%s", s.User(), addr)
	defer log.Printf("session close remote=%s metrics=%s", addr, commands.MetricsSummary())

	model := ui.NewModel()
	boot.Boot(s)

	term := terminal.NewTerminal(s, ui.Prompt())
	term.AutoCompleteCallback = autocomplete

	for {
		input, err := term.ReadLine()
		if err != nil {
			return
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		model.AddHistory(input)
		commands.TrackCommand(input)
		log.Printf("cmd remote=%s cmd=%q", addr, truncateForLog(input, 120))

		response := commands.Execute(input)
		switch response {
		case "__CLEAR__":
			model.ClearHistory()
			fmt.Fprint(s, "\033[2J\033[H")
			continue
		case "__EXIT__":
			fmt.Fprint(s, "\nbye.\n\n")
			return
		case "":
			continue
		}

		if strings.HasPrefix(response, "command not found") {
			ui.RenderError(s, response)
		} else {
			ui.RenderOutput(s, response)
		}
	}
}

func autocomplete(line string, pos int, key rune) (string, int, bool) {
	if key != '\t' {
		return "", 0, false
	}
	// Only complete the token being edited at cursor.
	left := line[:pos]
	right := line[pos:]
	fields := strings.Fields(left)
	if len(fields) == 0 {
		return line, pos, false
	}

	// Completing first word (command).
	if len(fields) == 1 && !strings.HasSuffix(left, " ") {
		prefix := fields[0]
		matches := filterPrefix(commands.CommandNames(), prefix)
		if len(matches) == 1 {
			newLine := matches[0] + " " + right
			return newLine, len(matches[0]) + 1, true
		}
		if len(matches) > 1 {
			common := commonPrefix(matches)
			if len(common) > len(prefix) {
				newLine := common + right
				return newLine, len(common), true
			}
		}
		return line, pos, false
	}

	// Completing second word for cat/projects.
	cmd := strings.ToLower(fields[0])
	var candidates []string
	switch cmd {
	case "cat":
		candidates = []string{"about", "projects", "skills", "contact", "blogs", "cv"}
	case "projects":
		candidates = []string{"crap", "Torrent67", "QuanSim", "sshfolio", "CaleoX"}
	default:
		return line, pos, false
	}

	word := ""
	if !strings.HasSuffix(left, " ") {
		word = fields[len(fields)-1]
	}
	matches := filterPrefix(candidates, word)
	if len(matches) == 1 {
		before := strings.TrimRightFunc(left, func(r rune) bool { return r != ' ' })
		newLine := before + matches[0] + " " + right
		return newLine, len(before) + len(matches[0]) + 1, true
	}
	if len(matches) > 1 {
		common := commonPrefix(matches)
		if len(common) > len(word) {
			before := strings.TrimRightFunc(left, func(r rune) bool { return r != ' ' })
			newLine := before + common + right
			return newLine, len(before) + len(common), true
		}
	}
	return line, pos, false
}

func filterPrefix(candidates []string, prefix string) []string {
	p := strings.ToLower(prefix)
	var out []string
	for _, c := range candidates {
		if strings.HasPrefix(strings.ToLower(c), p) {
			out = append(out, c)
		}
	}
	return out
}

func commonPrefix(items []string) string {
	if len(items) == 0 {
		return ""
	}
	p := items[0]
	for _, it := range items[1:] {
		for !strings.HasPrefix(strings.ToLower(it), strings.ToLower(p)) {
			if p == "" {
				return ""
			}
			p = p[:len(p)-1]
		}
	}
	return p
}

func truncateForLog(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

type connLimiter struct {
	mu     sync.Mutex
	counts map[string]int
	max    int
}

func newConnLimiter(max int) *connLimiter {
	return &connLimiter{counts: map[string]int{}, max: max}
}

func (l *connLimiter) Middleware() wish.Middleware {
	return func(next ssh.Handler) ssh.Handler {
		return func(s ssh.Session) {
			host, _, err := net.SplitHostPort(s.RemoteAddr().String())
			if err != nil {
				host = s.RemoteAddr().String()
			}
			l.mu.Lock()
			if l.counts[host] >= l.max {
				l.mu.Unlock()
				fmt.Fprintln(s, "too many concurrent connections from your IP, try again shortly")
				_ = s.Close()
				return
			}
			l.counts[host]++
			l.mu.Unlock()
			defer func() {
				l.mu.Lock()
				l.counts[host]--
				if l.counts[host] <= 0 {
					delete(l.counts, host)
				}
				l.mu.Unlock()
			}()
			next(s)
		}
	}
}

func startHealthServer() {
	addr := "127.0.0.1:8080"
	if v := os.Getenv("HEALTH_ADDR"); v != "" {
		addr = v
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n" + commands.MetricsSummary() + "\n"))
	})
	go func() {
		log.Printf("health listening on %s", addr)
		if err := http.ListenAndServe(addr, mux); err != nil {
			log.Printf("health server error: %v", err)
		}
	}()
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "22097"
	}

	// Initialize database
	if err := db.Init(); err != nil {
		log.Printf("WARNING: database initialization failed: %v", err)
	} else {
		log.Println("Database initialized")
		defer db.Close()
	}

	startHealthServer()
	limiter := newConnLimiter(4)

	server, err := wish.NewServer(
		wish.WithAddress("0.0.0.0:"+port),
		wish.WithHostKeyPath(".ssh/id_ed25519"),
		wish.WithIdleTimeout(10*time.Minute),
		wish.WithMaxTimeout(2*time.Hour),
		wish.WithPublicKeyAuth(func(ctx ssh.Context, key ssh.PublicKey) bool { return true }),
		wish.WithPasswordAuth(func(ctx ssh.Context, password string) bool { return true }),
		wish.WithMiddleware(
			ratelimiter.Middleware(ratelimiter.NewRateLimiter(2, 10, 1000)), // 2 conn/s, burst 10, per source tracked
			limiter.Middleware(),
			activeterm.Middleware(),
			logging.Middleware(),
			func(next ssh.Handler) ssh.Handler {
				return func(s ssh.Session) {
					sessionHandler(s)
				}
			},
		),
	)
	if err != nil {
		log.Fatalln(err)
	}

	log.Println("JagathOS SSH running on port", port)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalln(err)
	}
}
