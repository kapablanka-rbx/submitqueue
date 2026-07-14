package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type Client interface {
	MergePR(ctx context.Context, owner, repo string, prNumber int, sha string, method MergeMethod) error
	UpdateBranch(ctx context.Context, owner, repo string, prNumber int) error
	SetCommitStatus(ctx context.Context, owner, repo, sha string, status CommitStatus) error
	ListChangedFiles(ctx context.Context, owner, repo string, prNumber int) ([]string, error)
	PostComment(ctx context.Context, owner, repo string, prNumber int, body string) error
	GetPR(ctx context.Context, owner, repo string, prNumber int) (*PullRequest, error)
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

func (c *httpClient) MergePR(ctx context.Context, owner, repo string, prNumber int, sha string, method MergeMethod) error {
	url := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/merge", c.baseURL, owner, repo, prNumber)

	payload := map[string]string{
		"sha":          sha,
		"merge_method": string(method),
	}

	resp, err := c.doJSON(ctx, http.MethodPut, url, payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.responseError("MergePR", resp)
	}
	return nil
}

func (c *httpClient) UpdateBranch(ctx context.Context, owner, repo string, prNumber int) error {
	url := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/update-branch", c.baseURL, owner, repo, prNumber)

	resp, err := c.doJSON(ctx, http.MethodPut, url, map[string]string{})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		return c.responseError("UpdateBranch", resp)
	}
	return nil
}

func (c *httpClient) SetCommitStatus(ctx context.Context, owner, repo, sha string, status CommitStatus) error {
	url := fmt.Sprintf("%s/repos/%s/%s/statuses/%s", c.baseURL, owner, repo, sha)

	payload := map[string]string{
		"state":       string(status.State),
		"context":     status.Context,
		"description": status.Description,
		"target_url":  status.TargetURL,
	}

	resp, err := c.doJSON(ctx, http.MethodPost, url, payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return c.responseError("SetCommitStatus", resp)
	}
	return nil
}

func (c *httpClient) ListChangedFiles(ctx context.Context, owner, repo string, prNumber int) ([]string, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/files", c.baseURL, owner, repo, prNumber)

	resp, err := c.doJSON(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.responseError("ListChangedFiles", resp)
	}

	var files []struct {
		Filename string `json:"filename"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&files); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	filenames := make([]string, len(files))
	for i, f := range files {
		filenames[i] = f.Filename
	}
	return filenames, nil
}

func (c *httpClient) PostComment(ctx context.Context, owner, repo string, prNumber int, body string) error {
	url := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments", c.baseURL, owner, repo, prNumber)

	payload := map[string]string{
		"body": body,
	}

	resp, err := c.doJSON(ctx, http.MethodPost, url, payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return c.responseError("PostComment", resp)
	}
	return nil
}

func (c *httpClient) GetPR(ctx context.Context, owner, repo string, prNumber int) (*PullRequest, error) {
	url := fmt.Sprintf("%s/repos/%s/%s/pulls/%d", c.baseURL, owner, repo, prNumber)

	resp, err := c.doJSON(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.responseError("GetPR", resp)
	}

	var raw struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Mergeable *bool `json:"mergeable"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	labels := make([]string, len(raw.Labels))
	for i, l := range raw.Labels {
		labels[i] = l.Name
	}

	mergeable := raw.Mergeable != nil && *raw.Mergeable

	return &PullRequest{
		Number:     raw.Number,
		Owner:      owner,
		Repo:       repo,
		HeadSHA:    raw.Head.SHA,
		BaseBranch: raw.Base.Ref,
		Author:     raw.User.Login,
		Title:      raw.Title,
		Labels:     labels,
		Mergeable:  mergeable,
	}, nil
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
	req.Header.Set("Accept", "application/vnd.github+json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return c.httpClient.Do(req)
}

func (c *httpClient) responseError(operation string, resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("%s: unexpected status %d: %s", operation, resp.StatusCode, string(body))
}
