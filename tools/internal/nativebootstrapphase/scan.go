package nativebootstrapphase

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	sysOpenat2 = 437
	maxFiles   = 4096
	maxDepth   = 24
	maxJSON    = 512 << 20
)

type Entry struct {
	Path     string
	Document contract.Document
}

type Tree struct {
	Entries  []Entry
	BySchema map[string][]Entry
}

type openHow struct{ Flags, Mode, Resolve uint64 }

func Scan(rootFD int) (Tree, error) {
	root := os.NewFile(uintptr(rootFD), "sealed-evidence-root")
	if root == nil {
		return Tree{}, errors.New("evidence root descriptor is invalid")
	}
	info, err := root.Stat()
	if err != nil || !info.IsDir() {
		return Tree{}, errors.New("evidence root is not a directory")
	}
	duplicate, err := syscall.Dup(rootFD)
	if err != nil {
		return Tree{}, err
	}
	tree := Tree{BySchema: make(map[string][]Entry)}
	if err := scanDirectory(os.NewFile(uintptr(duplicate), "."), "", 0, &tree); err != nil {
		return Tree{}, err
	}
	sort.Slice(tree.Entries, func(i, j int) bool { return tree.Entries[i].Path < tree.Entries[j].Path })
	for schema := range tree.BySchema {
		sort.Slice(tree.BySchema[schema], func(i, j int) bool { return tree.BySchema[schema][i].Path < tree.BySchema[schema][j].Path })
	}
	return tree, nil
}

func scanDirectory(directory *os.File, prefix string, depth int, tree *Tree) error {
	defer directory.Close()
	if depth > maxDepth {
		return errors.New("evidence tree depth limit exceeded")
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if len(tree.Entries) >= maxFiles {
			return errors.New("evidence JSON file count limit exceeded")
		}
		name := entry.Name()
		if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
			return errors.New("unsafe evidence child name")
		}
		path := name
		if prefix != "" {
			path = prefix + "/" + name
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("evidence symlink rejected: %s", path)
		}
		if entry.IsDir() {
			child, err := openBeneath(int(directory.Fd()), name, syscall.O_RDONLY|syscall.O_DIRECTORY)
			if err != nil {
				return err
			}
			if err := scanDirectory(child, path, depth+1, tree); err != nil {
				return err
			}
			continue
		}
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		file, err := openBeneath(int(directory.Fd()), name, syscall.O_RDONLY)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			file.Close()
			return fmt.Errorf("evidence JSON is not regular: %s", path)
		}
		raw, readErr := io.ReadAll(io.LimitReader(file, maxJSON+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || len(raw) > maxJSON {
			return fmt.Errorf("evidence read failed: %s", path)
		}
		document, err := contract.ValidateAnyDocument(raw, maxJSON)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		item := Entry{Path: path, Document: document}
		tree.Entries = append(tree.Entries, item)
		tree.BySchema[document.Schema] = append(tree.BySchema[document.Schema], item)
	}
	return nil
}

func (tree Tree) Exactly(schema string, count int) ([]Entry, error) {
	entries := tree.BySchema[schema]
	if len(entries) != count {
		return nil, fmt.Errorf("schema %s cardinality %d, expected %d", schema, len(entries), count)
	}
	return entries, nil
}

func openBeneath(directoryFD int, relative string, flags int) (*os.File, error) {
	path := append([]byte(relative), 0)
	how := openHow{Flags: uint64(flags | syscall.O_CLOEXEC | syscall.O_NOFOLLOW), Resolve: 0x08 | 0x04 | 0x02}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(directoryFD), uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, relative), nil
}
