package models

type Endpoint struct {
    ID         string `json:"id"`
    URL        string `json:"url"`
    Interval   int    `json:"interval"`
    Timeout    int    `json:"timeout"`
    LastStatus string `json:"last_status"`
}
