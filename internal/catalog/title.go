package catalog

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	noise  = regexp.MustCompile(`(?i)\s*[(\[][^()\[\]]*\b(official|lyrics?|audio|video|visuali[sz]er|hd|4k)\b[^()\[\]]*[)\]]`)
	origin = regexp.MustCompile(`(?i)\s*[(\[]\s*from\b[^()\[\]]*[)\]]`)
	guests = regexp.MustCompile(`(?i)\s*[(\[]?\b(feat|ft|featuring)\b\.?\s.*$`)
)

func Core(title, artist string) string {
	t := strings.TrimSpace(noise.ReplaceAllString(title, ""))
	if artist != "" && len(t) > len(artist) && strings.EqualFold(t[:len(artist)], artist) {
		rest := t[len(artist):]
		for _, dash := range []string{" - ", " – ", " — ", " & "} {
			if after, ok := strings.CutPrefix(rest, dash); ok {
				if dash == " & " {
					_, after, ok = strings.Cut(after, " - ")
				}
				if ok {
					t = after
				}
				break
			}
		}
	}
	t = origin.ReplaceAllString(t, "")
	return strings.TrimSpace(guests.ReplaceAllString(t, ""))
}

func SameTitle(a, b, artist string) bool {
	x, y := Fold(Core(a, artist)), Fold(Core(b, artist))
	return x != "" && x == y
}

func NearTitle(a, b, artist string) bool {
	x, y := Fold(Core(a, artist)), Fold(Core(b, artist))
	if len(x) > len(y) {
		x, y = y, x
	}
	return len([]rune(x)) >= 4 && strings.HasPrefix(y, x)
}

func words(title, artist string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(Core(title, artist), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' }) {
		if f := Fold(w); f != "" {
			out[f] = true
		}
	}
	return out
}

func Reworded(a, b, artist string) bool {
	x, y := words(a, artist), words(b, artist)
	both := 0
	for w := range x {
		if y[w] {
			both++
		}
	}
	return both >= 3 && both*2 >= len(x)+len(y)-both
}
