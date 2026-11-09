package ui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	mascotIdleFrames = []struct {
		face, mood string
	}{
		{"/\\_/\\\n( o.o )", "purring"},
		{"/\\_/\\\n( ^.^ )", "watching code"},
		{"/\\_/\\\n( -.- )", "cozy"},
		{"/\\_/\\\n( ~.~ )", "ready"},
	}

	mascotWorkFrames = []struct {
		face, mood string
	}{
		{"/\\_/\\\n( >.< )", "hacking..."},
		{"/\\_/\\\n( *.* )", "hunting bugs..."},
		{"/\\_/\\\n( O.O )", "orchestrating..."},
		{"/\\_/\\\n( ^_~ )", "dispatching..."},
	}

	companionIdleStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"}).Bold(true)
	companionWorkStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#A78BFA"}).Bold(true)
	companionWarnStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}).Bold(true)
	companionDeadStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"})
)

// companionBadge returns the kitty mascot companion with animated state and mood.
func companionBadge(frame int, hasActivity, connected, budgetBlocked bool) string {
	if !connected {
		return companionDeadStyle.Render("/\\_/\\\n( x.x ) napping")
	}
	if budgetBlocked {
		return companionWarnStyle.Render("/\\_/\\\n( !.! ) hissed: budget")
	}
	if hasActivity {
		f := mascotWorkFrames[frame%len(mascotWorkFrames)]
		return companionWorkStyle.Render(f.face) + " " + muted.Render(f.mood)
	}
	f := mascotIdleFrames[frame%len(mascotIdleFrames)]
	return companionIdleStyle.Render(f.face) + " " + muted.Render(f.mood)
}
