package svc

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testRules(t *testing.T) *RuleSet {
	t.Helper()
	rs, err := DefaultRules()
	require.NoError(t, err)
	return rs
}

func entry(path string, size int64) ReportEntry {
	return ReportEntry{Path: path, Size: size, IsDir: true, LastAccessed: time.Unix(0, 0)}
}

func paths(cands []Candidate) []string {
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.Path)
	}
	return out
}

func TestClassifyPrecedence(t *testing.T) {
	rs := testRules(t)

	// keep beats whole: an app bundle's bundled dependencies are not deletable.
	v, _ := rs.Classify("/Applications/Editor.app/Contents/Resources/app/node_modules")
	assert.Equal(t, VerdictKeep, v)

	v, _ = rs.Classify("/Users/x/projects/site/node_modules")
	assert.Equal(t, VerdictWhole, v)

	// Anything unrecognized falls back to human judgement, never to deletion.
	v, _ = rs.Classify("/Users/x/projects/site/assets")
	assert.Equal(t, VerdictReview, v)

	// Shared ~/.venv and uv-managed Python runtimes (~/.local/share/uv) must stay keep.
	for _, p := range []string{
		"/Users/shuk/.venv",
		"/Users/shuk/.venv/lib/python3.11",
		"/home/alice/.venv",
		"/root/.venv",
		"/Users/shuk/.local/share/uv",
		"/Users/shuk/.local/share/uv/python/cpython-3.11",
	} {
		v, _ = rs.Classify(p)
		assert.Equal(t, VerdictKeep, v, "path %s must be protected", p)
	}
	v, _ = rs.Classify("/Users/shuk/projects/app/.venv")
	assert.Equal(t, VerdictWhole, v)

	// OrbStack's sparse disk image must not be rm'd; reset is the supported action.
	v, rule := rs.Classify("/Users/shuk/Library/Group Containers/HUAQ24HBR6.dev.orbstack/data")
	assert.Equal(t, VerdictReview, v)
	assert.Contains(t, rule.Why, "orbctl reset -y")
	v, rule = rs.Classify("/Users/shuk/Library/Group Containers/HUAQ24HBR6.dev.orbstack/data/data.img.raw")
	assert.Equal(t, VerdictReview, v)
	assert.Contains(t, rule.Why, "orbctl reset -y")
	_, parent := rs.Classify("/Users/shuk/Library/Group Containers")
	assert.Contains(t, parent.Why, "app 共用資料")

	// macOS codesign staging clones under /var/folders are whole-deletable.
	v, _ = rs.Classify("/var/folders/c9/bc7cqdld2ps6g6225dl6f8_w0000gn/X/com.google.Chrome.code_sign_clone")
	assert.Equal(t, VerdictWhole, v)

	// Items inside the user's $TMPDIR are deletable; T itself, its C/0 siblings and
	// the system accounts' folders under zz are not.
	for p, want := range map[string]Verdict{
		"/var/folders/c9/abc_w0000gn/T/node-compile-cache":         VerdictWhole,
		"/private/var/folders/c9/abc_w0000gn/T/node-compile-cache": VerdictWhole,
		"/var/folders/z1/abc_w0000gn/T/node-compile-cache":         VerdictWhole,
		"/var/folders/c9/abc_w0000gn/T":                            VerdictReview,
		"/var/folders/c9/abc_w0000gn/C/com.apple.foo":              VerdictReview,
		"/var/folders/zz/zyxvpxvq6csfxvn_n0000000000000/T/foo":     VerdictReview,
	} {
		v, _ = rs.Classify(p)
		assert.Equal(t, want, v, "path %s", p)
	}
}

func TestRollupDoesNotEmitWholeParentContainingKeepChild(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x/.cache", 10<<30),
		entry("/Users/x/.cache/huggingface", 9<<30),
		entry("/Users/x/.cache/uv", 500<<20),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 10, ReviewTop: -1})

	assert.Equal(t, []string{"/Users/x/.cache/uv"}, paths(res.Candidates))
	assert.Equal(t, int64(500<<20), res.Total, "whole parent containing keep child must drill down instead of deleting keep")
}

func TestRollupSuppressesDescendantsOfWholeCandidates(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x", 100<<30),
		entry("/Users/x/Library", 50<<30),
		entry("/Users/x/Library/Caches", 40<<30),
		entry("/Users/x/Library/Caches/big-app", 30<<30),
		entry("/Users/x/Library/Caches/big-app/blobs", 25<<30),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 10, ReviewTop: -1})

	assert.Equal(t, []string{"/Users/x/Library/Caches"}, paths(res.Candidates))
	assert.Equal(t, int64(40<<30), res.Total, "children of a deleted folder must not be counted again")
}

func TestRollupDrillsIntoNonDeletableParents(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x/Documents", 80<<30),
		entry("/Users/x/Documents/thesis", 60<<30),
		entry("/Users/x/Documents/thesis/node_modules", 20<<30),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 10, ReviewTop: -1})

	assert.Equal(t, []string{"/Users/x/Documents/thesis/node_modules"}, paths(res.Candidates))
	assert.Empty(t, paths(res.Review), "a parent that hides a candidate is not reported again")
}

func TestRollupPrunesKeepSubtrees(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x/Library/Mobile Documents", 90<<30),
		entry("/Users/x/Library/Mobile Documents/Cache", 80<<30),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 10, ReviewTop: -1})

	assert.Empty(t, res.Candidates)
	assert.Empty(t, res.Review)
}

func TestRollupCollapsesRepeatedMatches(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x/.local/lib/python3.14/a/__pycache__", 3<<30),
		entry("/Users/x/.local/lib/python3.14/b/__pycache__", 2<<30),
		entry("/Users/x/.local/lib/python3.14/c/__pycache__", 1<<30),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 10, ReviewTop: -1})

	require.Len(t, res.Candidates, 1)
	c := res.Candidates[0]
	assert.True(t, c.Collapsed())
	assert.Equal(t, 3, c.Count)
	assert.Equal(t, "/Users/x/.local/lib/python3.14", c.Path)
	assert.Equal(t, int64(6<<30), c.Size)
	assert.Equal(t, int64(6<<30), res.Total)

	expanded := Rollup(rows, testRules(t), RollupOptions{Top: 10, ReviewTop: -1, NoCollapse: true})
	assert.Len(t, expanded.Candidates, 3)
	assert.Equal(t, res.Total, expanded.Total, "collapsing must not change the reclaimable total")
}

func TestRollupReviewTopZeroHidesSection(t *testing.T) {
	rows := []ReportEntry{entry("/Users/x/Documents", 5<<30)}

	assert.Empty(t, Rollup(rows, testRules(t), RollupOptions{ReviewTop: 0}).Review)
	assert.Len(t, Rollup(rows, testRules(t), RollupOptions{ReviewTop: -1}).Review, 1)
}

func TestRollupProjectsDepsStayAheadOfLargerCaches(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x/Library/Caches/go-build", 5<<30),
		entry("/Users/x/.hermes/node_modules", 2<<30),
		entry("/Users/x/projects/a/node_modules", 100<<20),
		entry("/Users/x/projects/b/web/.venv", 80<<20),
		entry("/Users/x/.venv", 9<<30),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 1, ReviewTop: 0})

	assert.Equal(t, []string{
		"/Users/x/projects/a/node_modules",
		"/Users/x/projects/b/web/.venv",
		"/Users/x/Library/Caches/go-build",
	}, paths(res.Candidates))

	_, projectNM := testRules(t).Classify("/Users/x/projects/a/node_modules")
	assert.Contains(t, projectNM.Why, "高優")
	_, projectVenv := testRules(t).Classify("/Users/x/projects/b/web/.venv")
	assert.Contains(t, projectVenv.Why, "高優")
	_, otherNM := testRules(t).Classify("/Users/x/.hermes/node_modules")
	assert.NotContains(t, otherNM.Why, "高優")
	v, _ := testRules(t).Classify("/Users/x/.venv")
	assert.Equal(t, VerdictKeep, v)
}

func TestRollupMinSizeFiltersEntries(t *testing.T) {
	rows := []ReportEntry{
		entry("/Users/x/a/node_modules", 2<<30),
		entry("/Users/x/b/node_modules", 1<<20),
	}
	res := Rollup(rows, testRules(t), RollupOptions{Top: 10, MinSize: 1 << 30})

	assert.Equal(t, []string{"/Users/x/a/node_modules"}, paths(res.Candidates))
	assert.Equal(t, 1, res.Scanned)
}
