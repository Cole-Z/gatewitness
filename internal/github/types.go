package github

import "time"

// FixtureBundle is the offline demo / --fixture input shape.
type FixtureBundle struct {
	Repo         string               `json:"repo"`
	TargetBranch string               `json:"target_branch"`
	PullRequests []FixturePR          `json:"pull_requests"`
	Checks       map[string][]FixtureCheck `json:"checks"` // keyed by SHA
	BranchProtection *FixtureProtection `json:"branch_protection,omitempty"`
	ProtectionEvents []FixtureProtectionEvent `json:"protection_events,omitempty"`
	Gaps         []FixtureGap         `json:"gaps,omitempty"`
}

// FixturePR is a merged PR snapshot.
type FixturePR struct {
	Number         int            `json:"number"`
	Title          string         `json:"title"`
	URL            string         `json:"url"`
	Author         string         `json:"author"`
	MergedAt       time.Time      `json:"merged_at"`
	MergedBy       string         `json:"merged_by"`
	MergeCommitSHA string         `json:"merge_commit_sha"`
	HeadSHA        string         `json:"head_sha"`
	BaseBranch     string         `json:"base_branch"`
	Commits        []FixtureCommit `json:"commits"`
	Reviews        []FixtureReview `json:"reviews"`
}

// FixtureCommit is a PR commit.
type FixtureCommit struct {
	SHA       string    `json:"sha"`
	Message   string    `json:"message"`
	Author    string    `json:"author"`
	Committed time.Time `json:"committed_at"`
}

// FixtureReview is a PR review.
type FixtureReview struct {
	ID          int64     `json:"id"`
	User        string    `json:"user"`
	State       string    `json:"state"`
	SubmittedAt time.Time `json:"submitted_at"`
	CommitID    string    `json:"commit_id"`
	Body        string    `json:"body,omitempty"`
}

// FixtureCheck is a check run / status.
type FixtureCheck struct {
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	SHA         string     `json:"sha,omitempty"`
	Source      string     `json:"source"`
}

// FixtureProtection mirrors branch protection.
type FixtureProtection struct {
	Protected           bool     `json:"protected"`
	RequiredReviews     int      `json:"required_reviews"`
	RequireStatusChecks bool     `json:"require_status_checks"`
	RequiredContexts    []string `json:"required_contexts"`
	Source              string   `json:"source"`
	Verified            bool     `json:"verified"`
	Note                string   `json:"note,omitempty"`
}

// FixtureProtectionEvent is a near-merge protection change.
type FixtureProtectionEvent struct {
	At          time.Time `json:"at"`
	Actor       string    `json:"actor"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
}

// FixtureGap records what the fixture intentionally could not verify.
type FixtureGap struct {
	Signal string `json:"signal"`
	Reason string `json:"reason"`
	Impact string `json:"impact"`
}

// RepoRef is owner/name.
type RepoRef struct {
	Owner string
	Name  string
}

// ParseRepo splits "owner/name".
func ParseRepo(s string) (RepoRef, error) {
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			if i == 0 || i == len(s)-1 {
				return RepoRef{}, errInvalidRepo
			}
			return RepoRef{Owner: s[:i], Name: s[i+1:]}, nil
		}
	}
	return RepoRef{}, errInvalidRepo
}

type invalidRepoError struct{}

func (invalidRepoError) Error() string { return "repo must be owner/name" }

var errInvalidRepo = invalidRepoError{}
