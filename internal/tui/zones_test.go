package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// sentinelZone is appended after the rendered screen. bubblezone applies zone
// updates in order on one goroutine, so once the sentinel is visible every zone
// of that render (and of all earlier renders) has been applied.
const sentinelZone = "test-sentinel"

// scanAndSettle scans view plus a trailing sentinel and waits until the sentinel
// zone has been recorded.
func scanAndSettle(t *testing.T, m *Model, view string) {
	t.Helper()

	m.zones.Clear(sentinelZone)
	_ = m.zones.Scan(view + "\n" + m.zones.Mark(sentinelZone, "."))

	deadline := time.Now().Add(5 * time.Second)
	for m.zones.Get(sentinelZone).IsZero() {
		if time.Now().After(deadline) {
			t.Fatalf("zone sentinel never appeared")
		}

		time.Sleep(time.Millisecond)
	}
}

// zoneCenter renders the current screen and returns the centre cell of zone id.
// Earlier renders are drained first, then the id is cleared, so a stale copy
// from a previous screen can never be returned.
func zoneCenter(t *testing.T, m *Model, id string) (int, int) {
	t.Helper()

	scanAndSettle(t, m, "") // drain updates queued by earlier renders
	m.zones.Clear(id)
	scanAndSettle(t, m, clipToHeight(m.render(), m.height))

	z := m.zones.Get(id)
	if z.IsZero() {
		t.Fatalf("zone %q is not on the current screen", id)
	}

	return (z.StartX + z.EndX) / 2, (z.StartY + z.EndY) / 2
}

// tap renders the screen, then sends a left-button press and a left-button
// release in the centre of id. It returns the model and command of the release.
func tap(t *testing.T, m *Model, id string) (*Model, tea.Cmd) {
	t.Helper()

	x, y := zoneCenter(t, m, id)

	m, _ = update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})

	return update(t, m, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
}

func buttonIDs(bs []button) []string {
	ids := make([]string, 0, len(bs))
	for _, b := range bs {
		ids = append(ids, b.id)
	}

	return ids
}
