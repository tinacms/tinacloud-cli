package requests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"tina.io/tinacloud-cli/internal/domain"
	"tina.io/tinacloud-cli/internal/httpclient"
)

func CreateToken(endpoint, accessToken, projectID string, body domain.PostV2TokenBody) (domain.Token, error) {
	projectID, err := canonicalID(projectID)
	if err != nil {
		return domain.Token{}, err
	}

	postBody, err := json.Marshal(body)
	if err != nil {
		return domain.Token{}, fmt.Errorf("failed to marshal request body: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/v2/apps/%s/tokens", endpoint, projectID), bytes.NewBuffer(postBody))
	if err != nil {
		return domain.Token{}, fmt.Errorf("failed to initialize request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpclient.Client.Do(req)
	if err != nil {
		return domain.Token{}, fmt.Errorf("failed to create token: %w", httpclient.ClassifyHTTPError(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return domain.Token{}, httpclient.ErrUnauthorized
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return domain.Token{}, fmt.Errorf("failed to read create token response: %w", httpclient.ClassifyHTTPError(err))
	}

	// The response body holds the token value on success only, so it is safe to echo here.
	if resp.StatusCode > 299 {
		return domain.Token{}, fmt.Errorf("failed to create token. received response status of '%d': %s", resp.StatusCode, string(respBody))
	}

	var token domain.Token
	if err := json.Unmarshal(respBody, &token); err != nil {
		return domain.Token{}, fmt.Errorf("failed to unmarshal token from create request: %w", err)
	}

	return token, nil
}
