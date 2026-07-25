package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/ipc"
	"github.com/toman92/beart/internal/proto"
)

const (
	Name    = "beart-server"
	Version = "0.1.0"
)

// Config for a connected-mode beart-server instance.
type Config struct {
	ListenAddr    string
	DataDir       string
	TenantID      string
	TLSCertFile   string
	TLSKeyFile    string
	RatePerMinute int // 0 = default 120 (remote rate limit always enabled)
}

// Server is the sole-writer TLS process for Option G connected mode.
type Server struct {
	mu       sync.Mutex
	cfg      Config
	db       *core.DB
	store    *core.Store
	writer   *core.Writer
	handler  *core.CoreHandler
	ipc      *ipc.Server
	listener net.Listener
}

// BootstrapTokens are returned by NewForTest for security/integration tests.
type BootstrapTokens struct {
	AgentToken string
	UserToken  string
}

// New creates a TLS beart-server. TLS cert and key are required (no plaintext).
func New(cfg Config) (*Server, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	s, _, err := newServer(cfg, false)
	return s, err
}

// NewForTest bootstraps a fresh tenant and returns agent + user tokens for tests.
func NewForTest(cfg Config) (*Server, BootstrapTokens, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, BootstrapTokens{}, err
	}
	s, tokens, err := newServer(cfg, true)
	return s, tokens, err
}

func validateConfig(cfg Config) error {
	if cfg.ListenAddr == "" {
		return fmt.Errorf("listen address is required")
	}
	if cfg.DataDir == "" {
		return fmt.Errorf("data dir is required")
	}
	if cfg.TenantID == "" {
		return fmt.Errorf("tenant id is required")
	}
	if cfg.TLSCertFile == "" || cfg.TLSKeyFile == "" {
		return fmt.Errorf("TLS cert and key are required (plaintext remote listen is forbidden)")
	}
	return nil
}

func newServer(cfg Config, forTest bool) (*Server, BootstrapTokens, error) {
	tenantDir := TenantDir(cfg.DataDir, cfg.TenantID)
	if err := os.MkdirAll(tenantDir, 0700); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("create tenant dir: %w", err)
	}

	dbPath := filepath.Join(tenantDir, "data.db")
	hmacKey, tokens, err := ensureTenantDB(dbPath, forTest)
	if err != nil {
		return nil, BootstrapTokens{}, err
	}

	db, err := core.OpenDB(dbPath, 4)
	if err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("open db: %w", err)
	}

	store := core.NewStore()
	search := core.NewSearchEngine()
	rollup := core.NewRollupEngine(core.RollupConfig{MaxNestingDepth: 10})
	writer := core.NewWriter(db.Writer, store, rollup, hmacKey)
	handler := core.NewCoreHandler(db, store, search, writer, hmacKey)

	cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
	if err != nil {
		db.Close()
		return nil, BootstrapTokens{}, fmt.Errorf("load TLS cert: %w", err)
	}

	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	}

	ln, err := tls.Listen("tcp", cfg.ListenAddr, tlsCfg)
	if err != nil {
		db.Close()
		return nil, BootstrapTokens{}, fmt.Errorf("tls listen: %w", err)
	}

	tv := func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		actor, err := store.GetActorByToken(db.Readers[0], tokenHash)
		if err != nil {
			return proto.Actor{}, fmt.Errorf("actor not found: %w", err)
		}
		if !actor.Enabled {
			return proto.Actor{}, fmt.Errorf("actor disabled")
		}
		return *actor, nil
	}

	rpm := cfg.RatePerMinute
	if rpm <= 0 {
		rpm = 120
	}
	limits := ipc.Limits{
		MaxConnections:   64,
		MaxFrameSize:     4 * 1024 * 1024,
		RequestTimeout:   30 * time.Second,
		IdleTimeout:      5 * time.Minute,
		MaxSubQueue:      256,
		RateLimitEnabled: true,
		RatePerMinute:    rpm,
	}

	ipcSrv := ipc.NewServerWithListener(ln, handler, tv, limits)
	ipcSrv.Name = Name
	ipcSrv.Version = Version

	s := &Server{
		cfg:      cfg,
		db:       db,
		store:    store,
		writer:   writer,
		handler:  handler,
		ipc:      ipcSrv,
		listener: ln,
	}
	writer.SetNotifier(ipcSrv)
	writer.Start()

	return s, tokens, nil
}

// TenantDir returns the SQLite-per-tenant directory for tenantID.
func TenantDir(dataDir, tenantID string) string {
	return filepath.Join(dataDir, "tenants", tenantID)
}

// Addr returns the bound host:port (useful when ListenAddr uses :0).
func (s *Server) Addr() string {
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// Serve accepts TLS connections until Shutdown.
func (s *Server) Serve() error {
	slog.Info("beart_server_started",
		"version", Version,
		"addr", s.Addr(),
		"tenant", s.cfg.TenantID,
	)
	return s.ipc.Serve()
}

// Shutdown stops accepting connections and closes the tenant DB.
func (s *Server) Shutdown(ctx context.Context) error {
	slog.Info("beart_server_shutting_down")
	err := s.ipc.Shutdown(ctx)
	if s.db != nil {
		s.db.Close()
	}
	slog.Info("beart_server_stopped")
	return err
}

func ensureTenantDB(dbPath string, forceBootstrap bool) (hmacKey []byte, tokens BootstrapTokens, err error) {
	if _, err := os.Stat(dbPath); err == nil {
		if !forceBootstrap {
			key, err := loadHMACKey(dbPath)
			return key, BootstrapTokens{}, err
		}
		_ = os.Remove(dbPath)
		_ = os.Remove(dbPath + "-wal")
		_ = os.Remove(dbPath + "-shm")
		_ = os.Remove(hmacKeyPath(dbPath))
	}

	hmacKey = make([]byte, 32)
	if _, err := rand.Read(hmacKey); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("generate hmac key: %w", err)
	}

	agentTokBytes := make([]byte, 32)
	if _, err := rand.Read(agentTokBytes); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("generate agent token: %w", err)
	}
	agentToken := "bt_" + hex.EncodeToString(agentTokBytes)

	userTokBytes := make([]byte, 32)
	if _, err := rand.Read(userTokBytes); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("generate user token: %w", err)
	}
	userToken := "bt_" + hex.EncodeToString(userTokBytes)

	installID := core.NewUUIDv7()

	db, err := core.OpenDB(dbPath, 2)
	if err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("open db for bootstrap: %w", err)
	}
	defer db.Close()

	if err := core.RunMigrations(db.Writer); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("migrations: %w", err)
	}

	tx, err := db.Writer.Begin()
	if err != nil {
		return nil, BootstrapTokens{}, err
	}
	defer tx.Rollback()

	now := core.NowMS()
	userID := core.NewUUIDv7()
	agentID := core.NewUUIDv7()
	userCaps, _ := json.Marshal(proto.AllCapabilities())
	agentCaps, _ := json.Marshal(proto.DefaultAgentCapabilities())

	if _, err := tx.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, 'user', ?, ?, 1, ?, ?)`,
		userID, "user", tokenHash(userToken), string(userCaps), now, now,
	); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("seed user: %w", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, 'agent', ?, ?, 1, ?, ?)`,
		agentID, "test-agent", tokenHash(agentToken), string(agentCaps), now, now,
	); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("seed agent: %w", err)
	}

	if err := core.CreateGenesis(tx, hmacKey, installID); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("genesis: %w", err)
	}

	keyPath := hmacKeyPath(dbPath)
	if err := os.WriteFile(keyPath, []byte(hex.EncodeToString(hmacKey)), 0600); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("write hmac key: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, BootstrapTokens{}, err
	}

	tokenPath := filepath.Join(filepath.Dir(dbPath), "bootstrap-agent.token")
	if err := os.WriteFile(tokenPath, []byte(agentToken+"\n"), 0600); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("write bootstrap agent token: %w", err)
	}
	userTokenPath := filepath.Join(filepath.Dir(dbPath), "bootstrap-user.token")
	if err := os.WriteFile(userTokenPath, []byte(userToken+"\n"), 0600); err != nil {
		return nil, BootstrapTokens{}, fmt.Errorf("write bootstrap user token: %w", err)
	}
	slog.Info("tenant_bootstrapped",
		"db", dbPath,
		"agent_token_file", tokenPath,
		"user_token_file", userTokenPath,
	)

	return hmacKey, BootstrapTokens{AgentToken: agentToken, UserToken: userToken}, nil
}

func hmacKeyPath(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "hmac.key")
}

func loadHMACKey(dbPath string) ([]byte, error) {
	data, err := os.ReadFile(hmacKeyPath(dbPath))
	if err != nil {
		return nil, fmt.Errorf("read hmac key: %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, fmt.Errorf("decode hmac key: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("hmac key must be 32 bytes")
	}
	return key, nil
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
