package domain

type ProjectCount struct {
    ProjectID string `json:"projectId"`
    OrgID     string `json:"orgId"`
    Count     int    `json:"count"`
}

type DailyCount struct {
    Day      string         `json:"day"`
    Count    int            `json:"count"`
    Projects []ProjectCount `json:"projects"`
}

type GetActivityResponse struct {
    From  string       `json:"from"`
    To    string       `json:"to"`
    Total int          `json:"total"`
    Days  []DailyCount `json:"days"`
}