package daemon

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/toman92/beart/internal/core"
	"github.com/toman92/beart/internal/ipc"
	"github.com/toman92/beart/internal/proto"
)

const Version = "0.1.0"

type Daemon struct {
	mu            sync.Mutex
	cfg           *Config
	cfgPath       string
	secrets       *FirstRunSecrets
	db            *core.DB
	store         *core.Store
	search        *core.SearchEngine
	rollup        *core.RollupEngine
	writer        *core.Writer
	handler       *core.CoreHandler
	server        *ipc.Server
	backupManager *BackupManager
	pidLock       *PIDLock
	startedAt     time.Time
	readOnly      bool
	chainStatus   string
	connCount     int
	schemaVersion int
}

func NewDaemon(cfgPath string) (*Daemon, error) {
	cfg, secrets, err := LoadConfigWithSecrets(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	// Acquire exclusive PID lock before doing anything else.
	// This guarantees only one daemon instance can ever run.
	dataDir := ResolveDataDir(cfg.Daemon.DataDir)
	if err := EnsureDirs(dataDir, filepath.Dir(ResolveSocketPath(cfg.Daemon.SocketPath))); err != nil {
		return nil, fmt.Errorf("ensure dirs: %w", err)
	}

	pidLock, err := AcquirePIDLock(dataDir)
	if err != nil {
		return nil, fmt.Errorf("single instance check: %w", err)
	}

	d := &Daemon{
		cfg:         cfg,
		cfgPath:     ResolveConfigPath(cfgPath),
		secrets:     secrets,
		pidLock:     pidLock,
		startedAt:   time.Now(),
		chainStatus: "ok",
	}

	if err := d.initDB(); err != nil {
		pidLock.Release()
		return nil, fmt.Errorf("init db: %w", err)
	}

	if err := d.verifyChain(); err != nil {
		pidLock.Release()
		return nil, fmt.Errorf("chain verify: %w", err)
	}

	if err := d.initServices(); err != nil {
		pidLock.Release()
		return nil, fmt.Errorf("init services: %w", err)
	}

	if err := d.startIPCServer(); err != nil {
		pidLock.Release()
		return nil, fmt.Errorf("start ipc: %w", err)
	}

	d.startBackupScheduler()

	return d, nil
}

func (d *Daemon) initDB() error {
	dataDir := ResolveDataDir(d.cfg.Daemon.DataDir)

	dbPath := filepath.Join(dataDir, "data.db")
	db, err := core.OpenDB(dbPath, 4)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	d.db = db

	if err := runInitMigrations(db.Writer); err != nil {
		db.Close()
		return fmt.Errorf("run migrations: %w", err)
	}

	return nil
}

func (d *Daemon) verifyChain() error {
	result, err := core.VerifyChain(d.db.Writer, d.secrets.HMACKey)
	if err != nil {
		slog.Warn("chain_verify_error", "error", err.Error())
		d.chainStatus = "unknown"
		return nil
	}
	if !result.Ok {
		d.chainStatus = "broken"
		d.readOnly = true
		LogChainStatus("broken", result.BrokenCount)
		slog.Warn("chain_tamper_detected",
			"first_broken", result.FirstBrokenActivityID,
			"broken_count", result.BrokenCount,
		)
		if d.cfg.Security.FailClosedOnTamper {
			return fmt.Errorf("chain integrity check failed and fail_closed_on_tamper is set")
		}
	}
	return nil
}

func (d *Daemon) initServices() error {
	d.store = core.NewStore()
	d.search = core.NewSearchEngine()

	rollupCfg := core.RollupConfig{
		MaxNestingDepth: d.cfg.Limits.MaxNestingDepth,
	}
	d.rollup = core.NewRollupEngine(rollupCfg)

	d.writer = core.NewWriter(d.db.Writer, d.store, d.rollup, d.secrets.HMACKey)
	d.writer.SetNotifier(d)
	d.writer.Start()

	d.handler = core.NewCoreHandler(d.db, d.store, d.search, d.writer, d.secrets.HMACKey)
	return nil
}

func (d *Daemon) startIPCServer() error {
	socketPath := ResolveSocketPath(d.cfg.Daemon.SocketPath)

	tv := d.makeTokenValidator()

	ipcLimits := ipc.Limits{
		MaxConnections:   d.cfg.Daemon.MaxConnections,
		MaxFrameSize:     int(d.cfg.Limits.FrameMax.Bytes),
		RequestTimeout:   d.cfg.Daemon.RequestTimeout.Duration,
		IdleTimeout:      d.cfg.Daemon.IdleTimeout.Duration,
		MaxSubQueue:      256,
		RateLimitEnabled: d.cfg.RateLimit.Enabled,
		RatePerMinute:    d.cfg.RateLimit.PerActorWritesPerMin,
	}

	srv, err := ipc.NewServer(socketPath, d, tv, ipcLimits)
	if err != nil {
		return fmt.Errorf("create ipc server: %w", err)
	}
	d.server = srv
	return nil
}

func (d *Daemon) makeTokenValidator() ipc.TokenValidator {
	return func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		rdb := d.db.Readers[0]
		actor, err := d.store.GetActorByToken(rdb, tokenHash)
		if err != nil {
			return proto.Actor{}, fmt.Errorf("actor not found: %w", err)
		}
		if !actor.Enabled {
			return proto.Actor{}, fmt.Errorf("actor disabled")
		}
		return *actor, nil
	}
}

func (d *Daemon) startBackupScheduler() {
	d.backupManager = NewBackupManagerWithOptions(BackupManagerOptions{
		DB:         d.db.Writer,
		Backup:     d.cfg.Backup,
		Offsite:    d.cfg.Offsite,
		DataDir:    ResolveDataDir(d.cfg.Daemon.DataDir),
		ConfigPath: d.cfgPath,
		HMACKey:    d.secrets.HMACKey,
	})
	d.backupManager.Start()
}

func (d *Daemon) Serve() error {
	slog.Info("daemon_started",
		"version", Version,
		"read_only", d.readOnly,
		"chain_status", d.chainStatus,
	)
	return d.server.Serve()
}

func (d *Daemon) Shutdown(ctx context.Context) error {
	slog.Info("daemon_shutting_down")
	d.backupManager.Stop()

	if err := d.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}

	if d.db != nil {
		d.db.Close()
	}

	// Release PID lock last so no other daemon can start until we're fully shut down.
	if d.pidLock != nil {
		d.pidLock.Release()
	}

	slog.Info("daemon_stopped")
	return nil
}

func (d *Daemon) Handle(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	if req.Method == proto.MethodDaemonStatus {
		return d.handleDaemonStatus(ctx, rc, req)
	}
	if req.Method == proto.MethodDaemonBackup {
		return d.handleDaemonBackup(ctx, rc, req)
	}

	if d.readOnly && !isReadMethod(req.Method) {
		return nil, proto.ErrAuditTamper("daemon is in read-only mode due to chain integrity failure")
	}

	return d.handler.Handle(ctx, rc, req)
}

func (d *Daemon) Notify(event proto.Notification) {
	if d.server != nil {
		d.server.Notify(event)
	}
}

func isReadMethod(method string) bool {
	readMethods := map[string]bool{
		proto.MethodDaemonStatus:        true,
		proto.MethodProjectGet:          true,
		proto.MethodProjectList:         true,
		proto.MethodIssueGet:            true,
		proto.MethodIssueGetTree:        true,
		proto.MethodIssueList:           true,
		proto.MethodDependencyList:      true,
		proto.MethodCommentList:         true,
		proto.MethodCommentGet:          true,
		proto.MethodSearchIssues:        true,
		proto.MethodAuditVerify:         true,
		proto.MethodAuditListActivities: true,
		proto.MethodLabelGet:            true,
		proto.MethodLabelList:           true,
		proto.MethodIterationGet:        true,
		proto.MethodIterationList:       true,
		proto.MethodAgentList:           true,
	}
	return readMethods[method]
}

func (d *Daemon) handleDaemonStatus(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	lastBackupAt, lastBackupOK := d.backupManager.LastBackup()

	uptime := int64(time.Since(d.startedAt).Seconds())

	dataDir := ResolveDataDir(d.cfg.Daemon.DataDir)
	dbPath := filepath.Join(dataDir, "data.db")
	var dbSize int64
	if info, err := os.Stat(dbPath); err == nil {
		dbSize = info.Size()
	}

	schemaVersion := 0
	if err := d.db.Writer.QueryRow("PRAGMA user_version").Scan(&schemaVersion); err != nil {
		slog.Warn("schema_version_read_failed", "error", err.Error())
	}

	var lastBackup *proto.BackupInfo
	if lastBackupAt != "" {
		lastBackup = &proto.BackupInfo{
			At: lastBackupAt,
			Ok: lastBackupOK,
		}
	}

	result := proto.DaemonStatusResult{
		Version:              Version,
		UptimeSeconds:        uptime,
		ConnCount:            d.getConnCount(),
		DBSizeBytes:          dbSize,
		LastBackup:           lastBackup,
		SchemaVersion:        schemaVersion,
		ChainStatus:          d.chainStatus,
		ProtocolVersionRange: [2]int{proto.ProtocolVersionMin, proto.ProtocolVersionMax},
		LastOffsite:          offsiteInfoFromResult(d.backupManager.LastOffsite()),
	}

	return replyJSON(result)
}

func (d *Daemon) handleDaemonBackup(ctx context.Context, rc proto.RequestContext, req proto.Request) (json.RawMessage, *proto.RPCError) {
	if d.backupManager == nil {
		return nil, proto.ErrInternal("backup manager not initialized")
	}

	path, err := d.backupManager.RunBackup(ctx)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}

	at, ok := d.backupManager.LastBackup()
	result := proto.DaemonBackupResult{
		Path:     path,
		Verified: ok,
		At:       at,
		Offsite:  offsiteInfoFromResult(d.backupManager.LastOffsite()),
	}
	return replyJSON(result)
}

func offsiteInfoFromResult(r OffsitePushResult) *proto.OffsiteBackupInfo {
	if !r.Attempted && r.Error == "" && r.Backend == "" {
		return nil
	}
	info := &proto.OffsiteBackupInfo{
		Attempted: r.Attempted,
		OK:        r.OK,
		Backend:   r.Backend,
		Error:     r.Error,
	}
	return info
}

func (d *Daemon) setConnCount(n int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.connCount = n
}

func (d *Daemon) getConnCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.connCount
}

func replyJSON(v any) (json.RawMessage, *proto.RPCError) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, proto.ErrInternal(err.Error())
	}
	return data, nil
}

func TokenValidatorFromStore(store *core.Store, readers []*sql.DB) ipc.TokenValidator {
	return func(ctx context.Context, tokenHash string) (proto.Actor, error) {
		rdb := readers[0]
		actor, err := store.GetActorByToken(rdb, tokenHash)
		if err != nil {
			return proto.Actor{}, fmt.Errorf("actor not found: %w", err)
		}
		if !actor.Enabled {
			return proto.Actor{}, fmt.Errorf("actor disabled")
		}
		return *actor, nil
	}
}
