//go:build linux

package command

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const (
	githubCLIVerifierVersion = "2.102.1"
	githubCLIVerifierLimit   = 128 << 20
	githubCLIInputLimit      = 8 << 20
	githubCLIOutputLimit     = 16 << 20
	githubCLIResultMediaType = "application/vnd.dev.sigstore.verificationresult+json;version=0.1"
	githubCLIRootMediaType   = "application/vnd.dev.sigstore.trustedroot+json;version=0.1"
	githubCLIBundleMediaType = "application/vnd.dev.sigstore.bundle.v0.3+json"
)

var githubCLIRef = regexp.MustCompile(`^refs/[^[:space:][:cntrl:]]+$`)

type githubCLIAttestationPolicy struct {
	githubWitnessPolicy
	SourceWorkflowURI, SourceWorkflowSHA string
	RepositoryID, RunID, RunAttempt      uint64
	StartMS, CutoffMS                    int64
}

type githubCLIAttestationVerifier struct {
	Scratch                             string
	Executable, TrustedRoot             []byte
	ExecutableSHA256, TrustedRootSHA256 string
}

func (v githubCLIAttestationVerifier) verifyAttestation(
	ctx context.Context, p githubCLIAttestationPolicy, subject, bundle []byte,
) (githubWitnessCertificate, error) {
	empty := githubWitnessCertificate{}
	if !githubWitnessRepository.MatchString(p.SourceRepositoryURI) ||
		!githubCLIRef.MatchString(p.SourceRef) || !gitObjectID.MatchString(p.SourceSHA) ||
		!githubWitnessSigner.MatchString(p.SourceWorkflowURI) ||
		!strings.HasPrefix(p.SourceWorkflowURI, p.SourceRepositoryURI+"/.github/workflows/") ||
		!gitObjectID.MatchString(p.SourceWorkflowSHA) ||
		!githubWitnessSigner.MatchString(p.SignerWorkflowURI) ||
		!gitObjectID.MatchString(p.SignerWorkflowSHA) ||
		p.RepositoryID == 0 || p.RunID == 0 || p.RunAttempt == 0 ||
		p.StartMS <= 0 || p.CutoffMS <= p.StartMS {
		return empty, fmt.Errorf("independent GitHub attestation policy is incomplete")
	}
	if len(subject) == 0 || len(subject) > githubCLIInputLimit ||
		len(bundle) == 0 || len(bundle) > githubCLIInputLimit ||
		len(v.Executable) == 0 || len(v.Executable) > githubCLIVerifierLimit ||
		len(v.TrustedRoot) == 0 || len(v.TrustedRoot) > githubCLIInputLimit {
		return empty, fmt.Errorf("GitHub verifier input is absent or exceeds its bound")
	}
	subject, bundle = bytes.Clone(subject), bytes.Clone(bundle)
	tool, root := bytes.Clone(v.Executable), bytes.Clone(v.TrustedRoot)
	if providerWitnessDigest(tool) != v.ExecutableSHA256 ||
		providerWitnessDigest(root) != v.TrustedRootSHA256 || !validGitHubCLITrustedRoot(root) {
		return empty, fmt.Errorf("GitHub verifier or trust root does not match its independent pin")
	}
	var parsedBundle githubCLIObject
	err := strictjson.DecodeExtensibleUseNumber(bundle, &parsedBundle, githubCLILimits())
	if err != nil || parsedBundle.text("mediaType") != githubCLIBundleMediaType ||
		parsedBundle.object("verificationMaterial") == nil ||
		parsedBundle.object("dsseEnvelope").text("payloadType") != "application/vnd.in-toto+json" {
		return empty, fmt.Errorf("expected one supported local Sigstore DSSE bundle")
	}

	if !filepath.IsAbs(v.Scratch) || filepath.Clean(v.Scratch) != v.Scratch {
		return empty, fmt.Errorf("independent GitHub verifier scratch must be an absolute path")
	}
	if canonical, err := filepath.EvalSymlinks(v.Scratch); err != nil || canonical != v.Scratch {
		return empty, fmt.Errorf("independent GitHub verifier scratch is unavailable or redirected")
	}
	if dir, err := os.Stat(v.Scratch); err != nil || !dir.IsDir() || dir.Mode().Perm()&0o077 != 0 {
		return empty, fmt.Errorf("independent GitHub verifier scratch is not private")
	}
	dir, err := os.MkdirTemp(v.Scratch, "gh-attestation-")
	if err != nil {
		return empty, fmt.Errorf("cannot stage the independent GitHub verifier")
	}
	defer os.RemoveAll(dir)
	for _, file := range []struct {
		name string
		data []byte
		mode os.FileMode
	}{
		{"gh", tool, 0o500},
		{"trusted_root.jsonl", root, 0o400},
		{"witness", subject, 0o400},
		{"bundle.json", bundle, 0o400},
	} {
		if err := os.WriteFile(filepath.Join(dir, file.name), file.data, file.mode); err != nil {
			return empty, fmt.Errorf("cannot stage the independent GitHub verifier inputs")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	version, err := runGitHubCLI(ctx, dir, 4096, "--version")
	tag := "https://github.com/cli/cli/releases/tag/v" + githubCLIVerifierVersion
	banner, release, ok := strings.Cut(strings.TrimSpace(string(version)), "\n")
	if err != nil || !ok || release != tag ||
		!strings.HasPrefix(banner, "gh version "+githubCLIVerifierVersion+" (") ||
		!strings.HasSuffix(banner, ")") {
		return empty, fmt.Errorf("unsupported independently pinned GitHub CLI version")
	}

	raw, err := runGitHubCLI(ctx, dir, githubCLIOutputLimit,
		"attestation", "verify", "./witness",
		"--hostname=github.com", "--format=json", "--digest-alg=sha256",
		"--bundle=bundle.json", "--custom-trusted-root=trusted_root.jsonl",
		"--repo="+strings.TrimPrefix(p.SourceRepositoryURI, "https://github.com/"),
		"--cert-oidc-issuer="+githubWitnessIssuer, "--predicate-type="+githubWitnessPredicate,
		"--source-ref="+p.SourceRef, "--source-digest="+p.SourceSHA,
		"--signer-workflow="+strings.TrimPrefix(p.SignerWorkflowURI, "https://"),
		"--signer-digest="+p.SignerWorkflowSHA)
	if err != nil {
		return empty, fmt.Errorf("offline GitHub attestation verification failed")
	}
	return normalizeGitHubCLIResult(raw, parsedBundle, p, providerWitnessDigest(subject))
}

func validGitHubCLITrustedRoot(raw []byte) bool {
	if !bytes.HasSuffix(raw, []byte("\n")) {
		return false
	}
	lines := bytes.SplitN(raw[:len(raw)-1], []byte("\n"), 9)
	if len(lines) > 8 {
		return false
	}
	for _, line := range lines {
		var root githubCLIObject
		if strictjson.DecodeExtensibleUseNumber(line, &root, githubCLILimits()) != nil ||
			root.text("mediaType") != githubCLIRootMediaType {
			return false
		}
	}
	return true
}

type githubCLIOutput struct {
	data  bytes.Buffer
	limit int
}

func (b *githubCLIOutput) Write(raw []byte) (int, error) {
	if len(raw) > b.limit-b.data.Len() {
		return 0, fmt.Errorf("GitHub CLI output exceeds its bound")
	}
	return b.data.Write(raw)
}

func runGitHubCLI(ctx context.Context, dir string, limit int, argv ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "gh"), argv...)
	cmd.Dir = dir
	cmd.Env = []string{
		"HOME=" + dir, "GH_CONFIG_DIR=" + dir, "XDG_CONFIG_HOME=" + dir,
		"XDG_CACHE_HOME=" + dir, "XDG_DATA_HOME=" + dir, "TMPDIR=" + dir,
		"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_NO_EXTENSION_UPDATE_NOTIFIER=1",
		"NO_COLOR=1", "LANG=C", "TZ=UTC",
	}
	cmd.WaitDelay = 250 * time.Millisecond
	stdout := githubCLIOutput{limit: limit}
	cmd.Stdout, cmd.Stderr = &stdout, io.Discard
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return stdout.data.Bytes(), nil
}

type githubCLIObject map[string]any

func (o githubCLIObject) text(key string) string {
	value, _ := o[key].(string)
	return value
}

func (o githubCLIObject) object(key string) githubCLIObject {
	value, _ := o[key].(map[string]any)
	return value
}

func githubCLILimits() strictjson.Limits {
	return strictjson.Limits{MaxInputBytes: githubCLIOutputLimit, MaxDepth: 48,
		MaxArrayItems: 2048, MaxObjectKeys: 2048, MaxValues: 32000,
		MaxStringBytes: githubCLIInputLimit}
}

func normalizeGitHubCLIResult(
	raw []byte, bundle githubCLIObject, p githubCLIAttestationPolicy, subjectSHA string,
) (githubWitnessCertificate, error) {
	empty := githubWitnessCertificate{}
	var rows []githubCLIObject
	err := strictjson.DecodeExtensibleUseNumber(raw, &rows, githubCLILimits())
	if err != nil || len(rows) != 1 {
		return empty, fmt.Errorf("expected exactly one bounded GitHub CLI verified result")
	}
	if echoed := rows[0].object("attestation").object("bundle"); echoed == nil ||
		!reflect.DeepEqual(echoed, bundle) {
		return empty, fmt.Errorf("verified result does not describe the staged bundle")
	}
	result := rows[0].object("verificationResult")
	statement, signature := result.object("statement"), result.object("signature")
	if result.text("mediaType") != githubCLIResultMediaType ||
		statement.text("_type") != "https://in-toto.io/Statement/v1" ||
		statement.text("predicateType") != githubWitnessPredicate {
		return empty, fmt.Errorf("unsupported GitHub CLI verification result or signed statement")
	}
	subjects, _ := statement["subject"].([]any)
	if len(subjects) != 1 {
		return empty, fmt.Errorf("expected one signed witness subject")
	}
	subject, _ := subjects[0].(map[string]any)
	sum := githubCLIObject(subject).object("digest").text("sha256")
	if sum == "" || sum != subjectSHA {
		return empty, fmt.Errorf("signed witness SHA-256 does not match the staged bytes")
	}
	if _, keyOnly := signature["publicKeyId"]; keyOnly {
		return empty, fmt.Errorf("GitHub Actions certificate verification required")
	}
	cert := signature.object("certificate")
	invocation := fmt.Sprintf("%s/actions/runs/%d/attempts/%d",
		p.SourceRepositoryURI, p.RunID, p.RunAttempt)
	repoID := cert.text("sourceRepositoryIdentifier")
	id, err := strconv.ParseUint(repoID, 10, 64)
	if err != nil || strconv.FormatUint(id, 10) != repoID || id != p.RepositoryID ||
		cert.text("issuer") != githubWitnessIssuer ||
		cert.text("sourceRepositoryURI") != p.SourceRepositoryURI ||
		cert.text("sourceRepositoryRef") != p.SourceRef ||
		cert.text("sourceRepositoryDigest") != p.SourceSHA ||
		cert.text("buildConfigURI") != p.SourceWorkflowURI ||
		cert.text("buildConfigDigest") != p.SourceWorkflowSHA ||
		cert.text("subjectAlternativeName") != p.SignerWorkflowURI ||
		cert.text("buildSignerURI") != p.SignerWorkflowURI ||
		cert.text("buildSignerDigest") != p.SignerWorkflowSHA ||
		cert.text("runInvocationURI") != invocation {
		return empty, fmt.Errorf("verified GitHub certificate does not match independent policy")
	}
	timestamps, _ := result["verifiedTimestamps"].([]any)
	if len(timestamps) == 0 || len(timestamps) > 16 {
		return empty, fmt.Errorf("verified observer timestamps are missing or ambiguous")
	}
	var earliest time.Time
	for _, value := range timestamps {
		ts, _ := value.(map[string]any)
		timestamp := githubCLIObject(ts)
		kind := timestamp.text("type")
		when, err := time.Parse(time.RFC3339Nano, timestamp.text("timestamp"))
		if err != nil || (kind != "Tlog" && kind != "TimestampAuthority") ||
			timestamp.text("uri") == "" || when.Before(time.UnixMilli(p.StartMS)) ||
			when.After(time.UnixMilli(p.CutoffMS)) {
			return empty, fmt.Errorf("verified observer timestamp is invalid or outside the window")
		}
		if earliest.IsZero() || when.Before(earliest) {
			earliest = when
		}
	}
	return githubWitnessCertificate{
		Issuer: cert.text("issuer"), PredicateType: statement.text("predicateType"), SubjectSHA256: sum,
		SourceRepositoryID: id, SourceRepositoryURI: cert.text("sourceRepositoryURI"),
		SourceRef: cert.text("sourceRepositoryRef"), SourceSHA: cert.text("sourceRepositoryDigest"),
		SignerWorkflowURI: cert.text("buildSignerURI"), SignerWorkflowSHA: cert.text("buildSignerDigest"),
		InvocationURI: cert.text("runInvocationURI"), VerifiedAtMS: earliest.UnixMilli(),
	}, nil
}
