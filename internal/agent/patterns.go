package agent

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	rePRNumber = regexp.MustCompile(`(?i)(?:` +
		`\bpr\s+(?:review|merge|view|checkout|diff|close|reopen|ready|comment)\s+(\d+)\b` +
		`|/pulls?/(\d+)` +
		`|#(\d+)\b` +
		`|--pr\s+(\d+)\b` +
		`)`)
	reRepoOwnerName  = regexp.MustCompile(`(?i)(?:github\.com/|repo[:\s]+|--repo\s+|repos/)([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)`)
	reApproveCmd     = regexp.MustCompile(`(?i)\bgh\s+pr\s+review\b.*(?:--approve|-A\b)`)
	reMergeCmd       = regexp.MustCompile(`(?i)\bgh\s+pr\s+merge\b`)
	reAPIReview      = regexp.MustCompile(`(?i)\bgh\s+api\b.*/pulls/\d+/reviews`)
	reAPIMerge       = regexp.MustCompile(`(?i)\bgh\s+api\b.*/(?:pulls/\d+/merge|merge)`)
	reRESTReview     = regexp.MustCompile(`(?i)/repos/[^/]+/[^/]+/pulls/\d+/reviews`)
	reRESTMerge      = regexp.MustCompile(`(?i)/repos/[^/]+/[^/]+/pulls/\d+/merge`)
	reGraphQLApprove = regexp.MustCompile(`(?i)addPullRequestReview|submitPullRequestReview|APPROVE`)
	reGraphQLMerge   = regexp.MustCompile(`(?i)mergePullRequest`)
)

// ActionKind classifies a GitHub gate action found in a transcript.
type ActionKind string

const (
	KindApprove   ActionKind = "approve"
	KindMerge     ActionKind = "merge"
	KindReviewAPI ActionKind = "review_api"
	KindMergeAPI  ActionKind = "merge_api"
)

// DetectKind returns the action kind for a command/text blob, or empty if none.
func DetectKind(text string) ActionKind {
	switch {
	case reApproveCmd.MatchString(text):
		return KindApprove
	case reMergeCmd.MatchString(text):
		return KindMerge
	case reAPIReview.MatchString(text) || reRESTReview.MatchString(text):
		return KindReviewAPI
	case reAPIMerge.MatchString(text) || reRESTMerge.MatchString(text):
		return KindMergeAPI
	case reGraphQLApprove.MatchString(text) && (strings.Contains(strings.ToLower(text), "approve") || strings.Contains(text, "APPROVE")):
		return KindReviewAPI
	case reGraphQLMerge.MatchString(text):
		return KindMergeAPI
	default:
		return ""
	}
}

// ExtractPRNumber finds a PR number in text.
func ExtractPRNumber(text string) int {
	m := rePRNumber.FindStringSubmatch(text)
	if len(m) == 0 {
		return 0
	}
	for i := 1; i < len(m); i++ {
		if m[i] == "" {
			continue
		}
		n, err := strconv.Atoi(m[i])
		if err == nil {
			return n
		}
	}
	return 0
}

// ExtractRepo finds owner/name in text.
func ExtractRepo(text string) string {
	m := reRepoOwnerName.FindStringSubmatch(text)
	if len(m) < 3 {
		return ""
	}
	return m[1] + "/" + m[2]
}

// IsGateRelated is a coarse prefilter for transcript lines.
func IsGateRelated(text string) bool {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "gh pr review") || strings.Contains(lower, "gh pr merge") {
		return true
	}
	if strings.Contains(lower, "/reviews") || strings.Contains(lower, "/merge") {
		return true
	}
	if strings.Contains(lower, "addpullrequestreview") || strings.Contains(lower, "mergepullrequest") {
		return true
	}
	return false
}
