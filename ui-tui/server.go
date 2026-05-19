package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	pb "github.com/evilsocket/opensnitch/ui-tui/protocol"
)

// clientNameMetaKey matches daemon/ui/notifications.go: withClientName().
// Daemons attach their hostname here so the TUI can disambiguate multiple
// daemons that share the same unix-socket transport peer (where
// peer.FromContext() reports "unix:" for every connection).
const clientNameMetaKey = "clientname"

type Server struct {
	pb.UnimplementedUIServer
	nodes  *Nodes
	events chan<- tea.Msg
}

func newServer(events chan<- tea.Msg) *Server {
	return &Server{nodes: newNodes(), events: events}
}

func (s *Server) Subscribe(ctx context.Context, cfg *pb.ClientConfig) (*pb.ClientConfig, error) {
	p := peerString(ctx)
	id := nodeID(ctx, p)
	s.nodes.addOrUpdate(id, p, cfg)
	s.events <- nodeAddedMsg{id: id, peer: p, cfg: cfg}
	// Echo the config back unmodified. (A richer UI would override
	// DefaultAction here, like the Qt UI does.)
	return cfg, nil
}

func (s *Server) Notifications(stream pb.UI_NotificationsServer) error {
	ctx := stream.Context()
	p := peerString(ctx)
	id := nodeID(ctx, p)

	node, ok := s.nodes.get(id)
	if !ok {
		// Subscribe must come first; without it we have no notif queue.
		return fmt.Errorf("notifications without subscribe for %s", id)
	}

	// Pump replies from daemon. We don't currently correlate them, but
	// we must drain to keep the stream alive.
	recvDone := make(chan struct{})
	go func() {
		defer close(recvDone)
		for {
			if _, err := stream.Recv(); err != nil {
				return
			}
		}
	}()

	defer func() {
		s.nodes.remove(id)
		s.events <- nodeRemovedMsg{id: id}
	}()

	for {
		select {
		case n, ok := <-node.notif:
			if !ok {
				return nil
			}
			if err := stream.Send(n); err != nil {
				return err
			}
		case <-recvDone:
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}

func (s *Server) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingReply, error) {
	p := peerString(ctx)
	id := nodeID(ctx, p)
	s.nodes.touch(id)
	s.events <- pingMsg{id: id, stats: req.Stats}
	if req.Stats != nil {
		for _, ev := range req.Stats.Events {
			s.events <- eventMsg{
				id:   id,
				when: time.Unix(0, ev.Unixnano),
				conn: ev.Connection,
				rule: ev.Rule,
			}
		}
	}
	return &pb.PingReply{Id: req.Id}, nil
}

func (s *Server) PostAlert(ctx context.Context, a *pb.Alert) (*pb.MsgResponse, error) {
	p := peerString(ctx)
	id := nodeID(ctx, p)
	s.events <- alertMsg{id: id, alert: a}
	return &pb.MsgResponse{Id: 0}, nil
}

func (s *Server) AskRule(ctx context.Context, conn *pb.Connection) (*pb.Rule, error) {
	p := peerString(ctx)
	id := nodeID(ctx, p)

	promptID := fmt.Sprintf("p-%d", time.Now().UnixNano())
	reply := make(chan *pb.Rule, 1)
	s.events <- askRuleMsg{
		promptID: promptID,
		nodeID:   id,
		conn:     conn,
		reply:    reply,
	}

	select {
	case r := <-reply:
		return r, nil
	case <-ctx.Done():
		// Daemon gave up (timeout / shutdown). Tell the TUI to dismiss
		// the prompt if it's still showing it.
		s.events <- promptCanceledMsg(promptID)
		return nil, ctx.Err()
	}
}

// nodeID returns a stable identity for the calling daemon. See the
// matching daemon-side change in daemon/ui/notifications.go — daemons
// >= the multi-daemon-same-socket fix send 'clientname' metadata.
func nodeID(ctx context.Context, peer string) string {
	if strings.HasPrefix(peer, "unix:") {
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if v := md.Get(clientNameMetaKey); len(v) > 0 && v[0] != "" {
				return "unix:" + v[0]
			}
		}
		// Legacy daemon with no metadata: fall back to the constant key
		// the Qt UI used. Two such daemons will still collide — they
		// must upgrade to be told apart.
		return "unix:/local"
	}
	return peer
}

func peerString(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return ""
	}
	addr := p.Addr.String()
	if addr == "" {
		return p.Addr.Network() + ":"
	}
	return p.Addr.Network() + ":" + addr
}

