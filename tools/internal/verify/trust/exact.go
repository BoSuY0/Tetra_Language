//go:build linux

package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
)

type ColdDerivationPlan struct {
	Commands [][]string
	Env      []string
}

func (d *Deriver) ColdPlan(slot string) (ColdDerivationPlan, error) {
	if _, err := d.safeSlot(slot); err != nil {
		return ColdDerivationPlan{}, err
	}
	if !filepath.IsAbs(d.GoBinary) || d.GoCache == d.GoTmp {
		return ColdDerivationPlan{}, errors.New("cold trust requires pinned Go and separate scratch")
	}
	for _, path := range []string{d.GoCache, d.GoTmp} {
		if err := d.checkGoCache(path); err != nil {
			return ColdDerivationPlan{}, err
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			return ColdDerivationPlan{}, errors.New("cold trust scratch path is not pinned")
		}
	}
	return ColdDerivationPlan{Commands: generatorCommands(d.GoBinary),
		Env: generatorJobEnvironment(d.GoCache, d.GoTmp)}, nil
}

func ColdOutputDigests(slot string) ([]string, error) {
	raw, err := readOutputs(slot)
	if err != nil {
		return nil, err
	}
	digests := make([]string, len(raw))
	for i, data := range raw {
		sum := sha256.Sum256(data)
		digests[i] = hex.EncodeToString(sum[:])
	}
	return digests, nil
}
