package teamcity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Client interface {
	TriggerBuild(ctx context.Context, req TriggerRequest) (*QueuedBuild, error)
	CancelBuild(ctx context.Context, buildID string, comment string) error
	GetBuild(ctx context.Context, buildID string) (*Build, error)
	GetBuildStatus(ctx context.Context, buildID string) (BuildStatus, error)
}

type httpClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewClient(baseURL, token string) Client {
	return &httpClient{
		baseURL:    baseURL,
		token:      token,
		httpClient: &http.Client{},
	}
}

func (c *httpClient) TriggerBuild(ctx context.Context, req TriggerRequest) (*QueuedBuild, error) {
	url := c.baseURL + "/app/rest/buildQueue"

	payload := buildTriggerPayload(req)

	resp, err := c.doJSON(ctx, http.MethodPost, url, payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.responseError("TriggerBuild", resp)
	}

	var result struct {
		ID          int    `json:"id"`
		BuildTypeID string `json:"buildTypeId"`
		WebURL      string `json:"webUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding trigger response: %w", err)
	}

	return &QueuedBuild{
		ID:          strconv.Itoa(result.ID),
		BuildTypeID: result.BuildTypeID,
		WebURL:      result.WebURL,
	}, nil
}

func (c *httpClient) CancelBuild(ctx context.Context, buildID string, comment string) error {
	url := fmt.Sprintf("%s/app/rest/builds/id:%s", c.baseURL, buildID)

	payload := map[string]any{
		"comment":            comment,
		"readdIntoQueue":     false,
		"readIntoQueue":      false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling cancel request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/cancel", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating cancel request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("executing cancel request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return c.responseError("CancelBuild", resp)
	}
	return nil
}

func (c *httpClient) GetBuild(ctx context.Context, buildID string) (*Build, error) {
	url := fmt.Sprintf("%s/app/rest/builds/id:%s", c.baseURL, buildID)

	resp, err := c.doJSON(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.responseError("GetBuild", resp)
	}

	var raw struct {
		ID          int    `json:"id"`
		BuildTypeID string `json:"buildTypeId"`
		State       string `json:"state"`
		Status      string `json:"status"`
		Number      string `json:"number"`
		StartDate   string `json:"startDate"`
		FinishDate  string `json:"finishDate"`
		BranchName  string `json:"branchName"`
		WebURL      string `json:"webUrl"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decoding build response: %w", err)
	}

	build := &Build{
		ID:          strconv.Itoa(raw.ID),
		BuildTypeID: raw.BuildTypeID,
		Status:      parseBuildStatus(raw.State, raw.Status),
		Number:      raw.Number,
		BranchName:  raw.BranchName,
		WebURL:      raw.WebURL,
	}

	if raw.StartDate != "" {
		t := parseTeamCityDate(raw.StartDate)
		build.StartDate = &t
	}
	if raw.FinishDate != "" {
		t := parseTeamCityDate(raw.FinishDate)
		build.FinishDate = &t
	}

	return build, nil
}

func (c *httpClient) GetBuildStatus(ctx context.Context, buildID string) (BuildStatus, error) {
	build, err := c.GetBuild(ctx, buildID)
	if err != nil {
		return BuildQueued, err
	}
	return build.Status, nil
}

func (c *httpClient) doJSON(ctx context.Context, method, url string, payload any) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshaling request body: %w", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return c.httpClient.Do(req)
}

func (c *httpClient) responseError(operation string, resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("%s: unexpected status %d: %s", operation, resp.StatusCode, string(body))
}

func buildTriggerPayload(req TriggerRequest) map[string]any {
	payload := map[string]any{
		"buildType": map[string]string{
			"id": req.BuildTypeID,
		},
	}

	if req.BranchName != "" {
		payload["branchName"] = req.BranchName
	}

	if req.Comment != "" {
		payload["comment"] = map[string]string{
			"text": req.Comment,
		}
	}

	if len(req.Properties) > 0 {
		props := make([]map[string]string, 0, len(req.Properties))
		for k, v := range req.Properties {
			props = append(props, map[string]string{
				"name":  k,
				"value": v,
			})
		}
		payload["properties"] = map[string]any{
			"property": props,
		}
	}

	return payload
}

func parseBuildStatus(state, status string) BuildStatus {
	switch state {
	case "queued":
		return BuildQueued
	case "running":
		return BuildRunning
	case "finished":
		switch status {
		case "SUCCESS":
			return BuildSuccess
		case "FAILURE":
			return BuildFailure
		default:
			return BuildCancelled
		}
	default:
		return BuildQueued
	}
}

func parseTeamCityDate(s string) time.Time {
	t, _ := time.Parse("20060102T150405-0700", s)
	return t
}
