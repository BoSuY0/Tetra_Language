package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"tetra_language/tools/internal/v1roadmapexec/broker"
)

type CodeError struct {
	Code string
	Err  error
}

func (e *CodeError) Error() string {
	if e.Err == nil {
		return e.Code
	}
	return e.Code + ": " + e.Err.Error()
}

func (e *CodeError) Unwrap() error { return e.Err }

func coded(code string, err error) error { return &CodeError{Code: code, Err: err} }

func CodeOf(err error) string {
	var target *CodeError
	if errors.As(err, &target) {
		return target.Code
	}
	return broker.CodeOf(err)
}

func IsCode(err error, code string) bool { return CodeOf(err) == code }

type PolicyConfig struct {
	DestinationHost  string
	DestinationPort  int
	ServerName       string
	RootCAPEM        []byte
	SPKISHA256       string
	AllowedMethods   []string
	AllowedPaths     []string
	MaxRequestBytes  uint64
	MaxResponseBytes uint64
}

type Policy struct {
	host             string
	port             int
	serverName       string
	rootPool         *x509.CertPool
	spkiSHA256       string
	methods          map[string]struct{}
	paths            map[string]struct{}
	maxRequestBytes  uint64
	maxResponseBytes uint64
}

func NewPolicy(config PolicyConfig) (Policy, error) {
	ip := net.ParseIP(config.DestinationHost)
	if ip == nil || !ip.IsLoopback() {
		return Policy{}, coded("PROXY_DESTINATION_FORBIDDEN", nil)
	}
	if config.DestinationPort < 1 || config.DestinationPort > 65535 || config.ServerName != config.DestinationHost {
		return Policy{}, coded("PROXY_DESTINATION_FORBIDDEN", nil)
	}
	if !validDigest(config.SPKISHA256) {
		return Policy{}, coded("PROXY_TLS_PIN_INVALID", nil)
	}
	pool := x509.NewCertPool()
	if len(config.RootCAPEM) == 0 || !pool.AppendCertsFromPEM(append([]byte(nil), config.RootCAPEM...)) {
		return Policy{}, coded("PROXY_CA_PIN_INVALID", nil)
	}
	if config.MaxRequestBytes == 0 || config.MaxResponseBytes == 0 || config.MaxRequestBytes > 1<<20 || config.MaxResponseBytes > 1<<20 {
		return Policy{}, coded("PROXY_BOUND_INVALID", nil)
	}
	methods := make(map[string]struct{}, len(config.AllowedMethods))
	for _, method := range config.AllowedMethods {
		if method == "" || method != strings.ToUpper(method) || strings.ContainsAny(method, " \t\r\n") {
			return Policy{}, coded("PROXY_METHOD_FORBIDDEN", nil)
		}
		methods[method] = struct{}{}
	}
	paths := make(map[string]struct{}, len(config.AllowedPaths))
	for _, allowed := range config.AllowedPaths {
		if err := validatePath(allowed); err != nil {
			return Policy{}, err
		}
		paths[allowed] = struct{}{}
	}
	if len(methods) == 0 || len(paths) == 0 {
		return Policy{}, coded("PROXY_POLICY_EMPTY", nil)
	}
	return Policy{host: config.DestinationHost, port: config.DestinationPort, serverName: config.ServerName, rootPool: pool, spkiSHA256: config.SPKISHA256, methods: methods, paths: paths, maxRequestBytes: config.MaxRequestBytes, maxResponseBytes: config.MaxResponseBytes}, nil
}

func validDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, ch := range value {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validatePath(value string) error {
	if value == "" || value[0] != '/' || path.Clean(value) != value || strings.Contains(value, "%") || strings.Contains(value, "//") || strings.ContainsAny(value, "?#\\") {
		return coded("PROXY_PATH_FORBIDDEN", nil)
	}
	return nil
}

type SemanticRequest struct {
	DescriptorID string         `json:"descriptor_id"`
	Binding      broker.Binding `json:"binding"`
	Sequence     uint64         `json:"sequence"`
	Method       string         `json:"method"`
	Path         string         `json:"path"`
	Host         string         `json:"host,omitempty"`
	Scheme       string         `json:"scheme,omitempty"`
	Body         []byte         `json:"body,omitempty"`
}

type SemanticResponse struct {
	StatusCode   int    `json:"status_code"`
	Body         []byte `json:"body,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

type Proxy struct {
	policy   Policy
	registry *broker.Registry
	secret   *broker.Secret
	client   *http.Client
}

func New(policy Policy, registry *broker.Registry, secret *broker.Secret) (*Proxy, error) {
	if registry == nil || secret == nil {
		return nil, coded("PROXY_DEPENDENCY_INVALID", nil)
	}
	if err := policy.validate(); err != nil {
		return nil, err
	}
	expectedAddress := net.JoinHostPort(policy.host, strconv.Itoa(policy.port))
	dialer := &net.Dialer{}
	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    policy.rootPool,
		ServerName: policy.serverName,
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return coded("PROXY_TLS_PIN_MISMATCH", nil)
			}
			digest := sha256.Sum256(state.PeerCertificates[0].RawSubjectPublicKeyInfo)
			if hex.EncodeToString(digest[:]) != policy.spkiSHA256 {
				return coded("PROXY_TLS_PIN_MISMATCH", nil)
			}
			return nil
		},
	}
	transport := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		ForceAttemptHTTP2: false,
		TLSClientConfig:   tlsConfig,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != expectedAddress {
				return nil, coded("PROXY_DESTINATION_FORBIDDEN", nil)
			}
			return dialer.DialContext(ctx, network, address)
		},
		TLSNextProto: make(map[string]func(string, *tls.Conn) http.RoundTripper),
	}
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return coded("PROXY_REDIRECT_FORBIDDEN", nil)
	}}
	return &Proxy{policy: policy, registry: registry, secret: secret, client: client}, nil
}

func (p Policy) validate() error {
	if ip := net.ParseIP(p.host); ip == nil || !ip.IsLoopback() || p.port < 1 || p.port > 65535 || p.serverName != p.host || p.rootPool == nil || !validDigest(p.spkiSHA256) || len(p.methods) == 0 || len(p.paths) == 0 || p.maxRequestBytes == 0 || p.maxResponseBytes == 0 {
		return coded("PROXY_POLICY_INVALID", nil)
	}
	return nil
}

func (p *Proxy) Handle(ctx context.Context, request SemanticRequest) (SemanticResponse, error) {
	if request.Host != "" || request.Scheme != "" {
		return SemanticResponse{}, coded("PROXY_DESTINATION_FORBIDDEN", nil)
	}
	if _, allowed := p.policy.methods[request.Method]; !allowed {
		return SemanticResponse{}, coded("PROXY_METHOD_FORBIDDEN", nil)
	}
	if err := validatePath(request.Path); err != nil {
		return SemanticResponse{}, err
	}
	if _, allowed := p.policy.paths[request.Path]; !allowed {
		return SemanticResponse{}, coded("PROXY_PATH_FORBIDDEN", nil)
	}
	if uint64(len(request.Body)) > p.policy.maxRequestBytes {
		return SemanticResponse{}, coded("PROXY_REQUEST_TOO_LARGE", nil)
	}
	if err := p.registry.Authorize(request.DescriptorID, broker.DescriptorSemanticProxy, request.Binding, request.Sequence); err != nil {
		return SemanticResponse{}, err
	}
	secret, err := p.secret.ReadAll(4096)
	if err != nil {
		return SemanticResponse{}, err
	}
	destination := url.URL{Scheme: "https", Host: net.JoinHostPort(p.policy.host, strconv.Itoa(p.policy.port)), Path: request.Path}
	httpRequest, err := http.NewRequestWithContext(ctx, request.Method, destination.String(), strings.NewReader(string(request.Body)))
	if err != nil {
		return SemanticResponse{}, coded("PROXY_REQUEST_INVALID", nil)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+string(secret))
	httpRequest.Header.Set("Content-Type", "application/octet-stream")
	response, err := p.client.Do(httpRequest)
	if err != nil {
		return SemanticResponse{}, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return SemanticResponse{}, coded("PROXY_REDIRECT_FORBIDDEN", nil)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, int64(p.policy.maxResponseBytes)+1))
	if err != nil {
		return SemanticResponse{}, coded("PROXY_RESPONSE_READ_FAILED", nil)
	}
	if uint64(len(body)) > p.policy.maxResponseBytes {
		return SemanticResponse{}, coded("PROXY_RESPONSE_TOO_LARGE", nil)
	}
	if bytes.Contains(body, secret) {
		return SemanticResponse{}, coded("PROXY_SECRET_ECHO_FORBIDDEN", nil)
	}
	return SemanticResponse{StatusCode: response.StatusCode, Body: body}, nil
}

func (p Policy) String() string {
	return fmt.Sprintf("campaign-loopback-v1:%s:%d", p.host, p.port)
}
