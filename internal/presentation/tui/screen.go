// Package tui contains presentation-only terminal components. It does not open
// sessions, execute tools, or own an agent loop.
package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Submitted is composer input for the enclosing presentation to route.
type Submitted string

// Screen is a transcript viewport, one-line composer and compact status. The
// enclosing model owns submission, exit policy and asynchronous work.
type Screen struct {
	transcript []string
	viewport   viewport.Model
	composer   textinput.Model
	status     string
	mode       string
	streaming  bool
}

func NewScreen(status string) Screen {
	input := textinput.New()
	input.Prompt = "> "
	input.Focus()
	return Screen{viewport: viewport.New(80, 22), composer: input, status: status}
}

func (s *Screen) Append(text string) {
	s.streaming = false
	follow := s.viewport.AtBottom()
	s.transcript = append(s.transcript, text)
	s.reflow()
	if follow {
		s.viewport.GotoBottom()
	}
}

// AppendDelta joins arbitrary provider fragments without inserting invented
// newlines. Appends preserve scrollback unless the user is following the tail.
func (s *Screen) AppendDelta(text string) {
	follow := s.viewport.AtBottom()
	if !s.streaming {
		s.transcript = append(s.transcript, "")
		s.streaming = true
	}
	s.transcript[len(s.transcript)-1] += text
	s.reflow()
	if follow {
		s.viewport.GotoBottom()
	}
}

func (s *Screen) SetStatus(status string) { s.status = status }
func (s *Screen) SetMode(mode string)     { s.mode = mode }

func (s *Screen) reflow() {
	s.viewport.SetContent(ansi.Hardwrap(strings.Join(s.transcript, "\n"), s.viewport.Width, true))
}

func (s Screen) Init() tea.Cmd { return nil }

func (s Screen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		follow := s.viewport.AtBottom()
		s.viewport.Width = max(1, msg.Width)
		s.viewport.Height = max(1, msg.Height-2)
		s.composer.Width = max(1, msg.Width-3)
		s.reflow()
		if follow {
			s.viewport.GotoBottom()
		}
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyPgUp, tea.KeyPgDown:
			var cmd tea.Cmd
			s.viewport, cmd = s.viewport.Update(msg)
			return s, cmd
		case tea.KeyHome:
			s.viewport.GotoTop()
			return s, nil
		case tea.KeyEnd:
			s.viewport.GotoBottom()
			return s, nil
		}
		if msg.Type == tea.KeyEnter {
			text := s.composer.Value()
			s.composer.Reset()
			if strings.TrimSpace(text) != "" {
				return s, func() tea.Msg { return Submitted(text) }
			}
			return s, nil
		}
	}
	var cmd tea.Cmd
	s.composer, cmd = s.composer.Update(msg)
	return s, cmd
}

func (s Screen) View() string {
	status := s.status
	if s.mode != "" {
		status = s.mode + " · " + status
	}
	return s.viewport.View() + "\n" + s.composer.View() + "\n" + ansi.Truncate(status, s.viewport.Width, "")
}
