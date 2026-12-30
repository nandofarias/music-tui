package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nandofarias/music-tui/internal/catalog"
	"github.com/nandofarias/music-tui/internal/cover"
	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/lyrics"
	"github.com/nandofarias/music-tui/internal/player"
	"github.com/nandofarias/music-tui/internal/repair"
	"github.com/nandofarias/music-tui/internal/store"
	"github.com/nandofarias/music-tui/internal/ui"
)

func reveal(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-R", path).Run()
	}
	return exec.Command("xdg-open", filepath.Dir(path)).Run()
}

func trash(paths ...string) error {
	name, args := "gio", append([]string{"trash", "--"}, paths...)
	if runtime.GOOS == "darwin" {
		name, args = "/usr/bin/trash", append([]string{"-s"}, paths...)
	}
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("%s is not installed", name)
	}
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w %s", name, err, strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0]))
	}
	return nil
}

func eject(mount string) error {
	cmd := exec.Command("umount", mount)
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("diskutil", "eject", mount)
	}
	out, err := cmd.CombinedOutput()
	if text := strings.Join(strings.Fields(string(out)), " "); err != nil && text != "" {
		return errors.New(text)
	}
	return err
}

func run() error {
	if len(os.Args) > 1 {
		return errors.New("music-tui takes no arguments; see config.toml in ~/.config/music-tui")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	paths := store.DefaultPaths(os.Getenv)
	config, err := store.LoadConfig(paths.Config, home)
	if err != nil {
		return fmt.Errorf("%s: %w", paths.Config, err)
	}
	lipgloss.SetColorProfile(ui.Profile(os.Getenv, lipgloss.ColorProfile()))
	model := ui.New(ui.Options{
		Config:    config,
		StatePath: paths.State,
		State:     store.LoadState(paths.State),
		Player:    player.New(player.Mpv()),
		Downloads: download.New(config.MusicDL, config.Library),
		Images:    cover.Detect(config.Images, os.Getenv),
		Cell:      func() float64 { return cover.CellRatio(os.Stdout, os.Getenv) },
		Out:       os.Stdout,
		Catalog:   catalog.New(),
		Repair:    repair.Tools{Trash: trash, Fetch: repair.YouTube("yt-dlp"), Lyrics: lyrics.NewFinder().Find},
		Reveal:    reveal,
		Eject:     eject,
		Trash:     trash,
	})
	last, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if m, ok := last.(ui.Model); ok {
		m.Close()
	}
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "music-tui:", err)
		os.Exit(1)
	}
}
