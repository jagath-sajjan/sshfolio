package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

var commandNames = []string{
	"help", "ls", "cat", "projects", "blog", "logs", "cv", "resume",
	"socials", "ssh", "weather", "whoami", "neofetch", "sudo hire-me",
	"clear", "exit",
}

func CommandNames() []string {
	out := make([]string, len(commandNames))
	copy(out, commandNames)
	return out
}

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
	// Flag XOR-encrypted with SHA-256("tourq7xn0ir4kv9r1ng3") as keystream
	// Plaintext: jagath{gr4nd_tour_0f_jagath0s}
	flagCiphertextHex = "3f19aaf49c751796cd77230887b9a3d805c6c820aab3c217ede1d937a505"
)

func unlockCommand(raw string) string {
	parts := strings.Fields(raw)
	if len(parts) < 2 {
		return "usage: unlock <passphrase>"
	}
	// Join all remaining parts as the passphrase (in case it contains spaces)
	passphrase := strings.Join(parts[1:], " ")
	normalized := normalizePassphrase(passphrase)

	hash := sha256.Sum256([]byte(normalized))
	hashHex := hex.EncodeToString(hash[:])

	if hashHex != expectedHash {
		return "nope. keep exploring."
	}

	// Decrypt flag
	ciphertext, err := hex.DecodeString(flagCiphertextHex)
	if err != nil {
		return "internal error"
	}
	flag := make([]byte, len(ciphertext))
	for i := range ciphertext {
		flag[i] = ciphertext[i] ^ hash[i%32]
	}

	return fmt.Sprintf(`

access granted.
flag: %s

`, string(flag))
}

func normalizePassphrase(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}
