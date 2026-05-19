package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	pb "github.com/evilsocket/opensnitch/ui-tui/protocol"
)

var (
	promptActions   = []string{"allow", "deny", "reject"}
	promptDurations = []string{"once", "until restart", "always"}
	promptScopes    = []string{"this connection", "process path", "destination port"}
)

type promptState struct {
	id      string
	msg     askRuleMsg
	started time.Time

	actionIdx   int
	durationIdx int
	scopeIdx    int

	answered bool
}

func newPromptState(msg askRuleMsg) *promptState {
	return &promptState{
		id:      msg.promptID,
		msg:     msg,
		started: time.Now(),
	}
}

func (m model) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := m.prompt
	if p == nil {
		return m, nil
	}
	switch msg.String() {
	case "esc", "q", "ctrl+c":
		// Send nil to defer to the daemon's default action.
		p.answer(nil)
		m.dismissPrompt()
	case "enter", " ":
		p.answer(p.buildRule())
		m.dismissPrompt()
	case "a":
		p.actionIdx = 0
	case "d":
		p.actionIdx = 1
	case "r":
		p.actionIdx = 2
	case "1":
		p.durationIdx = 0
	case "2":
		p.durationIdx = 1
	case "3":
		p.durationIdx = 2
	case "tab":
		p.scopeIdx = (p.scopeIdx + 1) % len(promptScopes)
	case "shift+tab":
		p.scopeIdx = (p.scopeIdx - 1 + len(promptScopes)) % len(promptScopes)
	}
	return m, nil
}

// answer guards the reply channel write so a double-tap on Enter or a
// late Esc after a daemon timeout cannot panic on a closed/blocked send.
func (p *promptState) answer(r *pb.Rule) {
	if p.answered {
		return
	}
	p.answered = true
	// reply is buffered with cap=1 (see Server.AskRule). This send will
	// not block; if the daemon already gave up, the daemon-side receive
	// is gone and the value is simply garbage-collected with the channel.
	select {
	case p.msg.reply <- r:
	default:
	}
}

// buildRule converts the user's choice into a protocol.Rule for the daemon.
// Rule operator types/operands follow the daemon's vocabulary
// (see daemon/rule/operator.go).
func (p *promptState) buildRule() *pb.Rule {
	conn := p.msg.conn
	action := promptActions[p.actionIdx]
	duration := promptDurations[p.durationIdx]

	op := &pb.Operator{}
	switch p.scopeIdx {
	case 0:
		// This exact connection: process + port + remote host/ip.
		op.Type = "list"
		op.Operand = "list"
		op.List = []*pb.Operator{
			{Type: "simple", Operand: "process.path", Data: conn.ProcessPath},
			{Type: "simple", Operand: "dest.port", Data: fmt.Sprintf("%d", conn.DstPort)},
			{Type: "simple", Operand: destOperand(conn), Data: connHost(conn)},
		}
	case 1:
		op.Type = "simple"
		op.Operand = "process.path"
		op.Data = conn.ProcessPath
	case 2:
		op.Type = "simple"
		op.Operand = "dest.port"
		op.Data = fmt.Sprintf("%d", conn.DstPort)
	}

	procBase := conn.ProcessPath
	if i := strings.LastIndex(procBase, "/"); i >= 0 {
		procBase = procBase[i+1:]
	}

	return &pb.Rule{
		Created:  time.Now().Unix(),
		Name:     fmt.Sprintf("%s-%s-%d", action, procBase, time.Now().Unix()),
		Enabled:  true,
		Action:   action,
		Duration: duration,
		Operator: op,
	}
}

func destOperand(c *pb.Connection) string {
	if c.DstHost != "" {
		return "dest.host"
	}
	return "dest.ip"
}
