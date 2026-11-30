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

func GetActivity(endpoint, accessToken, to, from string) (domain.GetActivityResponse, error) {
	query := url.Values{"to": {to}, "from": {from}}
	req, err := http.NewRequest(
		http.MethodGet,
		fmt.Sprintf("%s/contributions/me/?%s", endpoint, query.Encode()),
		nil,
	)
	if err != nil {
		return domain.GetActivityResponse{}, fmt.Errorf("failed to initialize request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := httpclient.Client.Do(req)
	if err != nil {
		return domain.GetActivityResponse{}, fmt.Errorf("failed to get activity: %w", httpclient.ClassifyHTTPError(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return domain.GetActivityResponse{}, httpclient.ErrUnauthorized
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.GetActivityResponse{}, fmt.Errorf("failed to read get activity response: %w", httpclient.ClassifyHTTPError(err))
	}

	if resp.StatusCode > 299 {
		return domain.GetActivityResponse{}, fmt.Errorf("failed to get activity. received response status of '%d': %s", resp.StatusCode, string(body))
	}

	var activity domain.GetActivityResponse
	if err := json.Unmarshal(body, &activity); err != nil {
		return domain.GetActivityResponse{}, fmt.Errorf("failed to unmarshal activity from get request: %w", err)
	}

	return activity, nil
}
