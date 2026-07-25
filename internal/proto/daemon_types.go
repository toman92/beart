package proto

type BackupInfo struct {
	At string `json:"at"`
	Ok bool   `json:"ok"`
}

// DaemonBackupResult is returned by daemon.backup after an online snapshot.
type DaemonBackupResult struct {
	Path     string `json:"path"`
	Verified bool   `json:"verified"`
	At       string `json:"at"`
}

type DaemonStatusResult struct {
	Version              string      `json:"version"`
	UptimeSeconds        int64       `json:"uptime_seconds"`
	ConnCount            int         `json:"conn_count"`
	DBSizeBytes          int64       `json:"db_size_bytes"`
	LastBackup           *BackupInfo `json:"last_backup,omitempty"`
	SchemaVersion        int         `json:"schema_version"`
	ChainStatus          string      `json:"chain_status"`
	ProtocolVersionRange [2]int      `json:"protocol_version_range"`
}
