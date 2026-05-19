package main

import (
	"fmt"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	pb "github.com/evilsocket/opensnitch/ui-tui/protocol"
)

const maxEvents = 1000
const maxAlerts = 200

type nodeView struct {
	id          string
	name        string
	version     string
	peer        string
	online      bool
	lastSeen    time.Time
	connections uint64
	dropped     uint64
}

func (n *nodeView) label() string {
	if n.name != "" {
		return n.name
	}
	return n.id
}

type eventLine struct {
	when     time.Time
	nodeID   string
	nodeName string
	action   string
	proto    string
	proc     string
	target   string
}

type alertLine struct {
	when   time.Time
	nodeID string
	text   string
}

type model struct {
	listenAddr string

	width, height int

	nodes        map[string]*nodeView
	events       []eventLine
	alerts       []alertLine
	prompt       *promptState
	promptQueue  []askRuleMsg
	selectedNode int

	statusMsg string
	statusTTL time.Time
}

func newModel(listenAddr string) model {
	return model{
		listenAddr: listenAddr,
		nodes:      map[string]*nodeView{},
	}
}

func (m model) Init() tea.Cmd {
	return tickEvery(time.Second)
}

func tickEvery(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.prompt != nil {
			return m.handlePromptKey(msg)
		}
		return m.handleMainKey(msg)

	case tickMsg:
		return m, tickEvery(time.Second)

	case nodeAddedMsg:
		nv, existed := m.nodes[msg.id]
		if !existed {
			nv = &nodeView{id: msg.id}
			m.nodes[msg.id] = nv
		}
		nv.peer = msg.peer
		nv.online = true
		nv.lastSeen = time.Now()
		if msg.cfg != nil {
			nv.name = msg.cfg.Name
			nv.version = msg.cfg.Version
		}
		m.flash("node connected: " + nv.label())
		return m, nil

	case nodeRemovedMsg:
		if nv, ok := m.nodes[msg.id]; ok {
			nv.online = false
			m.flash("node disconnected: " + nv.label())
		}
		return m, nil

	case pingMsg:
		if nv, ok := m.nodes[msg.id]; ok && msg.stats != nil {
			nv.connections = msg.stats.Connections
			nv.dropped = msg.stats.Dropped
			nv.lastSeen = time.Now()
		}
		return m, nil

	case eventMsg:
		line := eventLine{
			when:     msg.when,
			nodeID:   msg.id,
			nodeName: m.nodeName(msg.id),
		}
		if msg.rule != nil {
			line.action = msg.rule.Action
		}
		if msg.conn != nil {
			line.proc = msg.conn.ProcessPath
			line.proto = msg.conn.Protocol
			line.target = fmt.Sprintf("%s:%d", connHost(msg.conn), msg.conn.DstPort)
		}
		m.events = append(m.events, line)
		if len(m.events) > maxEvents {
			m.events = m.events[len(m.events)-maxEvents:]
		}
		return m, nil

	case alertMsg:
		txt := ""
		if msg.alert != nil {
			txt = msg.alert.GetText()
		}
		m.alerts = append(m.alerts, alertLine{when: time.Now(), nodeID: msg.id, text: txt})
		if len(m.alerts) > maxAlerts {
			m.alerts = m.alerts[len(m.alerts)-maxAlerts:]
		}
		m.flash("alert from " + m.nodeName(msg.id) + ": " + txt)
		return m, nil

	case askRuleMsg:
		if m.prompt != nil {
			m.promptQueue = append(m.promptQueue, msg)
			return m, nil
		}
		m.prompt = newPromptState(msg)
		return m, nil

	case promptCanceledMsg:
		id := string(msg)
		if m.prompt != nil && m.prompt.id == id {
			m.dismissPrompt()
			return m, nil
		}
		// Drop from queue if it's still waiting.
		filtered := m.promptQueue[:0]
		for _, q := range m.promptQueue {
			if q.promptID != id {
				filtered = append(filtered, q)
			}
		}
		m.promptQueue = filtered
		return m, nil

	case fatalMsg:
		m.flash(fmt.Sprintf("fatal: %v", msg.err))
		return m, tea.Quit
	}

	return m, nil
}

func (m *model) flash(s string) {
	m.statusMsg = s
	m.statusTTL = time.Now().Add(5 * time.Second)
}

func (m *model) dismissPrompt() {
	m.prompt = nil
	if len(m.promptQueue) > 0 {
		next := m.promptQueue[0]
		m.promptQueue = m.promptQueue[1:]
		m.prompt = newPromptState(next)
	}
}

func (m model) handleMainKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "j", "down":
		ids := m.sortedNodeIDs()
		if m.selectedNode < len(ids)-1 {
			m.selectedNode++
		}
	case "k", "up":
		if m.selectedNode > 0 {
			m.selectedNode--
		}
	case "c":
		m.events = nil
		m.flash("events cleared")
	}
	return m, nil
}

func (m model) sortedNodeIDs() []string {
	ids := make([]string, 0, len(m.nodes))
	for id := range m.nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (m model) nodeName(id string) string {
	if nv, ok := m.nodes[id]; ok && nv.name != "" {
		return nv.name
	}
	return id
}

func connHost(c *pb.Connection) string {
	if c.DstHost != "" {
		return c.DstHost
	}
	return c.DstIp
}
