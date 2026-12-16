package commands

import (
	"fmt"
	"os"
	"strings"
)

func CV() string {
	data, err := os.ReadFile("data/cv.txt")
	if err != nil {
		return "cv unavailable"
	}
	return "\n" + string(data) + "\n"
}

func Blogs() string {
	data, err := os.ReadFile("data/blogs.txt")
	if err != nil {
		return "no blogs found"
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var b strings.Builder
	b.WriteString("\nPublic Logs & Articles\n\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}
		title, date, desc, link := parts[0], parts[1], parts[2], parts[3]
		fmt.Fprintf(&b, "  %s  [%s]\n", title, date)
		fmt.Fprintf(&b, "  %s\n  %s\n\n", desc, link)
	}
	b.WriteString("  signals live in the system card.\n")
	b.WriteString("  All blogs: https://jagath.work/blogs/index.html\n")
	return b.String()
}

func Socials() string {
	return `
Socials / Links

  Web:     https://jagath.work/
  Meet:    https://meets.jagath.work/
  Mail:    hire@jagath.work
  GitHub:  https://github.com/jagath-sajjan
  Discord: jogohere
  Blog:    https://jagath.work/blogs/index.html
`
}

func SSHInfo() string {
	return `
Connect:
  ssh -p 22097 ssh.jagath.work

First time: type "yes" to accept the host key.
Auth: any SSH key, or any password (including empty).
`
}
