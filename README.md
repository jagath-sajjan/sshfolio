# sshfolio

Terminal portfolio served over SSH — "JagathOS".

## Connect

```bash
ssh -p 22097 ssh.jagath.work
```

Any username/password works (or SSH key). First time: type `yes` to accept the host key.

## Commands

```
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
```

Tip: Tab completes commands and file names.

## Hidden CTF

There's a small CTF easter egg hidden inside the portfolio. Explore the commands, read the files, and you might find a vault. Solve it to get a unique hash — submit it at **ctf.jagath.work**.

---

Built with Go, Charmbracelet Wish, and libSQL (Turso).