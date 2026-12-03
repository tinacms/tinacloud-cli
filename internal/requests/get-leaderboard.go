package requests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"tina.io/tinacloud-cli/internal/domain"
	"tina.io/tinacloud-cli/internal/httpclient"
)

type LeaderboardTarget string

const (
	Project      LeaderboardTarget = "project"
	Organization LeaderboardTarget = "org"
)

type LeaderboardQuery struct {
	From, To               string
	CompareFrom, CompareTo string
}

func GetLeaderboard(endpoint, accessToken, id string, target LeaderboardTarget, dates LeaderboardQuery) (domain.GetLeaderboardResponse, error) {
	if (dates.CompareFrom == "") != (dates.CompareTo == "") {
		return domain.GetLeaderboardResponse{}, fmt.Errorf("compareFrom and compareTo must be used together")
	}

	id, err := canonicalID(id)
	if err != nil {
		return domain.GetLeaderboardResponse{}, err
	}

	query := url.Values{"to": {dates.To}, "from": {dates.From}}
	if dates.CompareFrom != "" {
		query.Set("compareFrom", dates.CompareFrom)
		query.Set("compareTo", dates.CompareTo)
	}

	req, err := http.NewRequest(
		http.MethodGet,
		fmt.Sprintf("%s/leaderboard/%s/%s?%s", endpoint, target, id, query.Encode()),
		nil,
	)
	if err != nil {
		return domain.GetLeaderboardResponse{}, fmt.Errorf("failed to initialize request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := httpclient.Client.Do(req)
	if err != nil {
		return domain.GetLeaderboardResponse{}, fmt.Errorf("failed to get leaderboard: %w", httpclient.ClassifyHTTPError(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return domain.GetLeaderboardResponse{}, httpclient.ErrUnauthorized
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.GetLeaderboardResponse{}, fmt.Errorf("failed to read get projects response: %w", httpclient.ClassifyHTTPError(err))
	}

	if resp.StatusCode > 299 {
		return domain.GetLeaderboardResponse{}, fmt.Errorf("failed to get leaderboard. received response status of '%d': %s", resp.StatusCode, string(body))
	}

	var leaderboard domain.GetLeaderboardResponse
	if err := json.Unmarshal(body, &leaderboard); err != nil {
		return domain.GetLeaderboardResponse{}, fmt.Errorf("failed to unmarshal projects from get request: %w", err)
	}

	return leaderboard, nil
}
