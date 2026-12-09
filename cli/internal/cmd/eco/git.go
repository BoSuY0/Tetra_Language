package ecopm

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var gitRef = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

func ParseGit(origin string) (remote, ref string, err error) {
	raw, ok := strings.CutPrefix(origin, "git+")
	if !ok {
		return "", "", fmt.Errorf("Git dependency requires git+https:// or git+file://")
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
		(u.Scheme != "https" && u.Scheme != "file") ||
		(u.Scheme == "file" && (u.Host != "" || !strings.HasPrefix(u.Path, "/"))) ||
		(u.Scheme == "https" && u.Hostname() == "") || !gitRef.MatchString(u.Fragment) ||
		strings.Contains(u.Fragment, "..") {
		return "", "", fmt.Errorf("Git dependency requires a safe HTTPS or file URL and #ref")
	}
	ref, u.Fragment = u.Fragment, ""
	return u.String(), ref, nil
}

func validGitHash(text string) bool {
	return validHash(text, 20) || validHash(text, 32)
}

// GitTree creates a work tree for a single commit without executing hooks or submodules.
func GitTree(ctx context.Context, origin, pin, bare, work string) (string, error) {
	remote, ref, err := ParseGit(origin)
	if err != nil {
		return "", err
	}
	if pin != "" {
		if !validGitHash(pin) {
			return "", fmt.Errorf("invalid Git commit pin")
		}
		ref = pin
	}
	if _, err := git(ctx, "init", "--quiet", "--bare", "--template=", bare); err != nil {
		return "", err
	}
	if _, err := git(ctx, "--git-dir", bare, "fetch", "--depth=1", "--no-tags",
		"--no-recurse-submodules", "--", remote, ref); err != nil {
		return "", err
	}
	raw, err := git(ctx, "--git-dir", bare, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(string(raw))
	if !validGitHash(commit) || (pin != "" && commit != pin) {
		return "", fmt.Errorf("Git did not return the locked commit")
	}
	if err := os.Mkdir(work, 0o700); err != nil {
		return "", err
	}
	if _, err := git(ctx, "--git-dir", bare, "--work-tree", work,
		"checkout", "--force", commit, "--", "."); err != nil {
		return "", err
	}
	return commit, nil
}

func git(ctx context.Context, args ...string) ([]byte, error) {
	flags := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.symlinks=false",
		"-c", "protocol.allow=never", "-c", "protocol.https.allow=always",
		"-c", "protocol.file.allow=always", "-c", "http.followRedirects=false"}
	cmd := exec.CommandContext(ctx, "git", append(flags, args...)...)
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, "GIT_") {
			cmd.Env = append(cmd.Env, env)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Git command failed: %w", err)
	}
	return out, nil
}
