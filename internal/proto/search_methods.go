package proto

type SearchIssuesParams struct {
	Query string `json:"query"`
	PageRequest
}

type SearchResult struct {
	Issue   *Issue  `json:"issue"`
	Snippet string  `json:"snippet"`
	Rank    float64 `json:"rank"`
}
