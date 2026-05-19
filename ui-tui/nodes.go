package main

import (
	"sync"
	"time"

	pb "github.com/evilsocket/opensnitch/ui-tui/protocol"
)

// Node is the server-side view of one connected daemon. The notif channel
// is the only path the Notifications goroutine uses to deliver outbound
// notifications to the daemon; closing it ends that stream.
type Node struct {
	ID         string
	Peer       string
	Name       string
	Version    string
	LastSeen   time.Time
	Online     bool
	notif      chan *pb.Notification
	closeOnce  sync.Once
}

type Nodes struct {
	mu    sync.Mutex
	items map[string]*Node
}

func newNodes() *Nodes { return &Nodes{items: map[string]*Node{}} }

func (n *Nodes) addOrUpdate(id, peer string, cfg *pb.ClientConfig) *Node {
	n.mu.Lock()
	defer n.mu.Unlock()
	if existing, ok := n.items[id]; ok {
		existing.Peer = peer
		existing.LastSeen = time.Now()
		existing.Online = true
		if cfg != nil {
			existing.Name = cfg.Name
			existing.Version = cfg.Version
		}
		return existing
	}
	node := &Node{
		ID:       id,
		Peer:     peer,
		LastSeen: time.Now(),
		Online:   true,
		notif:    make(chan *pb.Notification, 32),
	}
	if cfg != nil {
		node.Name = cfg.Name
		node.Version = cfg.Version
	}
	n.items[id] = node
	return node
}

func (n *Nodes) get(id string) (*Node, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	node, ok := n.items[id]
	return node, ok
}

func (n *Nodes) remove(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if node, ok := n.items[id]; ok {
		node.closeOnce.Do(func() { close(node.notif) })
		delete(n.items, id)
	}
}

func (n *Nodes) touch(id string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if node, ok := n.items[id]; ok {
		node.LastSeen = time.Now()
	}
}
