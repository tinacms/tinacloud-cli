package requests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"tina.io/tinacloud-cli/internal/domain"
	"tina.io/tinacloud-cli/internal/httpclient"
)

func GetPostHogToken(ctx context.Context, endpoint string) (domain.GetV2PostHogTokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/v2/posthog-token", endpoint), nil)
	if err != nil {
		return domain.GetV2PostHogTokenResponse{}, fmt.Errorf("failed to initialize request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := httpclient.Client.Do(req)
	if err != nil {
		return domain.GetV2PostHogTokenResponse{}, fmt.Errorf("failed to get posthog token: %w", httpclient.ClassifyHTTPError(err))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.GetV2PostHogTokenResponse{}, fmt.Errorf("failed to read get posthog token response: %w", httpclient.ClassifyHTTPError(err))
	}

	if resp.StatusCode > 299 {
		return domain.GetV2PostHogTokenResponse{}, fmt.Errorf("failed to get posthog token. received response status of '%d': %s", resp.StatusCode, string(body))
	}

	var token domain.GetV2PostHogTokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return domain.GetV2PostHogTokenResponse{}, fmt.Errorf("failed to unmarshal posthog token from get request: %w", err)
	}

	return token, nil
}
