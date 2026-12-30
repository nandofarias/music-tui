package cover

import (
	"os/exec"
	"strings"
)

type Mode struct {
	Images bool
	Tmux   bool
}

func Detect(setting string, getenv func(string) string) Mode {
	return detect(setting, getenv, func(args ...string) string {
		out, _ := exec.Command("tmux", args...).Output()
		return strings.TrimSpace(string(out))
	})
}

func detect(setting string, getenv func(string) string, tmux func(...string) string) Mode {
	if setting == "blocks" || getenv("NO_COLOR") != "" {
		return Mode{}
	}
	if getenv("TMUX") == "" {
		term := getenv("TERM")
		return Mode{Images: getenv("KITTY_WINDOW_ID") != "" || term == "xterm-kitty" || term == "xterm-ghostty"}
	}
	pane := getenv("TMUX_PANE")
	client := tmux("display-message", "-p", "-t", pane, "#{client_termname}")
	pass := tmux("show-options", "-pAv", "-t", pane, "allow-passthrough")
	ok := (client == "xterm-ghostty" || client == "xterm-kitty") && (pass == "on" || pass == "all")
	return Mode{Images: ok, Tmux: true}
}
