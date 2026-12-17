package commands

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jagath-sajjan/sshfolio/db"
)

var commandNames = []string{
	"help", "ls", "cat", "projects", "blog", "logs", "cv", "resume",
	"socials", "ssh", "weather", "whoami", "neofetch", "sudo hire-me",
	"clear", "exit", "unlock",
	// Admin commands (hidden from help)
	"admin", "admin-stats", "admin-list", "admin-flag", "admin-unflag", "admin-delete", "admin-cleanup",
}

func CommandNames() []string {
	out := make([]string, len(commandNames))
	copy(out, commandNames)
	return out
}

// getAdminSecret returns the admin secret from environment variable.
// For security, this should be set via ADMIN_SECRET env var, not hardcoded.
func getAdminSecret() string {
	secret := os.Getenv("ADMIN_SECRET")
	if secret == "" {
		// Fallback for backwards compatibility - REMOVE IN PRODUCTION
		// Set ADMIN_SECRET environment variable instead!
		return "CHANGE_ME_SET_ADMIN_SECRET_ENV_VAR"
	}
	return secret
}

var (
	unlockRateLimiter = struct {
		mu       sync.Mutex
		attempts map[string][]int64 // IP -> timestamps
	}{
		attempts: make(map[string][]int64),
	}
)

func Execute(cmd string) string {
	raw := strings.TrimSpace(cmd)
	lower := strings.ToLower(raw)

	switch {
	case lower == "help":
		return helpText()
	case lower == "ls":
		return "\nabout.txt\nprojects.txt\nskills.txt\ncontact.txt\nblogs.txt\ncv.txt\n"
	case lower == "cat" || strings.HasPrefix(lower, "cat "):
		return catCommand(raw)
	case lower == "projects":
		return ProjectsList()
	case strings.HasPrefix(lower, "projects "):
		return ProjectDetail(strings.TrimSpace(raw[len("projects "):]))
	case lower == "blog" || lower == "blogs":
		return Blogs()
	case lower == "logs":
		return GitHubLogs()
	case lower == "cv" || lower == "resume":
		return CV()
	case lower == "socials" || lower == "links":
		return Socials()
	case lower == "ssh":
		return SSHInfo()
	case lower == "weather":
		return Weather()
	case lower == "whoami":
		return Whoami()
	case lower == "neofetch":
		return Neofetch()
	case lower == "sudo hire-me":
		return HireMe()
	case strings.HasPrefix(lower, "unlock "):
		return unlockCommand(raw)
	case lower == "clear":
		return "__CLEAR__"
	case lower == "exit":
		return "__EXIT__"
	// Admin commands
	case lower == "admin":
		return adminHelp()
	case strings.HasPrefix(lower, "admin "):
		return adminCommand(raw)
	default:
		if lower == "" {
			return ""
		}
		return "command not found: " + lower + "\nType 'help' to see available commands."
	}
}

func helpText() string {
	return `
Commands

  help                 show this help
  ls                   list available files
  cat <file>           read a file (about, projects, skills, contact, blogs, cv)
  projects             list projects
  projects <name>      show project details
  blog                 public logs & articles
  logs                 recent GitHub activity
  cv                   resume / CV
  socials              links & contact
  ssh                  how to connect
  weather              Bengaluru weather
  whoami               quick identity
  neofetch             system card + live GitHub stats
  sudo hire-me         hire me
  unlock <passphrase>  solve the vault challenge
  clear                clear screen
  exit                 disconnect

Tip: Tab completes commands and file names.
`
}

func catCommand(raw string) string {
	parts := strings.Fields(raw)
	if len(parts) < 2 {
		return "usage: cat <file>\nAvailable: about, projects, skills, contact, blogs, cv"
	}
	name := strings.ToLower(parts[1])
	name = strings.TrimSuffix(name, ".txt")
	switch name {
	case "about":
		return readDataFile("data/about.txt")
	case "projects":
		return ProjectsList()
	case "skills":
		return readDataFile("data/skills.txt")
	case "contact":
		return readDataFile("data/contact.txt")
	case "blog", "blogs":
		return Blogs()
	case "cv", "resume":
		return CV()
	case ".vault", "vault":
		return vaultClue()
	default:
		return fmt.Sprintf("cat: %s: no such file\nAvailable: about, projects, skills, contact, blogs, cv", parts[1])
	}
}

func vaultClue() string {
	return `
vault.locked
decode: dG91cg==

first stamp lives in the projects file.
`
}

func readDataFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "unable to read file"
	}
	return "\n" + string(data) + "\n"
}

const (
	// SHA-256 of normalized passphrase "tourq7xn0ir4kv9r1ng3"
	expectedHash = "5578cd95e81d6cf1bf434d6cd8cdccad7799f846f5d9a3708c95b107d67868db"
)

// checkUnlockRateLimit checks if an IP has exceeded the unlock rate limit (3 per hour).
func checkUnlockRateLimit(ip string) bool {
	unlockRateLimiter.mu.Lock()
	defer unlockRateLimiter.mu.Unlock()

	now := time.Now().Unix()
	windowStart := now - 3600 // 1 hour

	attempts := unlockRateLimiter.attempts[ip]
	var recent []int64
	for _, t := range attempts {
		if t > windowStart {
			recent = append(recent, t)
		}
	}

	if len(recent) >= 3 {
		unlockRateLimiter.attempts[ip] = recent
		return false
	}

	recent = append(recent, now)
	unlockRateLimiter.attempts[ip] = recent
	return true
}

func unlockCommand(raw string) string {
	parts := strings.Fields(raw)
	if len(parts) < 2 {
		return "usage: unlock <passphrase>"
	}
	passphrase := strings.Join(parts[1:], " ")
	normalized := normalizePassphrase(passphrase)

	hash := sha256.Sum256([]byte(normalized))
	hashHex := hex.EncodeToString(hash[:])

	if hashHex != expectedHash {
		return "nope"
	}

	// Get client IP from environment (set by SSH server)
	clientIP := os.Getenv("SSH_CLIENT_IP")
	if clientIP == "" {
		clientIP = "unknown"
	}

	// Check rate limit
	if !checkUnlockRateLimit(clientIP) {
		return "rate limited: too many unlock attempts from your IP, try again in an hour"
	}

	// Passphrase correct - generate unique hash and persist to DB
	ctx := context.Background()
	solveHash, err := db.InsertSolve(ctx, clientIP)
	if err != nil {
		if strings.Contains(err.Error(), "rate limited") {
			return "rate limited: too many unlock attempts from your IP, try again later"
		}
		return "database error: unable to record solve"
	}

	return fmt.Sprintf(`

%s

copy this hash now, it will vanish when you leave.
go to ctf.jagath.work to submit the hash found.

`, solveHash)
}

func normalizePassphrase(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

// Admin command handlers

func adminHelp() string {
	return `
Admin Commands (requires secret)

  admin stats                    show database statistics
  admin list [status] [limit]    list recent solves (status: all|pending|redeemed|flagged)
  admin flag <hash> <reason>     flag a solve as suspicious
  admin unflag <hash>            remove flag from a solve
  admin delete <hash>            delete a solve record
  admin cleanup pending <hours>  delete pending solves older than N hours
  admin cleanup flagged          delete all flagged solves

Usage: admin <secret> <command> [args...]
Example: admin 1h84k55v9e stats
`
}

func adminCommand(raw string) string {
	parts := strings.Fields(raw)
	if len(parts) < 3 {
		return adminHelp()
	}

	secret := parts[1]
	if secret != getAdminSecret() {
		return "unauthorized: invalid admin secret"
	}

	subCmd := strings.ToLower(parts[2])
	ctx := context.Background()
	clientIP := os.Getenv("SSH_CLIENT_IP")
	if clientIP == "" {
		clientIP = "unknown"
	}

	switch subCmd {
	case "stats":
		return adminStats(ctx, clientIP)
	case "list":
		status := "all"
		limit := 50
		if len(parts) > 3 {
			status = parts[3]
		}
		if len(parts) > 4 {
			fmt.Sscanf(parts[4], "%d", &limit)
		}
		return adminList(ctx, status, limit)
	case "flag":
		if len(parts) < 5 {
			return "usage: admin <secret> flag <hash> <reason>"
		}
		hash := parts[3]
		reason := strings.Join(parts[4:], " ")
		return adminFlag(ctx, hash, reason, clientIP)
	case "unflag":
		if len(parts) < 4 {
			return "usage: admin <secret> unflag <hash>"
		}
		hash := parts[3]
		return adminUnflag(ctx, hash, clientIP)
	case "delete":
		if len(parts) < 4 {
			return "usage: admin <secret> delete <hash>"
		}
		hash := parts[3]
		return adminDelete(ctx, hash, clientIP)
	case "cleanup":
		if len(parts) < 4 {
			return "usage: admin <secret> cleanup <pending|flagged> [hours]"
		}
		target := parts[3]
		if target == "pending" {
			hours := 168 // default 1 week
			if len(parts) > 4 {
				fmt.Sscanf(parts[4], "%d", &hours)
			}
			return adminCleanupPending(ctx, hours, clientIP)
		} else if target == "flagged" {
			return adminCleanupFlagged(ctx, clientIP)
		}
		return "usage: admin <secret> cleanup <pending|flagged> [hours]"
	default:
		return "unknown admin command: " + subCmd + "\n" + adminHelp()
	}
}

func adminStats(ctx context.Context, adminIP string) string {
	stats, err := db.GetStats(ctx)
	if err != nil {
		return "error: " + err.Error()
	}

	return fmt.Sprintf(`
Database Statistics
━━━━━━━━━━━━━━━━━━━
Total solves:     %d
Redeemed:         %d
Pending:          %d
Flagged:          %d
Last 24 hours:    %d
`, stats["total"], stats["redeemed"], stats["pending"], stats["flagged"], stats["last_24h"])
}

func adminList(ctx context.Context, status string, limit int) string {
	solves, err := db.GetRecentSolves(ctx, limit, status, false)
	if err != nil {
		return "error: " + err.Error()
	}

	if len(solves) == 0 {
		return "No solves found."
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Recent Solves (showing %d, status=%s)\n", len(solves), status))
	b.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	b.WriteString(fmt.Sprintf("%-4s %-20s %-16s %-10s %-8s %s\n", "ID", "Name", "Hash", "Status", "Flagged", "IP"))
	b.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")

	for _, s := range solves {
		hashShort := s.Hash
		if len(hashShort) > 16 {
			hashShort = hashShort[:16] + "..."
		}
		flagStr := "no"
		if s.Flagged == 1 {
			flagStr = "YES"
		}
		ip := s.IP
		if ip == "" {
			ip = "unknown"
		}
		if len(ip) > 15 {
			ip = ip[:15]
		}
		name := s.Name
		if len(name) > 20 {
			name = name[:17] + "..."
		}
		b.WriteString(fmt.Sprintf("%-4d %-20s %-16s %-10s %-8s %s\n", s.ID, name, hashShort, s.Status, flagStr, ip))
	}

	return b.String()
}

func adminFlag(ctx context.Context, hash, reason, adminIP string) string {
	if len(hash) != 64 {
		return "error: invalid hash (must be 64 hex chars)"
	}
	if strings.TrimSpace(reason) == "" {
		return "error: reason required"
	}

	err := db.FlagSolve(ctx, hash, reason, adminIP)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("Flagged hash %s... with reason: %s", hash[:16], reason)
}

func adminUnflag(ctx context.Context, hash, adminIP string) string {
	if len(hash) != 64 {
		return "error: invalid hash (must be 64 hex chars)"
	}

	err := db.UnflagSolve(ctx, hash, adminIP)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("Unflagged hash %s...", hash[:16])
}

func adminDelete(ctx context.Context, hash, adminIP string) string {
	if len(hash) != 64 {
		return "error: invalid hash (must be 64 hex chars)"
	}

	err := db.DeleteSolve(ctx, hash, adminIP)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("Deleted hash %s...", hash[:16])
}

func adminCleanupPending(ctx context.Context, hours int, adminIP string) string {
	deleted, err := db.BulkDeletePendingOlderThan(ctx, hours, adminIP)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("Deleted %d pending solves older than %d hours", deleted, hours)
}

func adminCleanupFlagged(ctx context.Context, adminIP string) string {
	deleted, err := db.BulkDeleteFlagged(ctx, adminIP)
	if err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("Deleted %d flagged solves", deleted)
}

