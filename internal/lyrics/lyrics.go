package lyrics

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Line struct {
	At   time.Duration
	Text string
}

type Lyrics struct {
	Lines  []Line
	Synced bool
}

var stamp = regexp.MustCompile(`^\[(\d+):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
var header = regexp.MustCompile(`^\[[a-zA-Z#]+:.*\]$`)

func Load(path string) Lyrics {
	b, err := os.ReadFile(path)
	if err != nil {
		return Lyrics{}
	}
	return Parse(string(b))
}

func Parse(text string) Lyrics {
	var synced, plain []Line
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		rest := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if header.MatchString(rest) {
			continue
		}
		var at []time.Duration
		for {
			m := stamp.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			at = append(at, parseStamp(m))
			rest = strings.TrimSpace(rest[len(m[0]):])
		}
		for _, d := range at {
			synced = append(synced, Line{At: d, Text: rest})
		}
		if len(at) == 0 {
			plain = append(plain, Line{Text: rest})
		}
	}
	if len(synced) > 0 {
		slices.SortStableFunc(synced, func(a, b Line) int { return int(a.At - b.At) })
		return Lyrics{Lines: synced, Synced: true}
	}
	for len(plain) > 0 && plain[len(plain)-1].Text == "" {
		plain = plain[:len(plain)-1]
	}
	return Lyrics{Lines: plain}
}

func parseStamp(m []string) time.Duration {
	mins, _ := strconv.Atoi(m[1])
	secs, _ := strconv.Atoi(m[2])
	d := time.Duration(mins)*time.Minute + time.Duration(secs)*time.Second
	if m[3] != "" {
		frac, _ := strconv.Atoi((m[3] + "00")[:3])
		d += time.Duration(frac) * time.Millisecond
	}
	return d
}

func (l Lyrics) At(pos time.Duration) int {
	if !l.Synced {
		return -1
	}
	now := -1
	for i, line := range l.Lines {
		if line.At > pos {
			break
		}
		now = i
	}
	return now
}
