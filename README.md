# music-tui

One terminal app for an offline music library: download an album, fix its tags, play it, and sync it to a portable player. Built with Go and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Tabs

1. **Library**: albums and tracks, with what each one needs (tags, covers, lyrics) and whether it is on the player.
2. **Playing**: the cover, lyrics that follow the song, and the queue.
3. **Downloads**: runs `music-dl`, lets you pick a search result, and shows its progress and log.
4. **Echo Mini**: what is on the player, what is missing or changed, and the free space.

## Install

```bash
brew install mpv flac ffmpeg
go install github.com/nandofarias/music-tui@latest
```

`mpv` plays the music, `metaflac` and `ffmpeg` write tags. The Downloads tab needs a `music-dl` script on your `PATH`.

## Keys

Press `?` for the keys of each tab.

| Key | Action |
|---|---|
| `1`-`4`, `tab` | go to a tab |
| `j` `k` `g` `G` | move |
| `/` | filter, accents do not matter |
| `enter`, `esc` | open, back |
| `p` | play the album, or from this track |
| `a` | add to the queue |
| `space` | play, pause |
| `>` `<` | next, previous |
| `←` `→` | seek 5 seconds |
| `+` `-` | volume |
| `e` | edit the tags of an album or a track; `enter` saves, `esc` changes nothing |
| `n` | download; `tab` switches between album and song |
| `s`, `S` | sync an album, or all missing and changed ones |
| `E` | eject the player, so it is safe to unplug |
| `K` | stop the sync or the download |
| `x` | remove from the queue, the list or the player |
| `q` | quit |

## Sync

An album is copied to a temporary folder on the player, read back and compared, and only then swapped in. If you unplug the player, the old copy stays. Replacing or deleting anything on the player asks first.

## Config

`~/.config/music-tui/config.toml`, all optional:

```toml
library = "~/Music/Downloads"
echo = "/Volumes/ECHO MINI"
music_dl = "music-dl"
images = "auto"
```

`images = "blocks"` turns off real images. They need Ghostty or kitty, and inside tmux `set -g allow-passthrough on`. The queue, the position and the volume are kept in `~/.local/share/music-tui/state.json`.

## Tests

```bash
go test ./...
MUSIC_TUI_FAT=1 go test ./internal/echo
```

The second one syncs to a FAT disk image and pulls it out in the middle of a copy (macOS only).

## License

MIT
