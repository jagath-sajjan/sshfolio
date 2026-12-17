package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type logEvent struct {
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Repo      struct {
		Name string `json:"name"`
	} `json:"repo"`
	Payload struct {
		Commits []struct {
			Message string `json:"message"`
		} `json:"commits"`
		Action string `json:"action"`
	} `json:"payload"`
}

type logsCache struct {
	mu        sync.Mutex
	fetchedAt time.Time
	text      string
}

var ghLogsCache logsCache

func GitHubLogs() string {
	ghLogsCache.mu.Lock()
	defer ghLogsCache.mu.Unlock()
	if time.Since(ghLogsCache.fetchedAt) < 2*time.Minute && ghLogsCache.text != "" {
		return ghLogsCache.text
	}
	text, err := fetchGitHubLogs()
	if err != nil {
		if ghLogsCache.text != "" {
			return ghLogsCache.text + "\n  (showing cached logs; GitHub API unavailable)\n"
		}
		return "unable to fetch GitHub logs right now"
	}
	ghLogsCache.text = text
	ghLogsCache.fetchedAt = time.Now()
	return text
}

func fetchGitHubLogs() (string, error) {
	client := &http.Client{Timeout: 4 * time.Second}
	req, err := http.NewRequest("GET", "https://api.github.com/users/jagath-sajjan/events/public?per_page=30", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "sshfolio")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("github status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	var events []logEvent
	if err := json.Unmarshal(body, &events); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("\nRecent GitHub Activity (jagath-sajjan)\n\n")
	count := 0
	for _, ev := range events {
		line := formatEvent(ev)
		if line == "" {
			continue
		}
		b.WriteString("  " + line + "\n")
		count++
		if count >= 10 {
			break
		}
	}
	if count == 0 {
		b.WriteString("  No recent public activity found.\n")
	}
	b.WriteString("\n  Source: https://github.com/jagath-sajjan\n")
	return b.String(), nil
}

func formatEvent(ev logEvent) string {
	repo := ev.Repo.Name
	when := ev.CreatedAt.Format("2006-01-02")
	switch ev.Type {
	case "PushEvent":
		msg := ""
		if len(ev.Payload.Commits) > 0 {
			msg = firstLine(ev.Payload.Commits[len(ev.Payload.Commits)-1].Message)
		}
		if msg == "" {
			msg = fmt.Sprintf("%d commit(s)", len(ev.Payload.Commits))
		}
		return fmt.Sprintf("%s  push  %-28s  %s", when, trimRepo(repo), truncate(msg, 52))
	case "PullRequestEvent":
		return fmt.Sprintf("%s  pr    %-28s  %s", when, trimRepo(repo), ev.Payload.Action)
	case "IssuesEvent":
		return fmt.Sprintf("%s  issue %-28s  %s", when, trimRepo(repo), ev.Payload.Action)
	case "CreateEvent", "WatchEvent", "ForkEvent":
		action := strings.ToLower(strings.TrimSuffix(ev.Type, "Event"))
		return fmt.Sprintf("%s  %-5s %-28s", when, action, trimRepo(repo))
	default:
		return ""
	}
}

func trimRepo(s string) string {
	s = strings.TrimPrefix(s, "jagath-sajjan/")
	return truncate(s, 28)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}
