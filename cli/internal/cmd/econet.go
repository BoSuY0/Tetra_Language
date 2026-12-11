package cmd

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"path/filepath"
	"strings"

	"tetra_language/cli/internal/econet"
)

func (cli cliInvocation) compileImage(ctx context.Context, root string, key ed25519.PrivateKey,
) (*econet.Image, error) {
	m, err := parseCapsule(filepath.Join(root, "Capsule.t4"))
	if err != nil {
		return nil, err
	}
	src, err := cli.resolveTodexInput(root)
	if err != nil {
		return nil, err
	}
	return econet.Compile(ctx, src.Entry, src.Options, m, key)
}

func (cli cliInvocation) meshImages(ctx context.Context, root string, key ed25519.PrivateKey,
) (map[string]*econet.Image, error) {
	members, err := serviceMembers(root)
	if err != nil {
		return nil, err
	}
	images := map[string]*econet.Image{}
	for id, pkg := range members {
		img, err := cli.compileImage(ctx, pkg.root, key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		images[strings.TrimPrefix(id, "tetra://")] = img
	}
	for _, pkg := range members {
		for _, s := range pkg.manifest.Services {
			dep := images[strings.TrimPrefix(s.ID, "tetra://")]
			if dep == nil {
				return nil, fmt.Errorf("service %s is missing", s.ID)
			}
			if err := dep.Contract.Check(s.Contract); err != nil {
				return nil, err
			}
		}
	}
	return images, nil
}
