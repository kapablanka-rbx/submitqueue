package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func ValidateSignature(payload []byte, signature string, secret []byte) bool {
	if !strings.HasPrefix(signature, "sha256=") {
		return false
	}

	sigBytes, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	expected := mac.Sum(nil)

	return hmac.Equal(sigBytes, expected)
}

func ParseEvent(r *http.Request, secret []byte) (*WebhookEvent, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("reading request body: %w", err)
	}
	defer r.Body.Close()

	signature := r.Header.Get("X-Hub-Signature-256")
	if !ValidateSignature(body, signature, secret) {
		return nil, fmt.Errorf("invalid webhook signature")
	}

	eventType := r.Header.Get("X-GitHub-Event")
	deliveryID := r.Header.Get("X-GitHub-Delivery")

	var raw struct {
		Action      string `json:"action"`
		PullRequest *struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			Head   struct {
				SHA string `json:"sha"`
			} `json:"head"`
			Base struct {
				Ref  string `json:"ref"`
				Repo struct {
					Name  string `json:"name"`
					Owner struct {
						Login string `json:"login"`
					} `json:"owner"`
				} `json:"repo"`
			} `json:"base"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
			Labels []struct {
				Name string `json:"name"`
			} `json:"labels"`
			Mergeable *bool `json:"mergeable"`
		} `json:"pull_request"`
	}

	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parsing webhook payload: %w", err)
	}

	event := &WebhookEvent{
		Type:       eventType,
		Action:     raw.Action,
		DeliveryID: deliveryID,
		Raw:        json.RawMessage(body),
	}

	if raw.PullRequest != nil {
		labels := make([]string, len(raw.PullRequest.Labels))
		for i, l := range raw.PullRequest.Labels {
			labels[i] = l.Name
		}

		mergeable := raw.PullRequest.Mergeable != nil && *raw.PullRequest.Mergeable

		event.PR = &PullRequest{
			Number:     raw.PullRequest.Number,
			Owner:      raw.PullRequest.Base.Repo.Owner.Login,
			Repo:       raw.PullRequest.Base.Repo.Name,
			HeadSHA:    raw.PullRequest.Head.SHA,
			BaseBranch: raw.PullRequest.Base.Ref,
			Author:     raw.PullRequest.User.Login,
			Title:      raw.PullRequest.Title,
			Labels:     labels,
			Mergeable:  mergeable,
		}
	}

	return event, nil
}

type EventHandler func(*WebhookEvent)

type WebhookHandler struct {
	secret  []byte
	handler EventHandler
}

func NewWebhookHandler(secret []byte, handler EventHandler) *WebhookHandler {
	return &WebhookHandler{
		secret:  secret,
		handler: handler,
	}
}

func (wh *WebhookHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	signature := r.Header.Get("X-Hub-Signature-256")
	if !ValidateSignature(body, signature, wh.secret) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	eventType := r.Header.Get("X-GitHub-Event")
	deliveryID := r.Header.Get("X-GitHub-Delivery")

	var raw struct {
		Action      string `json:"action"`
		PullRequest *struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			Head   struct {
				SHA string `json:"sha"`
			} `json:"head"`
			Base struct {
				Ref  string `json:"ref"`
				Repo struct {
					Name  string `json:"name"`
					Owner struct {
						Login string `json:"login"`
					} `json:"owner"`
				} `json:"repo"`
			} `json:"base"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
			Labels []struct {
				Name string `json:"name"`
			} `json:"labels"`
			Mergeable *bool `json:"mergeable"`
		} `json:"pull_request"`
	}

	if err := json.Unmarshal(body, &raw); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}

	event := &WebhookEvent{
		Type:       eventType,
		Action:     raw.Action,
		DeliveryID: deliveryID,
		Raw:        json.RawMessage(body),
	}

	if raw.PullRequest != nil {
		labels := make([]string, len(raw.PullRequest.Labels))
		for i, l := range raw.PullRequest.Labels {
			labels[i] = l.Name
		}

		mergeable := raw.PullRequest.Mergeable != nil && *raw.PullRequest.Mergeable

		event.PR = &PullRequest{
			Number:     raw.PullRequest.Number,
			Owner:      raw.PullRequest.Base.Repo.Owner.Login,
			Repo:       raw.PullRequest.Base.Repo.Name,
			HeadSHA:    raw.PullRequest.Head.SHA,
			BaseBranch: raw.PullRequest.Base.Ref,
			Author:     raw.PullRequest.User.Login,
			Title:      raw.PullRequest.Title,
			Labels:     labels,
			Mergeable:  mergeable,
		}
	}

	w.WriteHeader(http.StatusOK)
	wh.handler(event)
}
