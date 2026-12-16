package commands

import (
	"fmt"
	"os"
	"strings"
)

type Project struct {
	Name string
	Lang string
	Desc string
	Link string
}

func loadProjects() []Project {
	data, err := os.ReadFile("data/projects.txt")
	if err != nil {
		return nil
	}
	var out []Project
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}
		out = append(out, Project{
			Name: strings.TrimSpace(parts[0]),
			Lang: strings.TrimSpace(parts[1]),
			Desc: strings.TrimSpace(parts[2]),
			Link: strings.TrimSpace(parts[3]),
		})
	}
	return out
}

func ProjectsList() string {
	projects := loadProjects()
	if len(projects) == 0 {
		return "no projects found"
	}
	var b strings.Builder
	b.WriteString("\nProjects\n\n")
	for _, p := range projects {
		fmt.Fprintf(&b, "  %-10s [%s]\n  %s\n  %s\n\n", p.Name, p.Lang, p.Desc, p.Link)
	}
	b.WriteString("  next stamp hides in public logs.\n")
	b.WriteString("  Tip: projects <name> for details\n")
	return b.String()
}

func ProjectDetail(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range loadProjects() {
		if strings.ToLower(p.Name) == name {
			return fmt.Sprintf("\n%s [%s]\n\n%s\n\n%s\n", p.Name, p.Lang, p.Desc, p.Link)
		}
	}
	return "project not found: " + name + "\nTry: projects"
}
