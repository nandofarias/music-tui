package library

import "sort"

type Album struct {
	Name   string
	Tracks []Track
}

type Artist struct {
	Name   string
	Albums []Album
}

func BuildTree(tracks []Track) []Artist {
	m := make(map[string]map[string][]Track)

	for _, t := range tracks {
		artist := t.AlbumArtist
		if artist == "" {
			artist = t.Artist
		}
		if artist == "" {
			artist = "Unknown"
		}
		album := t.Album
		if album == "" {
			album = "Unknown"
		}
		if m[artist] == nil {
			m[artist] = make(map[string][]Track)
		}
		m[artist][album] = append(m[artist][album], t)
	}

	var artists []Artist
	for artist, albums := range m {
		var albumList []Album
		for album, tracks := range albums {
			sort.Slice(tracks, func(i, j int) bool {
				return tracks[i].Name < tracks[j].Name
			})
			albumList = append(albumList, Album{Name: album, Tracks: tracks})
		}
		sort.Slice(albumList, func(i, j int) bool {
			return albumList[i].Name < albumList[j].Name
		})
		artists = append(artists, Artist{Name: artist, Albums: albumList})
	}

	sort.Slice(artists, func(i, j int) bool {
		return artists[i].Name < artists[j].Name
	})

	return artists
}
