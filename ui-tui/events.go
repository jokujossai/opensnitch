package main

import (
	"time"

	pb "github.com/evilsocket/opensnitch/ui-tui/protocol"
)

// Messages from the gRPC server to the bubbletea program.

type nodeAddedMsg struct {
	id   string
	peer string
	cfg  *pb.ClientConfig
}

type nodeRemovedMsg struct {
	id string
}

type pingMsg struct {
	id    string
	stats *pb.Statistics
}

type alertMsg struct {
	id    string
	alert *pb.Alert
}

type eventMsg struct {
	id   string
	when time.Time
	conn *pb.Connection
	rule *pb.Rule
}

// askRuleMsg asks the TUI to make an allow/deny decision. The TUI must
// write exactly one value to reply (use nil to fall back to the daemon's
// default action). The send is non-blocking because reply is buffered.
type askRuleMsg struct {
	promptID string
	nodeID   string
	conn     *pb.Connection
	reply    chan<- *pb.Rule
}

// promptCanceledMsg fires when the daemon-side AskRule context dies
// (timeout, daemon shutdown). The TUI drops any prompt whose id matches.
type promptCanceledMsg string

type fatalMsg struct{ err error }

type tickMsg time.Time
