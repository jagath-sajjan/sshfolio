package commands

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

func Neofetch() string {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	currentTime := now.Format("03:04:05 PM IST")
	gh := GitHubStats()

	return fmt.Sprintf(`
[38;5;205m     ██╗ █████╗  ██████╗  █████╗ ████████╗██╗  ██╗[0m
[38;5;205m     ██║██╔══██╗██╔════╝ ██╔══██╗╚══██╔══╝██║  ██║[0m
[38;5;205m     ██║███████║██║  ███╗███████║   ██║   ███████║[0m
[38;5;205m██   ██║██╔══██║██║   ██║██╔══██║   ██║   ██╔══██║[0m
[38;5;205m╚█████╔╝██║  ██║╚██████╔╝██║  ██║   ██║   ██║  ██║[0m
[38;5;205m ╚════╝ ╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═╝   ╚═╝   ╚═╝  ╚═╝[0m

[38;5;205mjagath[0m@[38;5;218mportfolio[0m
──────────────────────────────────────────────────────

[38;5;205mOS[0m:          JagathOS v1.0
[38;5;205mHost[0m:        Azure B2ats_v2 · Central India
[38;5;205mKernel[0m:      sshfolio
[38;5;205mUptime[0m:      forever
[38;5;205mShell[0m:       jagath-shell
[38;5;205mTerminal[0m:    ssh -p 22097 ssh.jagath.work
[38;5;205mTheme[0m:       Pink Noir
[38;5;205mLocation[0m:    Bengaluru
[38;5;205mDeveloper[0m:   Jagath Sajjan
[38;5;205mTime[0m:        %s
[38;5;205mGitHub[0m:      %s
[38;5;205mVaultStamp4[0m:     kv9

[38;5;205m███[0m  [38;5;212m███[0m  [38;5;218m███[0m  [38;5;225m███[0m

identity check.
`, currentTime, gh)
}

func Whoami() string {
	gh := GitHubStats()
	return fmt.Sprintf("jagath — Red Teamer / B.Tech Cyber @ DSU Bengaluru\nGitHub: %s\nstamp5: r1ng3\norder: vault, projects, blog, neofetch, whoami. then unlock.\n", gh)
}

func Weather() string {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest("GET", "https://wttr.in/Bengaluru?format=v2", nil)
	if err != nil {
		return "failed to create request"
	}
	req.Header.Set("User-Agent", "curl")
	resp, err := client.Do(req)
	if err != nil {
		return "failed to fetch weather"
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "failed to read weather"
	}
	return string(body)
}
