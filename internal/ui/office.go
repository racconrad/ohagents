package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const (
	officeMinW        = 34 // narrowest desk that still fits a task title and an activity label
	officeMaxW        = 56
	officeGap         = 2
	officeDeskFull    = 8
	officeDeskCompact = 5 // header, model, activity, task, requester
	officeMinHall     = 3 // blank line, heading, one feed line
	officeHallMax     = 6
)

// officeGeom is how many desks fit side by side and how many rows of them are on screen.
type officeGeom struct {
	cols, deskW, deskH, rows, shown, hall int
}

// officeGeom reflows the grid: one column on a narrow terminal, more as the width allows, and scrolls by row
// when the agents do not fit the height. The hallway feed gets whatever lines the desks leave.
func (m DashboardModel) officeGeom(width, height int) officeGeom {
	n := len(m.agents)
	g := officeGeom{deskH: officeDeskFull}
	g.cols = max(1, min(n, (width+officeGap)/(officeMinW+officeGap)))
	g.deskW = min(officeMaxW, max(1, (width-(g.cols-1)*officeGap)/g.cols))
	avail := height - 2 // title row and the blank line under it
	if avail < officeDeskFull+officeMinHall {
		g.deskH = officeDeskCompact
	}
	g.rows = (n + g.cols - 1) / g.cols
	perRow := g.deskH + 1
	g.shown = min(g.rows, max(1, (avail-officeMinHall)/perRow))
	g.hall = min(officeHallMax, avail-g.shown*perRow-1)
	return g
}

// follow returns the first visible row that keeps the selected desk on screen.
func (g officeGeom) follow(top, selected int) int {
	row := selected / g.cols
	if row < top {
		top = row
	}
	if row >= top+g.shown {
		top = row - g.shown + 1
	}
	return max(0, min(top, g.rows-g.shown))
}

func (m *DashboardModel) toggleOffice() {
	m.office = !m.office
	if m.office {
		m.sidebarFocused = false
		g := m.officeGeom(m.width, m.layout().bodyHeight)
		m.officeTop = g.follow(m.officeTop, m.selectedIndex())
	}
}

func (m *DashboardModel) officeMove(delta int) {
	if len(m.agents) == 0 {
		return
	}
	index := max(0, min(len(m.agents)-1, m.selectedIndex()+delta))
	m.selectAgent(m.agents[index].ID)
	g := m.officeGeom(m.width, m.layout().bodyHeight)
	m.officeTop = g.follow(m.officeTop, index)
}

// officeKey handles keys while the office is open. Keys it does not use are swallowed so typing
// cannot reach the chat input behind it.
func (m *DashboardModel) officeKey(msg tea.KeyMsg) (bool, tea.Cmd) {
	cols := m.officeGeom(m.width, m.layout().bodyHeight).cols
	switch msg.String() {
	case "esc", "7", "f7":
		m.office = false
	case "enter":
		m.office = false
		if id := m.selectedAgentID; id != "" && m.agentByID(id) != nil {
			return true, m.openAgentChat(id)
		}
	case "left", "h":
		m.officeMove(-1)
	case "right", "l":
		m.officeMove(1)
	case "up", "k":
		m.officeMove(-cols)
	case "down", "j":
		m.officeMove(cols)
	case "tab":
		if n := len(m.agents); n > 0 {
			m.selectAgent(m.agents[(m.selectedIndex()+1)%n].ID)
			m.officeMove(0)
		}
	case "shift+tab":
		if n := len(m.agents); n > 0 {
			m.selectAgent(m.agents[(m.selectedIndex()+n-1)%n].ID)
			m.officeMove(0)
		}
	case "home":
		m.officeMove(-len(m.agents))
	case "end":
		m.officeMove(len(m.agents))
	case "f1":
		m.picker = helpPicker()
	case "v", "V", " ":
		m.officeFloor = !m.officeFloor
	}
	return true, nil
}

func officeHint() string {
	return "←↑↓→ move │ Tab next │ v floor/grid │ Enter chat │ Esc back │ F1 help"
}

// officeView renders from the status the model already holds; it never calls the hub.
func (m DashboardModel) officeView(layout dashboardLayout) string {
	if m.officeFloor {
		return m.officeFloorView(layout)
	}
	width, height := m.width, layout.bodyHeight
	g := m.officeGeom(width, height)
	lines := []string{m.officeTitle(width, g), ""}
	if len(m.agents) == 0 {
		lines = append(lines, m.officeEmpty()...)
	} else {
		top := g.follow(m.officeTop, m.selectedIndex())
		for row := top; row < top+g.shown; row++ {
			lines = append(lines, m.officeRow(row, g)...)
			lines = append(lines, "")
		}
		if g.hall > 0 {
			lines = append(lines, m.hallway(width, g.hall)...)
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return fitView(strings.Join(lines, "\n"), width, height)
}

func (m DashboardModel) officeTitle(width int, g officeGeom) string {
	working := 0
	for _, agent := range m.agents {
		if agent.Status == "WORKING" || agent.Status == "PLANNING" {
			working++
		}
	}
	left := heading.Render("Office") + "  " + muted.Render(fmt.Sprintf("%d agents · %d working", len(m.agents), working))
	right := ""
	switch {
	case !m.connected:
		right = warning.Render("hub offline, showing the last known state")
	case m.streamDown:
		right = warning.Render("live stream reconnecting, output may lag")
	case g.rows > g.shown:
		top := g.follow(m.officeTop, m.selectedIndex())
		right = muted.Render(fmt.Sprintf("desks %d-%d of %d", top*g.cols+1, min(len(m.agents), (top+g.shown)*g.cols), len(m.agents)))
	}
	if gap := width - ansi.StringWidth(left) - ansi.StringWidth(right); right != "" && gap >= 2 {
		return left + strings.Repeat(" ", gap) + right
	}
	return left
}

func (m DashboardModel) officeEmpty() []string {
	if !m.connected {
		return []string{warning.Render("No agent data yet: the hub is offline."), muted.Render("Press Esc, then run /retry to reconnect.")}
	}
	return []string{"No agents are configured.", muted.Render("Press Esc, then run /add to create one.")}
}

// officeRow joins the desks of one grid row line by line.
func (m DashboardModel) officeRow(row int, g officeGeom) []string {
	out := make([]string, g.deskH)
	for c := 0; c < g.cols; c++ {
		index := row*g.cols + c
		desk := make([]string, g.deskH)
		if index < len(m.agents) {
			desk = m.desk(index, g.deskW, g.deskH)
		}
		for i := range out {
			if c > 0 {
				out[i] += strings.Repeat(" ", officeGap)
			}
			out[i] += padLine(desk[i], g.deskW)
		}
	}
	return out
}
