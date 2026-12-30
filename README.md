<h1 align="center">music-tui</h1>

<p align="center">
  <b>Your offline music, from download to pocket, without leaving the terminal.</b><br>
  Download an album, fix its tags, play it with synced lyrics, and copy it safely to your portable player.
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#a-tour">Tour</a> ·
  <a href="#keys">Keys</a> ·
  <a href="#config">Config</a>
</p>

<p align="center">
  <img src="docs/images/demo.gif" alt="Browsing albums, playing one with synced lyrics, and checking what is on the player" width="900">
</p>

## Why

Owning your music means a loop of small chores: find the album, repair the tags, copy it to the player, wonder what is already there. music-tui puts the whole loop in one keyboard-driven app.

- **Real cover art** in Ghostty and kitty, even inside tmux. Colored blocks everywhere else.
- **One key to repair an album**: official titles and order, lyrics, missing songs. You review it first.
- **Lyrics that follow the song**, read from `.lrc` files.
- **A library that tells you what it needs**: tags to fix, missing lyrics, albums not on the player yet.
- **Sync that survives a pulled cable.** Your old copy stays until the new one is verified.
- **Gapless playback** with a queue that is still there when you come back.
- **No daemon, no database, no account.** Just your files.

## A tour

### Playing

The cover, the lyrics and the queue. Seek with the arrows, skip with `<` and `>`, reorder with `shift+↑/↓`.

<img src="docs/images/playing.png" alt="The Playing tab with a cover, synced lyrics and the queue">

### Library

Every album with its tags, lyrics and sync state. Filter with `/`: accents do not matter, so `eletrica` finds *Saudade Elétrica*.

<img src="docs/images/library.png" alt="The Library tab with a list of albums and a cover preview">

### Fix

Press `F` and the app compares the album with its official track list, then shows everything it would change before it touches a file: titles, order, artists, year, file names, lyrics, and songs that are missing or the wrong version. Downloads go in only when their length matches, and whatever they replace goes to the Trash.

```text
Fix  Paper Lanterns
Night Ferry - Paper Lanterns  2024 · 8 official tracks · from Deezer

      #  Title                 Length  What changes
      1  Harbour Lights          3:12  ok
  ✓   2  Last Boat Home          4:05  was 3, title
  ✓   3  Paper Lanterns          3:40  was 2
  ✓   4  Undertow                3:21  missing: download it
  ·   -  Two Tickets (Video)     3:58  extra copy of 5
  ✓   -  Best of Night Ferry  2:31:07  extra, looks like a mix: to the Trash
```

### Tags

Fix a whole album at once. You see how many tracks each field changes before you save, and `esc` changes nothing.

<img src="docs/images/tags.png" alt="Editing the tags of an album">

### Echo Mini

What is on the player, what is missing, what changed, and how much space is left. `s` syncs one album, `S` syncs everything that needs it, and `E` ejects.

<img src="docs/images/echo.png" alt="The Echo Mini tab while an album syncs">

### Downloads

Press `n`, type `Artist - Album` or paste a link, and pick a result.

<img src="docs/images/pick.png" alt="Picking a search result in the Downloads tab">

## Install

```bash
brew install mpv flac ffmpeg
go install github.com/nandofarias/music-tui@latest
music-tui
```

`mpv` plays the music. `metaflac` (from `flac`) and `ffmpeg` write the tags. It reads FLAC, MP3 and M4A files.

The Downloads tab runs a script called `music-dl`. Mine is [in my dotfiles](https://github.com/nandofarias/dotfiles/blob/main/.local/bin/music-dl). Everything else works without it, except that `F` needs [yt-dlp](https://github.com/yt-dlp/yt-dlp) to download missing songs.

> Built on macOS for a Snowsky Echo Mini. Any player that mounts as a disk should work: set its path in the config.

## Keys

`?` shows the keys of the tab you are on.

| Play | |
|---|---|
| `p` | play the album, or from this track |
| `a` | add to the queue |
| `space` | play, pause |
| `>` `<` | next, previous |
| `←` `→` | seek 5 seconds |
| `+` `-` | volume |

| Manage | |
|---|---|
| `F` | fix the whole album: tags, order, lyrics, missing and wrong songs |
| `e` | edit tags |
| `n` | download; `tab` switches between album and song |
| `s` `S` | sync this album, or all missing and changed ones |
| `E` | eject the player, so it is safe to unplug |
| `K` | stop the sync or the download |
| `x` | move an album or track to the Trash; on other tabs, remove from the queue, the list or the player |
| `o` | show in Finder |

| Move | |
|---|---|
| `1`-`4` `tab` | go to a tab |
| `j` `k` `g` `G` | move |
| `enter` `esc` | open, back |
| `/` | filter |
| `q` | quit |

## How sync stays safe

1. Copy the album to a temporary folder on the player.
2. Read every file back and compare checksums.
3. Swap the new folder in, then delete the old one.

If the cable comes out during the copy, the old album is untouched and the next sync cleans up. Replacing or deleting anything on the player asks first.

## Config

`~/.config/music-tui/config.toml`. Every line is optional, and these are the defaults:

```toml
library = "~/Music/Downloads"
echo = "/Volumes/ECHO MINI"
music_dl = "music-dl"
images = "auto"
```

- For real covers inside tmux, add `set -g allow-passthrough on` to your tmux config.
- `images = "blocks"` turns real images off.
- The queue, position and volume live in `~/.local/share/music-tui/state.json`.

## Development

```bash
go test ./...
MUSIC_TUI_FAT=1 go test ./internal/echo
```

The second command syncs to a FAT disk image and pulls it out in the middle of a copy (macOS only).

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss) and [mpv](https://mpv.io). The albums in the screenshots are made up.

## License

[MIT](LICENSE)
