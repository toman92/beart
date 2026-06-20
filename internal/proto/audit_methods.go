package proto

type AuditVerifyResult struct {
	Ok                     bool     `json:"ok"`
	VerifiedCount          int      `json:"verified_count"`
	FirstBrokenActivityID  *string  `json:"first_broken_activity_id,omitempty"`
	BrokenCount            int      `json:"broken_count"`
	AffectedIssueIDs       []string `json:"affected_issue_ids,omitempty"`
}

type AuditListActivitiesParams struct {
	IssueID string `json:"issue_id,omitempty"`
	PageRequest
}
