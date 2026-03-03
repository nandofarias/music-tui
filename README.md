# music-tui 🎵

A terminal music library manager built with Go and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

Browse, edit, and play your offline music collection from the terminal.

## Features

- **Library browser** - scan and browse by artist/album/track with a collapsible tree view
- **Metadata editor** - edit FLAC and MP3 tags inline (title, artist, album artist, album, year)
- **Audio playback** - play FLAC and MP3 files with play/pause and a now playing bar
- **Styled UI** - clean terminal aesthetic with [Lip Gloss](https://github.com/charmbracelet/lipgloss)

## Install

```bash
go install github.com/nandofarias/music-tui@latest
```

## Usage

```bash
music-tui
```

Music is scanned from `~/Music/Downloads` by default.

## Keybindings

| Key | Action |
|-----|--------|
| `j/k` | Navigate up/down |
| `enter` | Expand/collapse or play track |
| `space` | Play/pause |
| `e` | Edit track metadata |
| `tab/shift+tab` | Navigate edit fields |
| `q` | Quit |

## Roadmap

- [ ] Playlist management (.m3u8)
- [ ] Sync to portable players (FAT32-aware)
- [ ] YouTube download integration
- [ ] Queue management
- [ ] Search/filter

## License

MIT
