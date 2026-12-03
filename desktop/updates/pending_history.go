package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

type rangeHistoryCache struct {
	mu      sync.Mutex
	current string
	latest  string
	expires time.Time
	entries []ReleaseEntry
}

// PendingHistory returns all stable releases newer than the installed version,
// up to the exact checked update target. It is separate from the 30-item
// general history, and cannot change the archive selected for installation.
func (m *Manager) PendingHistory(ctx context.Context) ([]ReleaseEntry, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state := m.State()
	if _, valid := parseVersion(state.LatestVersion); !valid {
		return nil, errors.New("сначала проверьте наличие обновлений")
	}
	if !state.CurrentKnown {
		// Development builds have no meaningful lower semantic-version bound.
		return []ReleaseEntry{{Version: state.LatestVersion, Notes: state.ReleaseNotes}}, nil
	}
	if !newer(state.LatestVersion, state.CurrentVersion) {
		return []ReleaseEntry{}, nil
	}
	cache := &m.rangeHistory
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if state.CurrentVersion == cache.current && state.LatestVersion == cache.latest && time.Now().Before(cache.expires) {
		return append([]ReleaseEntry{}, cache.entries...), nil
	}
	var entries []ReleaseEntry
	seen := make(map[[3]uint64]bool)
	remaining := int64(8 << 20)
	complete := false
	for page := 1; page <= 20; page++ {
		body, err := m.get(ctx, fmt.Sprintf("%s?per_page=100&page=%d", strings.TrimSuffix(m.apiURL, "/latest"), page))
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(body, remaining+1))
		body.Close()
		if err != nil || int64(len(data)) > remaining {
			return nil, errors.New("не удалось загрузить полную историю обновления")
		}
		remaining -= int64(len(data))
		var releases []release
		if json.Unmarshal(data, &releases) != nil || releases == nil {
			return nil, errors.New("некорректная история релизов GitHub")
		}
		for _, r := range releases {
			version, valid := parseVersion(r.Tag)
			if !valid || r.Draft || r.Prerelease || seen[version] ||
				!newer(r.Tag, state.CurrentVersion) || newer(r.Tag, state.LatestVersion) {
				continue
			}
			seen[version] = true
			entries = append(entries, ReleaseEntry{r.Tag, r.PublishedAt, boundedReleaseNotes(r.Body)})
		}
		// GitHub orders by publication, not semantic version. Do not stop just
		// because an older/backported release or the installed tag was seen.
		if len(releases) < 100 {
			complete = true
			break
		}
	}
	if !complete {
		return nil, errors.New("история обновления превышает допустимый размер")
	}
	target, _ := parseVersion(state.LatestVersion)
	if !seen[target] {
		entries = append(entries, ReleaseEntry{Version: state.LatestVersion, Notes: state.ReleaseNotes})
	}
	sort.SliceStable(entries, func(i, j int) bool { return newer(entries[i].Version, entries[j].Version) })
	cache.current, cache.latest, cache.expires = state.CurrentVersion, state.LatestVersion, time.Now().Add(10*time.Minute)
	cache.entries = entries
	return append([]ReleaseEntry{}, entries...), nil
}
