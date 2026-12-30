# music-tui revamp

One terminal app for the whole loop: download an album with `music-dl`, fix its tags, play it, and sync it to the Echo Mini. The look and the keys follow flamme.

## Tabs

1. Library: albums, then the tracks of one album. Badges show tags to fix, missing covers and missing lyrics, and whether the album is on the Echo Mini.
2. Playing: cover, lyrics that follow the song, and the queue.
3. Downloads: runs `music-dl`, shows its search results to pick from, its progress and its log.
4. Echo Mini: albums on the player, albums that are missing or changed, and free space.

## Decisions

- Playback uses mpv over its JSON IPC on a socket pair (`--input-ipc-client=fd://3`). mpv quits when the app does, even after a crash. There is no visualizer.
- No daemon and no database. `config.toml` holds the settings, `state.json` holds the queue, the position and the volume.
- An album is a folder. Tracks in one folder with the same album tag belong together, and a track with no album tag joins the largest album of its folder. Loose files group by artist and album.
- The album artist is the most common album artist tag, else the most common artist tag. Guests do not split an album.
- Tag edits are written only on enter, and only for the fields that changed.
- Space is play and pause on every tab. In flamme it selects a row.

## Sync

1. Finish or undo a swap that an earlier run left half done.
2. Check that the free space holds the album while the old copy is still there.
3. Copy to `.music-tui-new-<folder>`, sync each file to disk, then read it back and compare its SHA-256.
4. Rename the old folder to `.music-tui-old-<folder>`, rename the new one into place, then delete the old one.

A sync that replaces a folder and every delete ask y/N first. Folders on the player are matched by their tags, because their names can differ.
