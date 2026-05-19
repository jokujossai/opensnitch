package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"google.golang.org/grpc"

	pb "github.com/evilsocket/opensnitch/ui-tui/protocol"
)

func main() {
	addr := flag.String("listen", "unix:///tmp/osui.sock", "gRPC listen address: unix:///path/to/sock or host:port")
	flag.Parse()

	network, target, err := parseAddr(*addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if network == "unix" {
		_ = os.Remove(target)
	}
	lis, err := net.Listen(network, target)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}
	if network == "unix" {
		_ = os.Chmod(target, 0o660)
	}

	events := make(chan tea.Msg, 1024)
	srv := newServer(events)

	grpcSrv := grpc.NewServer(grpc.MaxRecvMsgSize(64 << 20))
	pb.RegisterUIServer(grpcSrv, srv)

	serveErr := make(chan error, 1)
	go func() { serveErr <- grpcSrv.Serve(lis) }()

	program := tea.NewProgram(newModel(*addr), tea.WithAltScreen(), tea.WithMouseCellMotion())

	// Bridge background events into the bubbletea program.
	go func() {
		for msg := range events {
			program.Send(msg)
		}
	}()

	// Surface a fatal gRPC serve error in the TUI then quit.
	go func() {
		if err := <-serveErr; err != nil {
			program.Send(fatalMsg{err: err})
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		program.Quit()
	}()

	if _, err := program.Run(); err != nil {
		log.Fatalf("tui: %v", err)
	}

	grpcSrv.GracefulStop()
	if network == "unix" {
		_ = os.Remove(target)
	}
}

// parseAddr accepts both "unix:///path" and "host:port" (default TCP).
func parseAddr(addr string) (network, target string, err error) {
	switch {
	case strings.HasPrefix(addr, "unix:///"):
		return "unix", strings.TrimPrefix(addr, "unix://"), nil
	case strings.HasPrefix(addr, "unix://"):
		return "unix", strings.TrimPrefix(addr, "unix://"), nil
	case strings.HasPrefix(addr, "unix:"):
		return "unix", strings.TrimPrefix(addr, "unix:"), nil
	case strings.Contains(addr, ":"):
		return "tcp", addr, nil
	default:
		return "", "", fmt.Errorf("invalid address %q (expected unix:///path or host:port)", addr)
	}
}
