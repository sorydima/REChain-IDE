package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"rechain-ide/shared/logging"
)

// VCSRepository represents a version control repository
type VCSRepository struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	FullName    string    `json:"full_name"`
	Description string    `json:"description"`
	URL         string    `json:"url"`
	CloneURL    string    `json:"clone_url"`
	SSHURL      string    `json:"ssh_url"`
	Private     bool      `json:"private"`
	Owner       VCSUser   `json:"owner"`
	DefaultBranch string  `json:"default_branch"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	PushedAt    time.Time `json:"pushed_at,omitempty"`
	Size        int64     `json:"size"`
	Stars       int       `json:"stars,omitempty"`
	Forks       int       `json:"forks,omitempty"`
	OpenIssues  int       `json:"open_issues,omitempty"`
}

// VCSUser represents a user in a version control system
type VCSUser struct {
	ID        string `json:"id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	AvatarURL string `json:"avatar_url"`
	URL       string `json:"url"`
}

// VCSBranch represents a branch in a repository
type VCSBranch struct {
	Name   string `json:"name"`
	Commit VCSCommit `json:"commit"`
	Protected bool `json:"protected,omitempty"`
}

// VCSCommit represents a commit in a repository
type VCSCommit struct {
	ID        string    `json:"id"`
	Message   string    `json:"message"`
	Author    VCSAuthor `json:"author"`
	Committer VCSAuthor `json:"committer"`
	Timestamp time.Time `json:"timestamp"`
	URL       string    `json:"url"`
}

// VCSAuthor represents an author or committer
type VCSAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Date  time.Time `json:"date"`
}

// VCSPullRequest represents a pull request
type VCSPullRequest struct {
	ID          int       `json:"id"`
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	State       string    `json:"state"` // "open", "closed", "merged"
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	ClosedAt    time.Time `json:"closed_at,omitempty"`
	MergedAt    time.Time `json:"merged_at,omitempty"`
	User        VCSUser   `json:"user"`
	Head        VCSBranchRef `json:"head"`
	Base        VCSBranchRef `json:"base"`
	Mergeable   bool      `json:"mergeable,omitempty"`
	Merged      bool      `json:"merged"`
}

// VCSBranchRef represents a branch reference in a pull request
type VCSBranchRef struct {
	Label string     `json:"label"`
	Ref   string     `json:"ref"`
	SHA   string     `json:"sha"`
	User  VCSUser    `json:"user"`
	Repo  VCSRepository `json:"repo,omitempty"`
}

// VCSFile represents a file in a repository
type VCSFile struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Type        string `json:"type"` // "file", "dir", "symlink"
	Size        int64  `json:"size,omitempty"`
	Content     string `json:"content,omitempty"`
	Encoding    string `json:"encoding,omitempty"`
	SHA         string `json:"sha"`
	URL         string `json:"url"`
	DownloadURL string `json:"download_url,omitempty"`
}

// VCSWebhook represents a webhook configuration
type VCSWebhook struct {
	ID     int      `json:"id"`
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Active bool     `json:"active"`
}

// VCSServiceClient is a specialized client for version control services
type VCSServiceClient struct {
	*BaseHTTPClient
}

// NewVCSServiceClient creates a new VCS service client
func NewVCSServiceClient(config *ServiceConfig, logger logging.Logger) *VCSServiceClient {
	baseClient := NewBaseHTTPClient(config, logger)
	return &VCSServiceClient{
		BaseHTTPClient: baseClient,
	}
}

// GetRepository gets a repository by owner and name
func (c *VCSServiceClient) GetRepository(ctx context.Context, owner, repo string) (*VCSRepository, error) {
	var path string
	switch c.config.Provider {
	case "github":
		path = fmt.Sprintf("/repos/%s/%s", owner, repo)
	case "gitlab":
		path = fmt.Sprintf("/projects/%s%%2F%s", owner, repo)
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get repository: %w", err)
	}
	
	var repository VCSRepository
	if err := json.Unmarshal(resp.Body, &repository); err != nil {
		return nil, fmt.Errorf("failed to parse repository response: %w", err)
	}
	
	return &repository, nil
}

// ListRepositories lists repositories for the authenticated user
func (c *VCSServiceClient) ListRepositories(ctx context.Context, page, perPage int) ([]VCSRepository, error) {
	var path string
	switch c.config.Provider {
	case "github":
		path = "/user/repos"
	case "gitlab":
		path = "/projects"
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	// Add pagination parameters
	// In a real implementation, we would add query parameters
	
	resp, err := c.Execute(ctx, "GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list repositories: %w", err)
	}
	
	var repositories []VCSRepository
	if err := json.Unmarshal(resp.Body, &repositories); err != nil {
		return nil, fmt.Errorf("failed to parse repositories response: %w", err)
	}
	
	return repositories, nil
}

// GetFile gets a file from a repository
func (c *VCSServiceClient) GetFile(ctx context.Context, owner, repo, path, ref string) (*VCSFile, error) {
	var apiPath string
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/contents/%s", owner, repo, path)
		if ref != "" {
			apiPath += "?ref=" + ref
		}
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/repository/files/%s", owner, repo, path)
		if ref != "" {
			apiPath += "?ref=" + ref
		}
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "GET", apiPath, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get file: %w", err)
	}
	
	var file VCSFile
	if err := json.Unmarshal(resp.Body, &file); err != nil {
		return nil, fmt.Errorf("failed to parse file response: %w", err)
	}
	
	return &file, nil
}

// CreateFile creates a new file in a repository
func (c *VCSServiceClient) CreateFile(ctx context.Context, owner, repo, path, message, content, branch string) (*VCSCommit, error) {
	var apiPath string
	var body map[string]interface{}
	
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/contents/%s", owner, repo, path)
		body = map[string]interface{}{
			"message": message,
			"content": content,
			"branch":  branch,
		}
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/repository/files/%s", owner, repo, path)
		body = map[string]interface{}{
			"branch":        branch,
			"commit_message": message,
			"content":       content,
		}
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "POST", apiPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create file: %w", err)
	}
	
	var commit VCSCommit
	if err := json.Unmarshal(resp.Body, &commit); err != nil {
		return nil, fmt.Errorf("failed to parse commit response: %w", err)
	}
	
	return &commit, nil
}

// UpdateFile updates an existing file in a repository
func (c *VCSServiceClient) UpdateFile(ctx context.Context, owner, repo, path, message, content, sha, branch string) (*VCSCommit, error) {
	var apiPath string
	var body map[string]interface{}
	
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/contents/%s", owner, repo, path)
		body = map[string]interface{}{
			"message": message,
			"content": content,
			"sha":     sha,
			"branch":  branch,
		}
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/repository/files/%s", owner, repo, path)
		body = map[string]interface{}{
			"branch":        branch,
			"commit_message": message,
			"content":       content,
		}
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "PUT", apiPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to update file: %w", err)
	}
	
	var commit VCSCommit
	if err := json.Unmarshal(resp.Body, &commit); err != nil {
		return nil, fmt.Errorf("failed to parse commit response: %w", err)
	}
	
	return &commit, nil
}

// CreatePullRequest creates a new pull request
func (c *VCSServiceClient) CreatePullRequest(ctx context.Context, owner, repo, title, description, head, base string) (*VCSPullRequest, error) {
	var apiPath string
	var body map[string]interface{}
	
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/pulls", owner, repo)
		body = map[string]interface{}{
			"title": title,
			"body":  description,
			"head":  head,
			"base":  base,
		}
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/merge_requests", owner, repo)
		body = map[string]interface{}{
			"title":        title,
			"description":  description,
			"source_branch": head,
			"target_branch": base,
		}
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "POST", apiPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create pull request: %w", err)
	}
	
	var pr VCSPullRequest
	if err := json.Unmarshal(resp.Body, &pr); err != nil {
		return nil, fmt.Errorf("failed to parse pull request response: %w", err)
	}
	
	return &pr, nil
}

// CreateWebhook creates a webhook for a repository
func (c *VCSServiceClient) CreateWebhook(ctx context.Context, owner, repo, url string, events []string) (*VCSWebhook, error) {
	var apiPath string
	var body map[string]interface{}
	
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/hooks", owner, repo)
		body = map[string]interface{}{
			"name":   "web",
			"active": true,
			"events": events,
			"config": map[string]interface{}{
				"url":          url,
				"content_type": "json",
			},
		}
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/hooks", owner, repo)
		body = map[string]interface{}{
			"url":    url,
			"events": events,
		}
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "POST", apiPath, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create webhook: %w", err)
	}
	
	var webhook VCSWebhook
	if err := json.Unmarshal(resp.Body, &webhook); err != nil {
		return nil, fmt.Errorf("failed to parse webhook response: %w", err)
	}
	
	return &webhook, nil
}

// ListBranches lists branches in a repository
func (c *VCSServiceClient) ListBranches(ctx context.Context, owner, repo string) ([]VCSBranch, error) {
	var apiPath string
	
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/branches", owner, repo)
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/repository/branches", owner, repo)
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "GET", apiPath, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list branches: %w", err)
	}
	
	var branches []VCSBranch
	if err := json.Unmarshal(resp.Body, &branches); err != nil {
		return nil, fmt.Errorf("failed to parse branches response: %w", err)
	}
	
	return branches, nil
}

// GetCommit gets a commit by SHA
func (c *VCSServiceClient) GetCommit(ctx context.Context, owner, repo, sha string) (*VCSCommit, error) {
	var apiPath string
	
	switch c.config.Provider {
	case "github":
		apiPath = fmt.Sprintf("/repos/%s/%s/commits/%s", owner, repo, sha)
	case "gitlab":
		apiPath = fmt.Sprintf("/projects/%s%%2F%s/repository/commits/%s", owner, repo, sha)
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	resp, err := c.Execute(ctx, "GET", apiPath, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get commit: %w", err)
	}
	
	var commit VCSCommit
	if err := json.Unmarshal(resp.Body, &commit); err != nil {
		return nil, fmt.Errorf("failed to parse commit response: %w", err)
	}
	
	return &commit, nil
}

// SearchCode searches for code in repositories
func (c *VCSServiceClient) SearchCode(ctx context.Context, query string, page, perPage int) ([]VCSFile, error) {
	var apiPath string
	
	switch c.config.Provider {
	case "github":
		apiPath = "/search/code"
		// Add query parameters
	case "gitlab":
		apiPath = "/search"
		// Add query parameters
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
	
	// In a real implementation, we would add query parameters
	resp, err := c.Execute(ctx, "GET", apiPath, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to search code: %w", err)
	}
	
	// Parse response based on provider
	switch c.config.Provider {
	case "github":
		var result struct {
			Items []VCSFile `json:"items"`
		}
		if err := json.Unmarshal(resp.Body, &result); err != nil {
			return nil, fmt.Errorf("failed to parse search response: %w", err)
		}
		return result.Items, nil
	case "gitlab":
		var files []VCSFile
		if err := json.Unmarshal(resp.Body, &files); err != nil {
			return nil, fmt.Errorf("failed to parse search response: %w", err)
		}
		return files, nil
	default:
		return nil, fmt.Errorf("unsupported VCS provider: %s", c.config.Provider)
	}
}