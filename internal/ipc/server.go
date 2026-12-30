package ipc

import (
	"context"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/toman92/beart/internal/proto"
)

type Server struct {
	handler        proto.Handler
	tokenValidator TokenValidator
	limits         Limits
	listener       net.Listener
	wg             sync.WaitGroup
	mu             sync.Mutex
	conns          map[*connection]struct{}
	ctx            context.Context
	cancel         context.CancelFunc
	Name           string
	Version        string
}

func NewServer(socketPath string, handler proto.Handler, tv TokenValidator, limits Limits) (*Server, error) {
	// Always bind socketPath directly. Systemd socket activation (LISTEN_FDS) hands
	// off a listener whose filesystem path is unlinked, so beart/MCP/TUI cannot dial
	// by path even though ss shows a listener.

	// Before removing the existing socket, probe it to see if another daemon is
	// already listening. This is a defence-in-depth guard on top of the PID lock.
	if _, statErr := os.Stat(socketPath); statErr == nil {
		probeConn, dialErr := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
		if dialErr == nil {
			_ = probeConn.Close()
			return nil, fmt.Errorf(
				"another process is already listening on %s; "+
					"refusing to start a second daemon", socketPath,
			)
		}
	}

	if err := os.Remove(socketPath); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(socketPath, 0600); err != nil {
		_ = listener.Close()
		return nil, err
	}

	return NewServerWithListener(listener, handler, tv, limits), nil
}

// NewServerWithListener serves framed JSON-RPC on an existing listener (unix or TLS).
func NewServerWithListener(listener net.Listener, handler proto.Handler, tv TokenValidator, limits Limits) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		handler:        handler,
		tokenValidator: tv,
		limits:         limits,
		listener:       listener,
		conns:          make(map[*connection]struct{}),
		ctx:            ctx,
		cancel:         cancel,
		Name:           ServerName,
		Version:        ServerVersion,
	}
}

func (s *Server) Addr() net.Addr {
	return s.listener.Addr()
}

func (s *Server) Serve() error {
	for {
		rawConn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.ctx.Done():
				return s.ctx.Err()
			default:
				continue
			}
		}

		s.mu.Lock()
		if len(s.conns) >= s.limits.MaxConnections {
			s.mu.Unlock()
			_ = rawConn.Close()
			continue
		}
		conn := newConnection(s, rawConn)
		s.conns[conn] = struct{}{}
		s.mu.Unlock()

		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			conn.handle()
			s.removeConn(conn)
		}()
	}
}

func (s *Server) removeConn(conn *connection) {
	s.mu.Lock()
	delete(s.conns, conn)
	s.mu.Unlock()
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.cancel()
	_ = s.listener.Close()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) Notify(event proto.Notification) {
	s.mu.Lock()
	conns := make([]*connection, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.mu.Unlock()

	for _, conn := range conns {
		conn.enqueueNotify(event)
	}
}
