// Command board-audit audits GitHub Projects boards against repo issues:
// orphans (issues/PRs on no audited board), lockstep drift (board Status vs
// issue state), and standalone items. Exit 1 when findings exist, 0 clean,
// 2 usage/config errors. Token: GITHUB_TOKEN/GITHUB_PERSONAL_ACCESS_TOKEN/
// GH_TOKEN env, else `gh auth token`. The token is never printed.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const apiBase = "https://api.github.com"

type repoFlags []string

func (r *repoFlags) String() string { return strings.Join(*r, ",") }
func (r *repoFlags) Set(v string) error {
	*r = append(*r, v)
	return nil
}

func getToken() string {
	for _, name := range []string{"GITHUB_TOKEN", "GITHUB_PERSONAL_ACCESS_TOKEN", "GH_TOKEN"} {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	out, err := exec.Command("gh", "auth", "token").Output()
	if err == nil {
		if tok := strings.TrimSpace(string(out)); tok != "" {
			return tok
		}
	}
	return ""
}

func doRequest(method, path string, body []byte, token string) ([]byte, error) {
	req, err := http.NewRequest(method, apiBase+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "github-mcp-fork-board-audit")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data))[:min(len(data), 300)])
	}
	return data, nil
}

const boardItemsQuery = `
query($owner: String!, $num: Int!, $cursor: String) {
  user(login: $owner) {
    projectV2(number: $num) {
      items(first: 100, after: $cursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          ... on ProjectV2Item {
            content {
              ... on Issue { number repository { nameWithOwner } state }
              ... on PullRequest { number repository { nameWithOwner } state }
            }
            fieldValues(first: 20) {
              nodes {
                ... on ProjectV2ItemFieldSingleSelectValue {
                  name
                  field { ... on ProjectV2SingleSelectField { name } }
                }
              }
            }
          }
        }
      }
    }
  }
}`

type boardEntry struct {
	Status string
	State  string
}

func boardItems(owner string, number int, token string) (map[string]boardEntry, error) {
	found := map[string]boardEntry{}
	var cursor *string
	for {
		payload, _ := json.Marshal(map[string]any{
			"query":     boardItemsQuery,
			"variables": map[string]any{"owner": owner, "num": number, "cursor": cursor},
		})
		data, err := doRequest("POST", "/graphql", payload, token)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data struct {
				User struct {
					ProjectV2 struct {
						Items struct {
							PageInfo struct {
								HasNextPage bool
								EndCursor   *string
							} `json:"pageInfo"`
							Nodes []struct {
								Content struct {
									Number     int    `json:"number"`
									Repository struct {
										NameWithOwner string `json:"nameWithOwner"`
									} `json:"repository"`
									State string `json:"state"`
								} `json:"content"`
								FieldValues struct {
									Nodes []struct {
										Name  *string `json:"name"`
										Field struct {
											Name *string `json:"name"`
										} `json:"field"`
									} `json:"nodes"`
								} `json:"fieldValues"`
							} `json:"nodes"`
						} `json:"items"`
					} `json:"projectV2"`
				} `json:"user"`
			} `json:"data"`
			Errors []json.RawMessage `json:"errors"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, err
		}
		if len(resp.Errors) > 0 {
			return nil, fmt.Errorf("GraphQL errors: %s", string(resp.Errors[0]))
		}
		items := resp.Data.User.ProjectV2.Items
		for _, node := range items.Nodes {
			repo := node.Content.Repository.NameWithOwner
			if repo == "" || node.Content.Number == 0 {
				continue
			}
			status := ""
			for _, fv := range node.FieldValues.Nodes {
				if fv.Field.Name != nil && *fv.Field.Name == "Status" && fv.Name != nil {
					status = *fv.Name
				}
			}
			found[fmt.Sprintf("%s#%d", repo, node.Content.Number)] = boardEntry{Status: status, State: node.Content.State}
		}
		if !items.PageInfo.HasNextPage {
			return found, nil
		}
		cursor = items.PageInfo.EndCursor
	}
}

type repoIssue struct {
	Number        int             `json:"number"`
	Title         string          `json:"title"`
	State         string          `json:"state"`
	ParentIssueURL *string        `json:"parent_issue_url"`
	PullRequest   *json.RawMessage `json:"pull_request"`
	MergedAt      *string         `json:"merged_at"`
}

func repoIssues(repo, token string) ([]repoIssue, error) {
	var all []repoIssue
	for page := 1; page <= 20; page++ {
		data, err := doRequest("GET", fmt.Sprintf("/repos/%s/issues?state=all&per_page=100&page=%d", repo, page), nil, token)
		if err != nil {
			return nil, err
		}
		var batch []repoIssue
		if err := json.Unmarshal(data, &batch); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < 100 {
			break
		}
	}
	return all, nil
}

// classifyLockstep reports drift: closed <=> Done, open <=> not Done.
// mergedPR counts as closed (completed).
func classifyLockstep(status, state string, isPR, merged bool) bool {
	if isPR && merged {
		state = "closed"
	}
	return (status == "Done") != (state == "closed")
}

func parseBoards(s string) ([]int, error) {
	var out []int
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(part, "%d", &n); err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid board number %q", part)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--boards must list at least one project number")
	}
	return out, nil
}

func main() {
	owner := flag.String("owner", "andiekobbietks", "board owner login")
	boardsFlag := flag.String("boards", "3,4,5", "comma-separated user project numbers")
	var repos repoFlags
	flag.Var(&repos, "repo", "owner/name, repeatable")
	flag.Parse()

	if len(repos) == 0 {
		fmt.Fprintln(os.Stderr, "error: at least one --repo is required")
		os.Exit(2)
	}
	boardNums, err := parseBoards(*boardsFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	token := getToken()
	if token == "" {
		fmt.Fprintln(os.Stderr, "error: no token (set GITHUB_TOKEN/GITHUB_PERSONAL_ACCESS_TOKEN or `gh auth login`)")
		os.Exit(2)
	}

	boarded := map[string]boardEntry{}
	boardOf := map[string]int{}
	for _, num := range boardNums {
		items, err := boardItems(*owner, num, token)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: board#%d: %v\n", num, err)
			os.Exit(2)
		}
		fmt.Printf("board#%d: %d items\n", num, len(items))
		for k, v := range items {
			boarded[k] = v
			boardOf[k] = num
		}
	}

	findings := 0
	for _, repo := range repos {
		issues, err := repoIssues(repo, token)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", repo, err)
			os.Exit(2)
		}
		sort.Slice(issues, func(i, j int) bool { return issues[i].Number < issues[j].Number })
		var orphans, drift, standalone []string
		for _, it := range issues {
			isPR := it.PullRequest != nil
			key := fmt.Sprintf("%s#%d", repo, it.Number)
			entry, ok := boarded[key]
			if !ok {
				kind := "issue"
				if isPR {
					kind = "PR"
				}
				orphans = append(orphans, fmt.Sprintf("#%d [%s] %s %s", it.Number, kind, it.State, truncate(it.Title, 70)))
				continue
			}
			merged := it.MergedAt != nil && *it.MergedAt != ""
			if classifyLockstep(entry.Status, it.State, isPR, merged) {
				drift = append(drift, fmt.Sprintf("#%d board#%d Status=%s issue=%s %s", it.Number, boardOf[key], entry.Status, it.State, truncate(it.Title, 60)))
			}
			lowerTitle := strings.ToLower(it.Title)
			if !isPR && it.ParentIssueURL == nil && !strings.HasPrefix(lowerTitle, "[epic]") && !strings.HasPrefix(lowerTitle, "epic") {
				standalone = append(standalone, fmt.Sprintf("#%d", it.Number))
			}
		}
		fmt.Printf("\n== %s: issues+prs=%d orphans=%d drift=%d\n", repo, len(issues), len(orphans), len(drift))
		for _, line := range orphans {
			fmt.Printf("  ORPHAN %s\n", line)
		}
		for _, line := range drift {
			fmt.Printf("  DRIFT %s\n", line)
		}
		if len(standalone) > 0 {
			fmt.Printf("  standalone (boarded, no parent): %s\n", strings.Join(standalone, ", "))
		}
		findings += len(orphans) + len(drift)
	}
	fmt.Printf("\nAUDIT_DONE findings=%d\n", findings)
	if findings > 0 {
		os.Exit(1)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
