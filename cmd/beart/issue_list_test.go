package main

import "testing"

func TestParseIssueListSortOrder(t *testing.T) {
	tests := []struct {
		name      string
		sort      string
		order     string
		wantSort  string
		wantOrder string
		wantErr   bool
	}{
		{name: "defaults", wantSort: "", wantOrder: ""},
		{name: "priority desc", sort: "priority", order: "desc", wantSort: "priority", wantOrder: "DESC"},
		{name: "due asc", sort: "due_date", order: "ASC", wantSort: "due_date", wantOrder: "ASC"},
		{name: "state importance", sort: "state_importance", wantSort: "state_importance"},
		{name: "unknown sort rejected", sort: "title", wantErr: true},
		{name: "unknown sort rejected (typo)", sort: "updated", wantErr: true},
		{name: "unknown order rejected", order: "sideways", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotSort, gotOrder, err := parseIssueListSortOrder(tc.sort, tc.order)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if gotSort != tc.wantSort || gotOrder != tc.wantOrder {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotSort, gotOrder, tc.wantSort, tc.wantOrder)
			}
		})
	}
}
