//go:build linux && amd64

package auditfacts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

var (
	gitOID    = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
	sha256RE  = regexp.MustCompile(`^[a-f0-9]{64}$`)
	attemptID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
)

func validRequest(req Request) bool {
	id := req.Identity
	if id.Mode != "full" || id.Profile != testallplan.FullProfile ||
		!gitOID.MatchString(id.CandidateSHA) || !gitOID.MatchString(id.CandidateTree) ||
		len(id.CandidateSHA) != len(id.CandidateTree) || !attemptID.MatchString(id.AttemptID) ||
		!sha256RE.MatchString(id.PlanSHA256) || !sha256RE.MatchString(req.AuditBinarySHA) ||
		filepath.Base(req.AuditBinary) != answer.TestAllAuditExecutable ||
		!canonicalPath(req.Repository) || !canonicalPath(req.PrivateScratch) ||
		!canonicalPath(req.AuditBinary) || inside(req.Repository, req.AuditBinary) ||
		inside(req.PrivateScratch, req.AuditBinary) || inside(req.Repository, req.PrivateScratch) ||
		inside(req.PrivateScratch, req.Repository) {
		return false
	}
	repo, err := os.Stat(req.Repository)
	if err != nil || !repo.IsDir() {
		return false
	}
	scratch, err := os.Stat(req.PrivateScratch)
	if err != nil || !scratch.IsDir() || scratch.Mode().Perm() != 0o700 {
		return false
	}
	stat, ok := scratch.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

func canonicalPath(path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && filepath.IsAbs(path) && resolved == path
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func bindAuditInputs(
	ctx context.Context, req Request,
) (binary, document []byte, blob string, err error) {
	binary, err = readBoundFile(req.AuditBinary, limitTool)
	if err != nil || digest(binary) != req.AuditBinarySHA ||
		!answer.TestAllAuditBinaryMatches(binary, answer.TestAllAuditToolchain) ||
		!staticAuditELF(binary) {
		return nil, nil, "", errors.New("pinned static audit binary is unavailable or changed")
	}
	git := func(args ...string) ([]byte, error) { return readGit(ctx, req.Repository, args...) }
	head, err := git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || string(head) != req.Identity.CandidateSHA+"\n" {
		return nil, nil, "", errors.New("checked-out audit candidate does not match")
	}
	tree, err := git("rev-parse", "--verify", req.Identity.CandidateSHA+"^{tree}")
	if err != nil || string(tree) != req.Identity.CandidateTree+"\n" {
		return nil, nil, "", errors.New("checked-out audit candidate tree does not match")
	}
	entry, err := git("ls-tree", "-z", req.Identity.CandidateTree, "--", answer.TestAllAuditPath)
	left, path, _ := strings.Cut(string(entry), "\t")
	fields := strings.Fields(left)
	if err != nil || path != answer.TestAllAuditPath+"\x00" || len(fields) != 3 ||
		fields[0] != "100644" || fields[1] != "blob" || !gitOID.MatchString(fields[2]) {
		return nil, nil, "", errors.New("audit input is not the expected tracked regular blob")
	}
	source := filepath.Join(req.Repository, answer.TestAllAuditPath)
	if !canonicalPath(source) {
		return nil, nil, "", errors.New("checked-out audit input path is not canonical")
	}
	document, err = readBoundFile(source, limitDocument)
	if err != nil || len(document) == 0 {
		return nil, nil, "", errors.New("checked-out audit input is unavailable")
	}
	raw, err := git("cat-file", "blob", fields[2])
	if err != nil || !bytes.Equal(document, raw) {
		return nil, nil, "", errors.New("checked-out audit input differs from the Git blob")
	}
	return binary, document, fields[2], nil
}

func staticAuditELF(raw []byte) bool {
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	defer file.Close()
	if file.Machine != elf.EM_X86_64 || file.Class != elf.ELFCLASS64 || file.Type != elf.ET_EXEC {
		return false
	}
	for _, program := range file.Progs {
		if program.Type == elf.PT_INTERP || program.Type == elf.PT_DYNAMIC {
			return false
		}
	}
	return true
}

func readGit(ctx context.Context, root string, args ...string) ([]byte, error) {
	fixed := []string{"--no-replace-objects", "--literal-pathspecs", "-c", "core.fsmonitor=false",
		"-C", root}
	cmd := exec.CommandContext(ctx, "/usr/bin/git", append(fixed, args...)...)
	cmd.Env = []string{"LANG=C", "TZ=UTC", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"}
	var output boundedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil || output.exceeded {
		return nil, errors.New("bounded audit Git read failed")
	}
	return output.Bytes(), nil
}

func ReadBoundedGitBlob(ctx context.Context, gitDir, oid string, remaining int64) ([]byte, error) {
	if !filepath.IsAbs(gitDir) || filepath.Clean(gitDir) != gitDir || !gitOID.MatchString(oid) {
		return nil, errors.New("bounded Git blob identity is unavailable")
	}
	rawSize, err := readGit(ctx, gitDir, "--git-dir=.", "cat-file", "-s", oid)
	size, sizeErr := strconv.ParseInt(strings.TrimSuffix(string(rawSize), "\n"), 10, 64)
	if err != nil || sizeErr != nil || size < 0 || size > limitDocument || size > remaining ||
		string(rawSize) != strconv.FormatInt(size, 10)+"\n" {
		return nil, errors.New("Git blob size is unavailable or exceeds the data limit")
	}
	raw, err := readGit(ctx, gitDir, "--git-dir=.", "cat-file", "blob", oid)
	if err != nil || int64(len(raw)) != size {
		return nil, errors.New("bounded Git blob read is incomplete")
	}
	return raw, nil
}

func readBoundFile(path string, limit int64) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > limit {
		return nil, errors.New("audit artifact is not a bounded regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	after, statErr := os.Lstat(path)
	if err != nil || int64(len(raw)) != stat.Size() || statErr != nil ||
		!os.SameFile(stat, after) || !stat.ModTime().Equal(after.ModTime()) ||
		stat.Size() != after.Size() {
		return nil, errors.New("audit artifact changed during read")
	}
	return raw, nil
}

func retain(dir, name string, raw []byte) (Artifact, error) {
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return Artifact{}, err
	}
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{Name: name, SHA256: digest(raw), Bytes: len(raw)}, nil
}

func retainedMatch(dir string, artifact Artifact, limit int64) bool {
	path := filepath.Join(dir, artifact.Name)
	raw, err := readBoundFile(path, limit)
	stat, statErr := os.Lstat(path)
	return err == nil && statErr == nil && stat.Mode().Perm() == 0o400 &&
		len(raw) == artifact.Bytes && digest(raw) == artifact.SHA256
}

func digest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
