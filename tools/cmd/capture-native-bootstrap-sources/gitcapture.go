package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	git "github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	gitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"
)

type gitObservationTransport struct {
	roots       *x509.CertPool
	sourceID    string
	allowedHost string
	allowedPath string
	mu          sync.Mutex
	rows        []map[string]any
}

type gitObservedBody struct {
	io.ReadCloser
	owner      *gitObservationTransport
	identity   *connectionIdentity
	transport  *http.Transport
	status     int
	hasher     hash.Hash
	bytes      uint64
	finalized  bool
	finalizeMu sync.Mutex
}

func (transport *gitObservationTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "https" || request.URL.User != nil || request.URL.Host == "" {
		return nil, errors.New("Git smart-HTTP locator invalid")
	}
	infoRefs := request.Method == http.MethodGet &&
		request.URL.Path == transport.allowedPath+"/info/refs" &&
		request.URL.RawQuery == "service=git-upload-pack"
	uploadPack := request.Method == http.MethodPost &&
		request.URL.Path == transport.allowedPath+"/git-upload-pack" &&
		request.URL.RawQuery == ""
	if request.URL.Host != transport.allowedHost || (!infoRefs && !uploadPack) {
		return nil, errors.New("Git smart-HTTP request outside frozen repository")
	}
	identity := &connectionIdentity{}
	inner := &http.Transport{
		Proxy: nil, DisableKeepAlives: true, ForceAttemptHTTP2: false,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 30 * time.Second,
		MaxResponseHeaderBytes: 1 << 20,
		DialTLSContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialTLSOnce(ctx, network, address, transport.roots, identity)
		},
	}
	response, err := inner.RoundTrip(request)
	if err != nil {
		inner.CloseIdleConnections()
		return nil, err
	}
	response.Body = &gitObservedBody{
		ReadCloser: response.Body, owner: transport, identity: identity,
		transport: inner, status: response.StatusCode, hasher: sha256.New(),
	}
	return response, nil
}

func (body *gitObservedBody) Read(buffer []byte) (int, error) {
	count, err := body.ReadCloser.Read(buffer)
	if count > 0 {
		_, _ = body.hasher.Write(buffer[:count])
		body.bytes += uint64(count)
	}
	if errors.Is(err, io.EOF) {
		body.finalize()
	}
	return count, err
}

func (body *gitObservedBody) Close() error {
	var drainErr error
	if body.bytes > aggregateByteLimit {
		drainErr = errors.New("Git smart-HTTP response body exceeds byte limit")
	} else {
		remaining := aggregateByteLimit - body.bytes
		drained, err := io.Copy(io.Discard, io.LimitReader(body, int64(remaining)+1))
		drainErr = err
		if drainErr == nil && uint64(drained) > remaining {
			drainErr = errors.New("Git smart-HTTP response body exceeds byte limit")
		}
	}
	closeErr := body.ReadCloser.Close()
	body.transport.CloseIdleConnections()
	body.finalizeMu.Lock()
	complete := body.finalized
	body.finalizeMu.Unlock()
	if drainErr != nil {
		return drainErr
	}
	if !complete {
		return errors.New("Git smart-HTTP response body not fully consumed")
	}
	return closeErr
}

func (body *gitObservedBody) finalize() {
	body.finalizeMu.Lock()
	defer body.finalizeMu.Unlock()
	if body.finalized {
		return
	}
	body.finalized = true
	row := observationRow(body.owner.sourceID, 0, body.identity, body.status, body.bytes, hex.EncodeToString(body.hasher.Sum(nil)))
	body.owner.mu.Lock()
	body.owner.rows = append(body.owner.rows, row)
	body.owner.mu.Unlock()
}

func (transport *gitObservationTransport) observations() []map[string]any {
	transport.mu.Lock()
	defer transport.mu.Unlock()
	result := make([]map[string]any, len(transport.rows))
	copy(result, transport.rows)
	return result
}

func acquireGitSmartHTTPArchive(ctx context.Context, roots *x509.CertPool, source sourceModel, rule map[string]any) ([]byte, []map[string]any, error) {
	parameters, err := derivationParameterMap(rule)
	if err != nil {
		return nil, nil, err
	}
	commitTime, err := strconv.ParseInt(parameters["commit_time_unix"], 10, 64)
	tagObject := stringValue(source.value, "tag_object")
	vcsRef := stringValue(source.value, "vcs_ref")
	if err != nil || commitTime <= 0 ||
		parameters["repository_source_id"] != source.sourceID ||
		parameters["tag_ref"] != vcsRef || parameters["tag_object"] != tagObject ||
		parameters["commit"] != stringValue(source.value, "peeled_commit") ||
		parameters["tree"] != stringValue(source.value, "tree") ||
		!isHexWidth(tagObject, 40) || !strings.HasPrefix(vcsRef, "refs/tags/") ||
		source.origin+source.path != stringValue(source.value, "vcs_repository") {
		return nil, nil, errors.New("Git smart-HTTP plan identity mismatch")
	}
	repositoryURL, err := url.Parse(source.origin + source.path)
	if err != nil || repositoryURL.Scheme != "https" || repositoryURL.User != nil ||
		repositoryURL.Host == "" || repositoryURL.Path == "" || repositoryURL.RawQuery != "" || repositoryURL.Fragment != "" {
		return nil, nil, errors.New("Git smart-HTTP repository locator invalid")
	}
	observing := &gitObservationTransport{
		roots: roots, sourceID: source.sourceID,
		allowedHost: repositoryURL.Host, allowedPath: repositoryURL.Path,
	}
	httpClient := &http.Client{
		Transport: observing,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	gitclient.InstallProtocol("https", githttp.NewClient(httpClient))
	storage := memory.NewStorage()
	repository, err := git.Init(storage, nil)
	if err != nil {
		return nil, nil, err
	}
	_, err = repository.CreateRemote(&gitconfig.RemoteConfig{Name: "origin", URLs: []string{source.origin + source.path}})
	if err != nil {
		return nil, nil, err
	}
	refName := plumbing.ReferenceName("refs/tetra/capture")
	tagRefName := plumbing.ReferenceName("refs/tetra/tag")
	err = repository.FetchContext(ctx, &git.FetchOptions{
		RemoteName: "origin", Depth: 1, Force: true, Tags: git.NoTags,
		RefSpecs: []gitconfig.RefSpec{
			gitconfig.RefSpec("+" + parameters["commit"] + ":" + refName.String()),
			gitconfig.RefSpec("+" + tagObject + ":" + tagRefName.String()),
		},
	})
	if err != nil {
		return nil, nil, err
	}
	commit, err := repository.CommitObject(plumbing.NewHash(parameters["commit"]))
	if err != nil || commit.TreeHash.String() != parameters["tree"] || commit.Committer.When.Unix() != commitTime {
		return nil, nil, errors.New("Git fetched commit identity mismatch")
	}
	tag, err := repository.TagObject(plumbing.NewHash(tagObject))
	if err != nil || tag.Target.String() != parameters["tag_target"] || tag.Name != strings.TrimPrefix(vcsRef, "refs/tags/") {
		return nil, nil, errors.New("Git fetched tag identity mismatch")
	}
	tree, err := commit.Tree()
	if err != nil {
		return nil, nil, err
	}
	files := make(map[string]archiveFile)
	err = tree.Files().ForEach(func(file *object.File) error {
		reader, err := file.Reader()
		if err != nil {
			return err
		}
		raw, readErr := io.ReadAll(io.LimitReader(reader, int64(aggregateByteLimit)+1))
		closeErr := reader.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil || uint64(len(raw)) > aggregateByteLimit {
			return errors.New("Git blob size limit")
		}
		mode, typeflag := int64(0o644), byte(tar.TypeReg)
		switch file.Mode {
		case filemode.Regular, filemode.Deprecated:
		case filemode.Executable:
			mode = 0o755
		case filemode.Symlink:
			mode, typeflag = 0o777, tar.TypeSymlink
		default:
			return errors.New("Git archive file mode unsupported")
		}
		files[file.Name] = archiveFile{raw: raw, mode: mode, typeflag: typeflag}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	var intermediate bytes.Buffer
	writer := tar.NewWriter(&intermediate)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		file := files[name]
		header := &tar.Header{Name: name, Mode: file.mode, Size: int64(len(file.raw)), Typeflag: tar.TypeReg}
		if file.typeflag == tar.TypeSymlink {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, string(file.raw), 0
		}
		if err := writer.WriteHeader(header); err != nil {
			return nil, nil, err
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := writer.Write(file.raw); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, nil, err
	}
	archive, err := normalizeGitArchive(intermediate.Bytes(), parameters["tree"], "", parameters["commit"], commitTime)
	if err != nil || uint64(len(archive)) != source.expectedBytes || digestBytes(archive) != source.expectedSHA256 {
		return nil, nil, errors.New("Git smart-HTTP archive identity mismatch")
	}
	rows := observing.observations()
	if len(rows) < 2 {
		return nil, nil, errors.New("Git smart-HTTP observation closure incomplete")
	}
	return archive, rows, nil
}
