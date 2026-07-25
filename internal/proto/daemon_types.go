package proto

type BackupInfo struct {
	At string `json:"at"`
	Ok bool   `json:"ok"`
}

// OffsiteBackupInfo reports the last/current offsite push after a local backup (BRT-36).
type OffsiteBackupInfo struct {
	Attempted bool   `json:"attempted"`
	OK        bool   `json:"ok"`
	Backend   string `json:"backend,omitempty"`
	Error     string `json:"error,omitempty"`
}

// DaemonBackupResult is returned by daemon.backup after an online snapshot.
type DaemonBackupResult struct {
	Path     string             `json:"path"`
	Verified bool               `json:"verified"`
	At       string             `json:"at"`
	Offsite  *OffsiteBackupInfo `json:"offsite,omitempty"`
}

type DaemonStatusResult struct {
	Version              string             `json:"version"`
	UptimeSeconds        int64              `json:"uptime_seconds"`
	ConnCount            int                `json:"conn_count"`
	DBSizeBytes          int64              `json:"db_size_bytes"`
	LastBackup           *BackupInfo        `json:"last_backup,omitempty"`
	LastOffsite          *OffsiteBackupInfo `json:"last_offsite,omitempty"`
	SchemaVersion        int                `json:"schema_version"`
	ChainStatus          string             `json:"chain_status"`
	ProtocolVersionRange [2]int             `json:"protocol_version_range"`
}
