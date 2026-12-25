package github

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// Client fetches read-only GitHub evidence via gh or REST.
type Client struct {
	Token      string
	HTTPClient *http.Client
	APIBase    string
	GhPath     string
	UseGH      bool
}

// NewClient builds a client from the environment.
func NewClient() *Client {
	token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("GH_TOKEN"))
	}
	c := &Client{
		Token:      token,
		HTTPClient: &http.Client{Timeout: 45 * time.Second},
		APIBase:    "https://api.github.com",
		GhPath:     "gh",
		UseGH:      true,
	}
	if _, err := exec.LookPath("gh"); err != nil {
		c.UseGH = false
	}
	if c.Token == "" && c.UseGH {
		if out, err := exec.Command("gh", "auth", "token").Output(); err == nil {
			c.Token = strings.TrimSpace(string(out))
		}
	}
	return c
}

// FetchMergedPRs loads merged PRs targeting branch for owner/name.
func (c *Client) FetchMergedPRs(owner, name, branch string, since *time.Time, limit int) ([]model.MergeEvidence, []model.VerificationGap, error) {
	if limit <= 0 {
		limit = 30
	}
	var gaps []model.VerificationGap
	prs, err := c.listMergedPRs(owner, name, branch, since, limit)
	if err != nil {
		return nil, nil, err
	}

	bp, bpGap := c.fetchBranchProtection(owner, name, branch)
	if bpGap != nil {
		gaps = append(gaps, *bpGap)
	}
	events, evGap := c.fetchProtectionEvents(owner, name)
	if evGap != nil {
		gaps = append(gaps, *evGap)
	}

	var merges []model.MergeEvidence
	for _, pr := range prs {
		m := model.MergeEvidence{
			Repo:            fmt.Sprintf("%s/%s", owner, name),
			PRNumber:        pr.Number,
			Title:           pr.Title,
			URL:             pr.URL,
			Author:          pr.Author,
			MergedAt:        pr.MergedAt,
			MergedBy:        pr.MergedBy,
			MergeCommitSHA:  pr.MergeCommitSHA,
			HeadSHA:         pr.HeadSHA,
			BaseBranch:      pr.BaseBranch,
			Attribution:     model.AttributionUnknown,
			AttributionNote: "no local agent log matched yet",
			BranchProtection: bp,
			ProtectionEvents: events,
		}
		reviews, rerr := c.listReviews(owner, name, pr.Number)
		if rerr != nil {
			gaps = append(gaps, model.VerificationGap{
				Signal: fmt.Sprintf("pr/%d/reviews", pr.Number),
				Reason: rerr.Error(),
				Impact: "approvals may be incomplete",
			})
		} else {
			for _, r := range reviews {
				if strings.ToUpper(r.State) != "APPROVED" {
					continue
				}
				m.Approvals = append(m.Approvals, r)
			}
		}
		commits, cerr := c.listCommits(owner, name, pr.Number)
		if cerr != nil {
			gaps = append(gaps, model.VerificationGap{
				Signal: fmt.Sprintf("pr/%d/commits", pr.Number),
				Reason: cerr.Error(),
				Impact: "stale-approval detection may be incomplete",
			})
		} else if len(m.Approvals) > 0 {
			latest := m.Approvals[0].SubmittedAt
			for _, a := range m.Approvals[1:] {
				if a.SubmittedAt.After(latest) {
					latest = a.SubmittedAt
				}
			}
			for _, cmt := range commits {
				if cmt.At.After(latest) {
					m.CommitsAfterApproval = append(m.CommitsAfterApproval, cmt.SHA)
				}
			}
		}
		sha := pr.HeadSHA
		checks, chkGap := c.listChecks(owner, name, sha)
		if chkGap != nil {
			gaps = append(gaps, *chkGap)
		}
		m.Checks = checks
		merges = append(merges, m)
	}
	return merges, gaps, nil
}

type rawPR struct {
	Number         int
	Title          string
	URL            string
	Author         string
	MergedAt       time.Time
	MergedBy       string
	MergeCommitSHA string
	HeadSHA        string
	BaseBranch     string
}

type commitInfo struct {
	SHA string
	At  time.Time
}

func (c *Client) listMergedPRs(owner, name, branch string, since *time.Time, limit int) ([]rawPR, error) {
	if c.UseGH {
		args := []string{
			"pr", "list",
			"--repo", owner + "/" + name,
			"--base", branch,
			"--state", "merged",
			"--limit", strconv.Itoa(limit),
			"--json", "number,title,url,author,mergedAt,mergedBy,mergeCommit,headRefOid,baseRefName",
		}
		out, err := c.runGH(args...)
		if err == nil {
			var items []struct {
				Number   int       `json:"number"`
				Title    string    `json:"title"`
				URL      string    `json:"url"`
				Author   struct{ Login string `json:"login"` } `json:"author"`
				MergedAt time.Time `json:"mergedAt"`
				MergedBy struct{ Login string `json:"login"` } `json:"mergedBy"`
				MergeCommit struct{ OID string `json:"oid"` } `json:"mergeCommit"`
				HeadRefOid string `json:"headRefOid"`
				BaseRefName string `json:"baseRefName"`
			}
			if err := json.Unmarshal(out, &items); err != nil {
				return nil, err
			}
			var prs []rawPR
			for _, it := range items {
				if since != nil && it.MergedAt.Before(*since) {
					continue
				}
				prs = append(prs, rawPR{
					Number:         it.Number,
					Title:          it.Title,
					URL:            it.URL,
					Author:         it.Author.Login,
					MergedAt:       it.MergedAt,
					MergedBy:       it.MergedBy.Login,
					MergeCommitSHA: it.MergeCommit.OID,
					HeadSHA:        it.HeadRefOid,
					BaseBranch:     it.BaseRefName,
				})
			}
			return prs, nil
		}
	}
	return c.listMergedPRsREST(owner, name, branch, since, limit)
}

func (c *Client) listMergedPRsREST(owner, name, branch string, since *time.Time, limit int) ([]rawPR, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls?state=closed&base=%s&per_page=%d&sort=updated&direction=desc",
		owner, name, branch, limit)
	body, status, err := c.apiGET(path)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("list pulls: HTTP %d", status)
	}
	var items []struct {
		Number   int     `json:"number"`
		Title    string  `json:"title"`
		HTMLURL  string  `json:"html_url"`
		MergedAt *string `json:"merged_at"`
		User     struct {
			Login string `json:"login"`
		} `json:"user"`
		MergedBy *struct {
			Login string `json:"login"`
		} `json:"merged_by"`
		MergeCommitSHA string `json:"merge_commit_sha"`
		Head           struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	var prs []rawPR
	for _, it := range items {
		if it.MergedAt == nil {
			continue
		}
		mergedAt, err := time.Parse(time.RFC3339, *it.MergedAt)
		if err != nil {
			continue
		}
		if since != nil && mergedAt.Before(*since) {
			continue
		}
		mergedBy := ""
		if it.MergedBy != nil {
			mergedBy = it.MergedBy.Login
		}
		prs = append(prs, rawPR{
			Number:         it.Number,
			Title:          it.Title,
			URL:            it.HTMLURL,
			Author:         it.User.Login,
			MergedAt:       mergedAt,
			MergedBy:       mergedBy,
			MergeCommitSHA: it.MergeCommitSHA,
			HeadSHA:        it.Head.SHA,
			BaseBranch:     it.Base.Ref,
		})
	}
	return prs, nil
}

func (c *Client) listReviews(owner, name string, pr int) ([]model.Approval, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", owner, name, pr)
	body, status, err := c.apiGET(path)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("list reviews: HTTP %d", status)
	}
	var items []struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
		Body  string `json:"body"`
		User  struct {
			Login string `json:"login"`
		} `json:"user"`
		SubmittedAt time.Time `json:"submitted_at"`
		CommitID    string    `json:"commit_id"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	var out []model.Approval
	for _, it := range items {
		out = append(out, model.Approval{
			ID:          it.ID,
			User:        it.User.Login,
			State:       it.State,
			SubmittedAt: it.SubmittedAt,
			CommitID:    it.CommitID,
			Body:        it.Body,
		})
	}
	return out, nil
}

func (c *Client) listCommits(owner, name string, pr int) ([]commitInfo, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/commits", owner, name, pr)
	body, status, err := c.apiGET(path)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("list commits: HTTP %d", status)
	}
	var items []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Author struct {
				Date time.Time `json:"date"`
			} `json:"author"`
			Committer struct {
				Date time.Time `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, err
	}
	var out []commitInfo
	for _, it := range items {
		at := it.Commit.Committer.Date
		if at.IsZero() {
			at = it.Commit.Author.Date
		}
		out = append(out, commitInfo{SHA: it.SHA, At: at})
	}
	return out, nil
}

func (c *Client) listChecks(owner, name, sha string) ([]model.Check, *model.VerificationGap) {
	if sha == "" {
		return nil, &model.VerificationGap{
			Signal: "checks",
			Reason: "missing head SHA",
			Impact: "check timing cannot be verified",
		}
	}
	path := fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs", owner, name, sha)
	body, status, err := c.apiGET(path)
	if err != nil {
		return nil, &model.VerificationGap{Signal: "check-runs", Reason: err.Error(), Impact: "CI evidence incomplete"}
	}
	if status == 403 || status == 404 {
		return c.listStatuses(owner, name, sha)
	}
	if status >= 400 {
		return nil, &model.VerificationGap{
			Signal: "check-runs",
			Reason: fmt.Sprintf("HTTP %d", status),
			Impact: "CI evidence incomplete",
		}
	}
	var payload struct {
		CheckRuns []struct {
			Name       string     `json:"name"`
			Status     string     `json:"status"`
			Conclusion *string    `json:"conclusion"`
			StartedAt  *time.Time `json:"started_at"`
			CompletedAt *time.Time `json:"completed_at"`
			HeadSHA    string     `json:"head_sha"`
		} `json:"check_runs"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, &model.VerificationGap{Signal: "check-runs", Reason: err.Error(), Impact: "CI evidence incomplete"}
	}
	var out []model.Check
	for _, cr := range payload.CheckRuns {
		conclusion := ""
		if cr.Conclusion != nil {
			conclusion = *cr.Conclusion
		}
		out = append(out, model.Check{
			Name:        cr.Name,
			Status:      cr.Status,
			Conclusion:  conclusion,
			StartedAt:   cr.StartedAt,
			CompletedAt: cr.CompletedAt,
			SHA:         cr.HeadSHA,
			Source:      "check_run",
		})
	}
	return out, nil
}

func (c *Client) listStatuses(owner, name, sha string) ([]model.Check, *model.VerificationGap) {
	path := fmt.Sprintf("/repos/%s/%s/commits/%s/status", owner, name, sha)
	body, status, err := c.apiGET(path)
	if err != nil {
		return nil, &model.VerificationGap{Signal: "statuses", Reason: err.Error(), Impact: "CI evidence incomplete"}
	}
	if status == 403 || status == 404 {
		return nil, &model.VerificationGap{
			Signal: "statuses",
			Reason: fmt.Sprintf("HTTP %d — optional endpoint unavailable", status),
			Impact: "CI evidence could not be verified",
		}
	}
	if status >= 400 {
		return nil, &model.VerificationGap{Signal: "statuses", Reason: fmt.Sprintf("HTTP %d", status), Impact: "CI evidence incomplete"}
	}
	var payload struct {
		Statuses []struct {
			Context   string    `json:"context"`
			State     string    `json:"state"`
			UpdatedAt time.Time `json:"updated_at"`
		} `json:"statuses"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, &model.VerificationGap{Signal: "statuses", Reason: err.Error(), Impact: "CI evidence incomplete"}
	}
	var out []model.Check
	for _, st := range payload.Statuses {
		completed := st.UpdatedAt
		conclusion := st.State
		statusVal := "completed"
		if st.State == "pending" {
			statusVal = "in_progress"
			conclusion = ""
		}
		out = append(out, model.Check{
			Name:        st.Context,
			Status:      statusVal,
			Conclusion:  conclusion,
			CompletedAt: &completed,
			SHA:         sha,
			Source:      "status",
		})
	}
	return out, nil
}

func (c *Client) fetchBranchProtection(owner, name, branch string) (*model.BranchProtectionStatus, *model.VerificationGap) {
	path := fmt.Sprintf("/repos/%s/%s/branches/%s/protection", owner, name, branch)
	body, status, err := c.apiGET(path)
	if err != nil {
		return &model.BranchProtectionStatus{
			Source:   "unavailable",
			Verified: false,
			Note:     err.Error(),
		}, &model.VerificationGap{Signal: "branch_protection", Reason: err.Error(), Impact: "protection state unknown"}
	}
	if status == 403 || status == 404 {
		note := fmt.Sprintf("HTTP %d — branch protection/rulesets not readable with current token", status)
		return &model.BranchProtectionStatus{
			Source:   "unavailable",
			Verified: false,
			Note:     note,
		}, &model.VerificationGap{Signal: "branch_protection", Reason: note, Impact: "cannot confirm required reviews/checks"}
	}
	if status >= 400 {
		return nil, &model.VerificationGap{Signal: "branch_protection", Reason: fmt.Sprintf("HTTP %d", status), Impact: "protection state unknown"}
	}
	var payload struct {
		RequiredPullRequestReviews *struct {
			RequiredApprovingReviewCount int `json:"required_approving_review_count"`
		} `json:"required_pull_request_reviews"`
		RequiredStatusChecks *struct {
			Contexts []string `json:"contexts"`
			Checks   []struct {
				Context string `json:"context"`
			} `json:"checks"`
		} `json:"required_status_checks"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, &model.VerificationGap{Signal: "branch_protection", Reason: err.Error(), Impact: "protection state unknown"}
	}
	bp := &model.BranchProtectionStatus{
		Protected: true,
		Source:    "branch_protection",
		Verified:  true,
	}
	if payload.RequiredPullRequestReviews != nil {
		bp.RequiredReviews = payload.RequiredPullRequestReviews.RequiredApprovingReviewCount
	}
	if payload.RequiredStatusChecks != nil {
		bp.RequireStatusChecks = true
		bp.RequiredContexts = append(bp.RequiredContexts, payload.RequiredStatusChecks.Contexts...)
		for _, ch := range payload.RequiredStatusChecks.Checks {
			bp.RequiredContexts = append(bp.RequiredContexts, ch.Context)
		}
	}
	return bp, nil
}

func (c *Client) fetchProtectionEvents(owner, name string) ([]model.ProtectionEvent, *model.VerificationGap) {
	// Org audit log is optional and often 403 for personal tokens.
	path := fmt.Sprintf("/orgs/%s/audit-log?phrase=repo:%s/%s+action:repo.update_branch_protection&per_page=20",
		owner, owner, name)
	body, status, err := c.apiGET(path)
	if err != nil {
		return nil, &model.VerificationGap{
			Signal: "audit_log",
			Reason: err.Error(),
			Impact: "protection change events near merges not available",
		}
	}
	if status == 403 || status == 404 {
		return nil, &model.VerificationGap{
			Signal: "audit_log",
			Reason: fmt.Sprintf("HTTP %d — org audit log unavailable (expected for many tokens)", status),
			Impact: "protection toggles around merges cannot be verified from GitHub alone",
		}
	}
	if status >= 400 {
		return nil, &model.VerificationGap{
			Signal: "audit_log",
			Reason: fmt.Sprintf("HTTP %d", status),
			Impact: "protection change events unavailable",
		}
	}
	var items []struct {
		Actor      string    `json:"actor"`
		Action     string    `json:"action"`
		CreatedAt  time.Time `json:"@timestamp"`
		CreatedAt2 time.Time `json:"created_at"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		// Some orgs return a different envelope; treat as gap rather than fake data.
		return nil, &model.VerificationGap{
			Signal: "audit_log",
			Reason: "unexpected audit-log payload shape",
			Impact: "protection change events unavailable",
		}
	}
	var out []model.ProtectionEvent
	for _, it := range items {
		at := it.CreatedAt
		if at.IsZero() {
			at = it.CreatedAt2
		}
		out = append(out, model.ProtectionEvent{
			At:          at,
			Actor:       it.Actor,
			Action:      it.Action,
			Description: it.Action,
			Source:      "audit_log",
		})
	}
	return out, nil
}

func (c *Client) apiGET(path string) ([]byte, int, error) {
	if c.UseGH && c.Token == "" {
		out, err := c.runGH("api", path)
		if err != nil {
			return nil, 0, err
		}
		return out, 200, nil
	}
	url := c.APIBase + path
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func (c *Client) runGH(args ...string) ([]byte, error) {
	cmd := exec.Command(c.GhPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gh %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
