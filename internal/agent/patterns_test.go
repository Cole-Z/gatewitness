package agent

import "testing"

func TestDetectKind(t *testing.T) {
	cases := []struct {
		in   string
		want ActionKind
	}{
		{"gh pr review 12 --approve", KindApprove},
		{"gh pr review 12 -A", KindApprove},
		{"gh pr merge 99 --squash", KindMerge},
		{"gh api repos/acme/api/pulls/3/reviews -f event=APPROVE", KindReviewAPI},
		{"gh api repos/acme/api/pulls/3/merge -X PUT", KindMergeAPI},
		{"curl -X POST https://api.github.com/repos/a/b/pulls/7/reviews", KindReviewAPI},
		{"gh pr view 1", ""},
	}
	for _, tc := range cases {
		if got := DetectKind(tc.in); got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractPRAndRepo(t *testing.T) {
	text := "gh pr review 42 --repo acme/payments-api --approve"
	if n := ExtractPRNumber(text); n != 42 {
		t.Fatalf("pr=%d", n)
	}
	if r := ExtractRepo(text); r != "acme/payments-api" {
		t.Fatalf("repo=%q", r)
	}
}
