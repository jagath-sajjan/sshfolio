package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type ghEvent struct {
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Repo      struct {
		Name string `json:"name"`
	} `json:"repo"`
	Payload struct {
		Commits []struct {
			SHA string `json:"sha"`
		} `json:"commits"`
	} `json:"payload"`
}

type ghRepo struct {
	Language string `json:"language"`
	Fork     bool   `json:"fork"`
	PushedAt string `json:"pushed_at"`
}

type ghCache struct {
	mu        sync.Mutex
	fetchedAt time.Time
	summary   string
}

var githubStatsCache ghCache

func GitHubStats() string {
	githubStatsCache.mu.Lock()
	defer githubStatsCache.mu.Unlock()
	if time.Since(githubStatsCache.fetchedAt) < 10*time.Minute && githubStatsCache.summary != "" {
		return githubStatsCache.summary
	}
	s, err := fetchGitHubStats()
	if err != nil {
		if githubStatsCache.summary != "" {
			return githubStatsCache.summary + " (cached)"
		}
		return "unavailable"
	}
	githubStatsCache.summary = s
	githubStatsCache.fetchedAt = time.Now()
	return s
}

func fetchGitHubStats() (string, error) {
	client := &http.Client{Timeout: 4 * time.Second}

	commitCount, recentRepo, err := fetchRecentCommits(client)
	if err != nil {
		return "", err
	}
	topLangs, topRepos, _ := fetchRepoStats(client)

	parts := []string{fmt.Sprintf("%d commits/90d", commitCount)}
	if len(topLangs) > 0 {
		parts = append(parts, "langs: "+strings.Join(topLangs, ", "))
	}
	if len(topRepos) > 0 {
		parts = append(parts, "active: "+strings.Join(topRepos, ", "))
	}
	if recentRepo != "" {
		parts = append(parts, "latest: "+recentRepo)
	}
	return strings.Join(parts, " | "), nil
}

func fetchRecentCommits(client *http.Client) (int, string, error) {
	req, err := http.NewRequest("GET", "https://api.github.com/users/jagath-sajjan/events/public?per_page=100", nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "sshfolio")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, "", fmt.Errorf("github status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return 0, "", err
	}
	var events []ghEvent
	if err := json.Unmarshal(body, &events); err != nil {
		return 0, "", err
	}
	cutoff := time.Now().Add(-90 * 24 * time.Hour)
	count := 0
	recentRepo := ""
	for _, ev := range events {
		if ev.Type != "PushEvent" || ev.CreatedAt.Before(cutoff) {
			continue
		}
		c := len(ev.Payload.Commits)
		if c == 0 {
			c = 1
		}
		count += c
		if recentRepo == "" {
			recentRepo = ev.Repo.Name
		}
	}
	return count, recentRepo, nil
}

func fetchRepoStats(client *http.Client) ([]string, []string, error) {
	req, err := http.NewRequest("GET", "https://api.github.com/users/jagath-sajjan/repos?per_page=100&sort=pushed", nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "sshfolio")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, nil, fmt.Errorf("github status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, nil, err
	}
	var repos []struct {
		Name     string `json:"name"`
		Language string `json:"language"`
		Fork     bool   `json:"fork"`
	}
	if err := json.Unmarshal(body, &repos); err != nil {
		return nil, nil, err
	}
	langCount := map[string]int{}
	var active []string
	for _, r := range repos {
		if r.Fork {
			continue
		}
		if r.Language != "" {
			langCount[r.Language]++
		}
		if len(active) < 3 {
			active = append(active, r.Name)
		}
	}
	type kv struct {
		k string
		v int
	}
	var kvs []kv
	for k, v := range langCount {
		kvs = append(kvs, kv{k, v})
	}
	sort.Slice(kvs, func(i, j int) bool { return kvs[i].v > kvs[j].v })
	var langs []string
	for i, kv := range kvs {
		if i >= 4 {
			break
		}
		langs = append(langs, kv.k)
	}
	return langs, active, nil
}
