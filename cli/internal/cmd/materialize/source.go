package materialize

import (
	"bytes"
	"context"

	native "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/ir/tsir"
)

type Source struct {
	Entry   string
	Options native.SourceOptions
	Inputs  []string
}

func (s Source) Build(output, keyPath string) (string, error) {
	p, paths, err := native.Compile(context.Background(), s.Entry, s.Options)
	if err != nil {
		return "", err
	}
	raw, err := signForOutput(p, append(paths, s.Inputs...), output, keyPath)
	if err != nil {
		return "", err
	}
	if err := AtomicWrite(output, raw, 0o644); err != nil {
		return "", err
	}
	return output, nil
}

func signForOutput(p tsir.Program, inputs []string, output, keyPath string) ([]byte, error) {
	keyFile := keyPath
	if keyFile == "" {
		var err error
		keyFile, err = seedPath()
		if err != nil {
			return nil, err
		}
	}
	for _, path := range append(inputs, keyFile) {
		if err := DistinctOutput(path, output); err != nil {
			return nil, err
		}
	}
	key, err := SigningKey(keyPath)
	if err != nil {
		return nil, err
	}
	return tsir.Sign(p, key)
}

func (s Source) Load(ctx context.Context) (*tsir.Bundle, []string, error) {
	p, paths, err := native.Compile(ctx, s.Entry, s.Options)
	paths = append(paths, s.Inputs...)
	if err != nil {
		return nil, paths, err
	}
	key, err := SigningKey("")
	if err != nil {
		return nil, paths, err
	}
	raw, err := tsir.Sign(p, key)
	if err != nil {
		return nil, paths, err
	}
	b, err := tsir.Open(bytes.NewReader(raw))
	return b, paths, err
}
