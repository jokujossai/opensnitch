package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	onlineStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	offlineStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	allowStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	denyStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	selectedStyle = lipgloss.NewStyle().Reverse(true)
	statusStyle   = lipgloss.NewStyle().Reverse(true).Padding(0, 1)
	panelStyle    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)
	promptStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)
)

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "starting…"
	}
	if m.prompt != nil {
		return m.promptView()
	}
	return m.mainView()
}

func (m model) mainView() string {
	bodyH := m.height - 1
	leftW := m.width / 4
	if leftW < 22 {
		leftW = 22
	}
	if leftW > 40 {
		leftW = 40
	}
	rightW := m.width - leftW - 1

	left := m.renderNodes(leftW, bodyH)
	right := m.renderEvents(rightW, bodyH)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	return lipgloss.JoinVertical(lipgloss.Left, body, m.renderStatus())
}

func (m model) renderNodes(w, h int) string {
	ids := m.sortedNodeIDs()
	var b strings.Builder
	b.WriteString(titleStyle.Render(fmt.Sprintf("Nodes (%d)", len(ids))))
	b.WriteString("\n")
	if len(ids) == 0 {
		b.WriteString(dimStyle.Render("waiting for daemon to connect…"))
	}
	for i, id := range ids {
		n := m.nodes[id]
		marker := onlineStyle.Render("●")
		if !n.online {
			marker = offlineStyle.Render("○")
		}
		label := n.label()
		if i == m.selectedNode {
			label = selectedStyle.Render(label)
		}
		b.WriteString(fmt.Sprintf("%s %s\n", marker, label))
		stats := fmt.Sprintf("  conn:%d drop:%d", n.connections, n.dropped)
		if !n.lastSeen.IsZero() {
			stats += "  " + humanAgo(time.Since(n.lastSeen))
		}
		b.WriteString(dimStyle.Render(stats))
		b.WriteString("\n")
	}
	return panelStyle.Width(w).Height(h).Render(b.String())
}

func (m model) renderEvents(w, h int) string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(fmt.Sprintf("Events (%d)", len(m.events))))
	b.WriteString("\n")

	// Inner panel can show (h - border - title) lines.
	visible := h - 4
	if visible < 1 {
		visible = 1
	}
	start := 0
	if len(m.events) > visible {
		start = len(m.events) - visible
	}
	// Width budget for the target column = total - timestamp - node - action - proc - separators.
	for _, e := range m.events[start:] {
		action := e.action
		switch action {
		case "allow":
			action = allowStyle.Render(action)
		case "deny", "reject":
			action = denyStyle.Render(action)
		case "":
			action = "-"
		}
		line := fmt.Sprintf("%s %s %-6s %s → %s",
			e.when.Format("15:04:05"),
			dimStyle.Render(padRight(truncate(e.nodeName, 12), 12)),
			action,
			truncate(e.proc, 24),
			e.target,
		)
		b.WriteString(line)
		b.WriteString("\n")
	}
	return panelStyle.Width(w).Height(h).Render(b.String())
}

func (m model) renderStatus() string {
	msg := m.statusMsg
	if msg == "" || time.Now().After(m.statusTTL) {
		online := 0
		for _, n := range m.nodes {
			if n.online {
				online++
			}
		}
		msg = fmt.Sprintf("listening on %s  ·  %d/%d nodes online  ·  q quit · c clear", m.listenAddr, online, len(m.nodes))
	}
	return statusStyle.Width(m.width).Render(truncate(msg, m.width-2))
}

func (m model) promptView() string {
	p := m.prompt
	conn := p.msg.conn
	nodeName := m.nodeName(p.msg.nodeID)

	var b strings.Builder
	b.WriteString(titleStyle.Render(fmt.Sprintf("Allow connection?  (%s)", nodeName)))
	b.WriteString("\n\n")
	b.WriteString(field("Process", conn.ProcessPath))
	if len(conn.ProcessArgs) > 0 {
		b.WriteString(field("Args   ", strings.Join(conn.ProcessArgs, " ")))
	}
	b.WriteString(field("Target ", fmt.Sprintf("%s:%d (%s)", connHost(conn), conn.DstPort, conn.Protocol)))
	b.WriteString(field("Source ", fmt.Sprintf("%s:%d  uid=%d pid=%d", conn.SrcIp, conn.SrcPort, conn.UserId, conn.ProcessId)))
	b.WriteString("\n")
	b.WriteString(renderChoice("Action  ", promptActions, p.actionIdx, []string{"a", "d", "r"}))
	b.WriteString("\n")
	b.WriteString(renderChoice("Duration", promptDurations, p.durationIdx, []string{"1", "2", "3"}))
	b.WriteString("\n")
	b.WriteString(renderChoice("Scope   ", promptScopes, p.scopeIdx, []string{"tab"}))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render(fmt.Sprintf("waiting %s   ·   Enter confirm · Esc daemon default · q cancel",
		humanAgo(time.Since(p.started)))))
	if n := len(m.promptQueue); n > 0 {
		b.WriteString(dimStyle.Render(fmt.Sprintf("\n%d more prompt(s) queued", n)))
	}

	box := promptStyle.Render(b.String())
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func field(label, value string) string {
	return dimStyle.Render(label+": ") + value + "\n"
}

func renderChoice(label string, options []string, idx int, keys []string) string {
	parts := []string{dimStyle.Render(label + ":")}
	for i, opt := range options {
		key := ""
		if i < len(keys) {
			key = "[" + keys[i] + "] "
		}
		item := key + opt
		if i == idx {
			item = selectedStyle.Render(" " + item + " ")
		} else {
			item = " " + item + " "
		}
		parts = append(parts, item)
	}
	return strings.Join(parts, " ")
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len([]rune(s)) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func padRight(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

func humanAgo(d time.Duration) string {
	switch {
	case d < time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
}
