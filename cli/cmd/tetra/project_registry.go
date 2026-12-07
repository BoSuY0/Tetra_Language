package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tetra_language/cli/internal/cmd/ecopm"
	"tetra_language/compiler"
	"tetra_language/internal/strictjson"
)

func (cli cliInvocation) runPackageEdit(
	command string, args []string, stdout, stderr io.Writer,
) int {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	start := fs.String("project", ".", "project directory or Capsule.t4")
	constraint := ">=0.0.0"
	git := ""
	if command == "add" {
		fs.StringVar(&constraint, "version", constraint, "SemVer requirement")
		fs.StringVar(&git, "git", git, "Git source URL and #ref")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	id := ""
	if command == "update" {
		if fs.NArg() != 0 {
			fmt.Fprintln(stderr, "tetra update accepts no package arguments")
			return 2
		}
	} else {
		if fs.NArg() != 1 {
			fmt.Fprintf(stderr, "tetra %s requires one package ID\n", command)
			return 2
		}
		arg := fs.Arg(0)
		if name, wanted, ok := strings.Cut(arg, "@"); ok && command == "add" {
			arg, constraint = name, wanted
		}
		id = "tetra://" + strings.TrimPrefix(arg, "tetra://")
		if !ecopm.ValidID(id) || !ecopm.ValidConstraint(constraint) {
			fmt.Fprintln(stderr, "invalid capsule ID or SemVer constraint")
			return 2
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	lock, err := editProjectPackages(ctx, cli.path(*start), command,
		capsuleDependency{ID: id, Version: constraint, Path: git})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s\n", lock)
	return 0
}

func editProjectPackages(
	ctx context.Context, start, command string, dep capsuleDependency,
) (string, error) {
	dir, err := cliProjectStartDir(start)
	if err != nil {
		return "", err
	}
	path, root, found, err := findProjectCapsule(dir)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("no Capsule.t4 found for %s", start)
	}
	previous, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	m, err := parseCapsuleContents(path, previous)
	if err != nil {
		return "", err
	}
	next := previous
	switch command {
	case "add":
		for _, existing := range m.Dependencies {
			if existing.ID == dep.ID {
				return "", fmt.Errorf("dependency already exists: %s", dep.ID)
			}
		}
		if dep.Path != "" {
			if _, _, err := ecopm.ParseGit(dep.Path); err != nil {
				return "", err
			}
		}
		next = appendDependencyText(previous, dep)
	case "remove":
		var removed int
		next, removed, err = removeDependencyText(path, previous, dep.ID, "")
		if err != nil {
			return "", err
		}
		if removed == 0 {
			return "", fmt.Errorf("dependency not found: %s", dep.ID)
		}
	}
	m, err = parseCapsuleContents(path, next)
	if err != nil {
		return "", err
	}
	packages, lock, external, err := resolveProjectPackages(ctx, root, m, true, false)
	if err != nil {
		return "", err
	}
	_, deps, err := walkProjectDependencyGraph(root, m,
		map[string]int{root: projectDependencyVisiting}, []string{root}, packages)
	if err != nil {
		return "", err
	}
	manifests := append([]capsuleManifest{m}, deps...)
	if err := validateCapsuleGraph(manifests, ""); err != nil {
		return "", err
	}
	legacy, err := buildEcoLockWithArtifactHashes(manifests)
	if err != nil {
		return "", err
	}
	var data []byte
	if external {
		lock.GraphSHA256 = legacy.GraphSHA256
		data, err = lock.Bytes()
	} else {
		data, err = json.MarshalIndent(legacy, "", "  ")
		data = append(data, '\n')
	}
	if err != nil {
		return "", err
	}
	changed := !bytes.Equal(previous, next)
	if changed {
		if err := ecopm.WriteFile(path, next, 0o644); err != nil {
			return "", err
		}
	}
	lockPath := filepath.Join(root, compiler.SemanticLockFileName)
	if err := ecopm.WriteFile(lockPath, data, 0o644); err != nil {
		if changed {
			err = errors.Join(err, ecopm.WriteFile(path, previous, 0o644))
		}
		return "", err
	}
	return lockPath, nil
}

type registrySession struct {
	Origin string `json:"origin"`
	Token  string `json:"token"`
}

func (cli cliInvocation) registrySessionPath() string {
	return cli.path(filepath.Join(".tetra_cache", "eco", "session.json"))
}

func (cli cliInvocation) runRegistryLogin(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eco login", flag.ContinueOnError)
	fs.SetOutput(stderr)
	origin := fs.String("registry", os.Getenv("TETRA_REGISTRY"), "TetraHub HTTPS origin")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "eco login accepts no positional arguments")
		return 2
	}
	registry, err := ecopm.OpenRegistry(*origin)
	token := os.Getenv("TETRA_REGISTRY_TOKEN")
	if err == nil {
		err = registry.Login(context.Background(), token)
	}
	if err == nil {
		path := cli.registrySessionPath()
		err = os.MkdirAll(filepath.Dir(path), 0o700)
		if err == nil {
			raw, _ := json.Marshal(registrySession{Origin: registry.Origin, Token: token})
			err = ecopm.WriteFile(path, raw, 0o600)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Logged in to %s\n", registry.Origin)
	return 0
}

func (cli cliInvocation) registryToken(origin string) (string, error) {
	if token := os.Getenv("TETRA_REGISTRY_TOKEN"); token != "" {
		return token, nil
	}
	path := cli.registrySessionPath()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("run tetra eco login or set TETRA_REGISTRY_TOKEN")
	}
	raw, err := os.ReadFile(path)
	var session registrySession
	if err != nil || strictjson.NewDecoder(raw, strictjson.DefaultLimits()).Decode(&session) != nil ||
		session.Origin != origin || session.Token == "" {
		return "", fmt.Errorf("no valid TetraHub session for %s", origin)
	}
	return session.Token, nil
}

func (cli cliInvocation) runProjectPublish(args []string, stdout, stderr io.Writer) int {
	remote := os.Getenv("TETRA_REGISTRY") != ""
	for i, arg := range args {
		if value, ok := strings.CutPrefix(arg, "--registry="); ok {
			remote = strings.Contains(value, "://")
		} else if arg == "--registry" && i+1 < len(args) {
			remote = strings.Contains(args[i+1], "://")
		}
	}
	if !remote {
		return runEcoPublish(args, stdout, stderr)
	}
	fs := flag.NewFlagSet("eco publish", flag.ContinueOnError)
	fs.SetOutput(stderr)
	origin := fs.String("registry", os.Getenv("TETRA_REGISTRY"), "TetraHub HTTPS origin")
	key := fs.String("key", os.Getenv("TETRA_PUBLISH_KEY"), "private Ed25519 key file")
	pkg := fs.String("package", "", "packaged capsule archive")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	path, err := resolveEcoPackageArg(fs, *pkg, "eco publish")
	if err != nil || *key == "" {
		fmt.Fprintln(stderr, "eco publish requires a package archive and --key")
		return 2
	}
	if err := cli.publishRegistryArchive(*origin, cli.path(*key), cli.path(path)); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Published signed archive: %s\n", path)
	return 0
}

func (cli cliInvocation) publishRegistryArchive(origin, key, path string) error {
	registry, err := ecopm.OpenRegistry(origin)
	if err != nil {
		return err
	}
	token, err := cli.registryToken(registry.Origin)
	if err != nil {
		return err
	}
	info, err := os.Lstat(key)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > 4096 {
		return fmt.Errorf("publisher key must be a private Ed25519 PEM or base64 seed file")
	}
	keyBytes, err := os.ReadFile(key)
	if err != nil {
		return err
	}
	private, err := decodePublisherKey(keyBytes)
	if err != nil {
		return err
	}
	archive, err := readPackageArchive(path)
	if err != nil {
		return err
	}
	entries, err := verifiedEcoArchive(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	name := compiler.CapsuleFileName
	if _, found := entries[name]; !found {
		name = compiler.LegacyCapsuleFileName
	}
	m, err := parseCapsuleContents(name, entries[name])
	if err != nil {
		return err
	}
	if !m.Native.Empty() {
		return fmt.Errorf("fetched packages may not run native build steps")
	}
	for _, dep := range m.Dependencies {
		if dep.Path != "" {
			return fmt.Errorf("published packages may only name registry dependencies")
		}
	}
	release, err := ecopm.Sign(m.ID, m.Version, archive, private)
	if err != nil {
		return err
	}
	return registry.Publish(context.Background(), token, release, archive)
}

func decodePublisherKey(raw []byte) (ed25519.PrivateKey, error) {
	if block, rest := pem.Decode(raw); block != nil {
		if block.Type == "PRIVATE KEY" && len(bytes.TrimSpace(rest)) == 0 {
			key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
			if private, ok := key.(ed25519.PrivateKey); err == nil && ok {
				return private, nil
			}
		}
		return nil, fmt.Errorf("invalid Ed25519 PKCS#8 publisher key")
	}
	seed, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("invalid Ed25519 publisher seed")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func runRegistryServer(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eco tetrahub serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("listen", "127.0.0.1:8080", "address:port (use TLS outside loopback)")
	store := fs.String("store", ".tetra_cache/hub", "private registry store")
	keyFile := fs.String("publishers", "", "JSON object: capsule IDs mapped to public keys")
	cert := fs.String("tls-cert", "", "PEM certificate path")
	key := fs.String("tls-key", "", "PEM TLS key path")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	host, _, err := net.SplitHostPort(*addr)
	token := os.Getenv("TETRA_HUB_TOKEN")
	if err != nil || fs.NArg() != 0 || *keyFile == "" || token == "" ||
		((*cert == "") != (*key == "")) || (*cert == "" && !ecopm.IsLoopback(host)) {
		fmt.Fprintln(stderr, "serve requires --publishers, TETRA_HUB_TOKEN, and TLS outside loopback")
		return 2
	}
	raw, err := os.ReadFile(*keyFile)
	keys := map[string]string{}
	if err == nil {
		err = strictjson.NewDecoder(raw, strictjson.DefaultLimits()).Decode(&keys)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	server := &http.Server{Addr: *addr, Handler: ecopm.NewHub(*store, token, keys),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	fmt.Fprintf(stdout, "TetraHub listening on %s\n", *addr)
	if *cert == "" {
		err = server.ListenAndServe()
	} else {
		err = server.ListenAndServeTLS(*cert, *key)
	}
	fmt.Fprintln(stderr, err)
	return 1
}

func signedTrustSnapshot(lock ecopm.Lock, raw []byte) any {
	return struct {
		Schema     string      `json:"schema"`
		LockSHA256 string      `json:"lock_sha256"`
		Packages   []ecopm.Pin `json:"packages"`
	}{"tetra.eco.signature-snapshot.v1", "sha256:" + ecopm.Digest(raw), lock.Pins}
}
