// tui-spike is an offline toolkit probe, not a second application runtime.
package main

import (
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"thrasymedes/internal/presentation/tui"
)

type model struct {
	screen    tui.Screen
	streaming bool
	chunk     int
}

type streamTick struct{}

func nextChunk() tea.Cmd {
	return tea.Tick(40*time.Millisecond, func(time.Time) tea.Msg { return streamTick{} })
}

func (m model) Init() tea.Cmd { return m.screen.Init() }
func (m model) View() string  { return m.screen.View() }
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+d" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case tui.Submitted:
		m.screen.Append("you: " + string(msg))
		if !m.streaming {
			m.streaming, m.chunk = true, 0
			return m, nextChunk()
		}
		return m, nil
	case streamTick:
		m.chunk++
		m.screen.Append(fmt.Sprintf("simulated %03d: offline transcript chunk", m.chunk))
		m.screen.SetStatus(fmt.Sprintf("offline toolkit spike | stream %03d/080", m.chunk))
		if m.chunk < 80 {
			return m, nextChunk()
		}
		m.streaming = false
		m.screen.SetStatus("offline toolkit spike | idle 080/080")
		return m, nil
	}
	var cmd tea.Cmd
	m.screen, cmd = m.screen.Update(msg)
	return m, cmd
}

func main() {
	m := model{screen: tui.NewScreen("offline toolkit spike | Ctrl-D quit")}
	if _, err := tea.NewProgram(m, tea.WithInput(os.Stdin), tea.WithOutput(os.Stdout), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
