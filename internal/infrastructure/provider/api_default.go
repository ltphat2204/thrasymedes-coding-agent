package provider

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/sys/unix"
	"thrasymedes/internal/domain/modelroute"
	"thrasymedes/internal/domain/textsafe"
)

var (
	ErrConfigConflict = errors.New("user configuration changed; press Esc and reselect the route to reload it")
	errSaveConfig     = errors.New("could not save default; check permissions and available space for ~/.config/thras/config.yaml")
	errSyncConfig     = errors.New("default was published but durability could not be confirmed; inspect the user configuration before reselecting")
	errPreserveConfig = errors.New("cannot safely preserve this user configuration; inspect the mappings, anchors and aliases before reselecting")
)

type configPublication struct {
	write   func(*os.File, []byte) (int, error)
	syncDir func(int) error
	replace func(int, string, bool) error
}

func productionConfigPublication() configPublication {
	return configPublication{
		write: (*os.File).Write, syncDir: unix.Fsync,
		replace: func(dir int, name string, missing bool) error {
			if missing {
				return publishMissingConfig(dir, name)
			}
			return unix.Renameat(dir, name, dir, configName)
		},
	}
}

// ReadAPIDefault returns a compare-and-save action bound to the exact trusted
// document and ancestor identities observed at review. It creates nothing.
func ReadAPIDefault(workspace string) (func(context.Context, modelroute.APIDefault) error, error) {
	return productionConfigPublication().readAPIDefault(workspace)
}

func (p configPublication) readAPIDefault(workspace string) (func(context.Context, modelroute.APIDefault) error, error) {
	return readConfigBinding(p, workspace, "openai_default", func(route modelroute.APIDefault) error {
		if !route.Valid() || !validAPICredential(os.Getenv("OPENAI_API_KEY"), route.Model) {
			return errors.New("OpenAI setup requires a valid model ID and OPENAI_API_KEY; remote access has not been checked")
		}
		return nil
	})
}

func readConfigBinding[T any](p configPublication, workspace, field string, validate func(T) error) (func(context.Context, T) error, error) {
	if workspace == "" {
		var err error
		workspace, err = os.Getwd()
		if err != nil {
			return nil, errUntrustedConfig
		}
	}
	expected, err := readConfigTree(workspace)
	if err != nil {
		return nil, err
	}
	defer expected.close()
	if _, err := decodeCustomConfig(expected.data); err != nil {
		return nil, err
	}
	return func(ctx context.Context, route T) error {
		if err := validate(route); err != nil {
			return err
		}
		data, err := defaultDocument(expected.data, field, route)
		if err != nil {
			return err
		}
		return p.saveConfig(ctx, workspace, expected, data)
	}, nil
}

func validAPICredential(key, model string) bool {
	key = strings.TrimSpace(key)
	return key != "" && !textsafe.ContainsSecret(model, key)
}

func defaultDocument(original []byte, field string, route any) ([]byte, error) {
	if original == nil {
		original = []byte("schema: thras.config/v1\n")
	}
	var doc yaml.Node
	if yaml.Unmarshal(original, &doc) != nil || len(doc.Content) != 1 {
		return nil, errPreserveConfig
	}
	// Refuse ambiguous mappings anywhere, including settings not understood by
	// this version. Keep the original nodes for all unrelated settings.
	var validated map[string]any
	if doc.Decode(&validated) != nil {
		return nil, errPreserveConfig
	}
	root := doc.Content[0]
	index, ok := configField(root, "model")
	if !ok {
		return nil, errPreserveConfig
	}
	if index < 0 {
		root.Content = append(root.Content, scalarKey("model"), &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
		index = len(root.Content) - 2
	}
	model := root.Content[index+1]
	for _, key := range []string{"default_route", "openai_default", "chatgpt_default", "custom_default"} {
		i, ok := configField(model, key)
		if !ok {
			return nil, errPreserveConfig
		}
		if i >= 0 {
			if hasConfigReference(model.Content[i+1]) || hasConfigReference(model.Content[i]) {
				return nil, errPreserveConfig
			}
			model.Content = append(model.Content[:i], model.Content[i+2:]...)
		}
	}
	var value yaml.Node
	if value.Encode(route) != nil {
		return nil, errPreserveConfig
	}
	model.Content = append(model.Content, scalarKey(field), &value)
	data, err := yaml.Marshal(&doc)
	if err != nil || len(data) > maxConfigBytes {
		return nil, errPreserveConfig
	}
	return data, nil
}

func scalarKey(key string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
}

func configField(n *yaml.Node, key string) (int, bool) {
	if n.Kind != yaml.MappingNode || n.Tag != "!!map" || n.Anchor != "" {
		return -1, false
	}
	index := -1
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
			return -1, false
		}
		if k.Value == key {
			index = i
		}
	}
	return index, true
}

func hasConfigReference(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return true
	}
	for _, child := range n.Content {
		if hasConfigReference(child) {
			return true
		}
	}
	return false
}

func configLocationMatches(expected, actual *configTree) bool {
	return expected.path == actual.path && sameConfigDirs(expected.parents, actual.parents) && sameConfigDirs(expected.ids, actual.ids)
}

func configMatches(expected, actual *configTree) bool {
	if !configLocationMatches(expected, actual) {
		return false
	}
	if expected.file == nil || actual.file == nil {
		return expected.file == nil && actual.file == nil
	}
	return sameConfigStat(expected.fileStat, actual.fileStat) && bytes.Equal(expected.data, actual.data)
}

func sameConfigDirs(expected, actual []os.FileInfo) bool {
	if len(expected) != len(actual) {
		return false
	}
	for i, info := range expected {
		if !os.SameFile(info, actual[i]) || info.Mode() != actual[i].Mode() {
			return false
		}
	}
	return true
}

func (p configPublication) saveConfig(ctx context.Context, workspace string, expected *configTree, data []byte) error {
	locked, err := readConfigTree(workspace)
	if err != nil {
		return err
	}
	defer locked.close()
	if !configMatches(expected, locked) {
		return ErrConfigConflict
	}
	// A directory lock has stable identity even when config.yaml and both
	// child directories do not exist. All saves in this adapter take it.
	fd := int(locked.dirs[0].Fd())
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			return errSaveConfig
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	defer unix.Flock(fd, unix.LOCK_UN)
	current, err := readConfigTree(workspace)
	if err != nil {
		return err
	}
	defer current.close()
	if !configMatches(expected, current) {
		return ErrConfigConflict
	}
	for _, name := range configDirectories[len(current.ids)-1:] {
		if err := ctx.Err(); err != nil {
			return err
		}
		parent := current.dirFD()
		if err := unix.Mkdirat(parent, name, 0700); errors.Is(err, unix.EEXIST) {
			return ErrConfigConflict
		} else if err != nil {
			return errSaveConfig
		}
		child, err := unix.Openat(parent, name, configDirFlags, 0)
		if err != nil || current.addDir(child) != nil || p.syncDir(parent) != nil {
			return errSaveConfig
		}
	}
	return p.publishConfig(ctx, workspace, current, data)
}

func (p configPublication) publishConfig(ctx context.Context, workspace string, current *configTree, data []byte) error {
	dir := current.dirFD()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return errSaveConfig
	}
	name := ".config-tmp-" + hex.EncodeToString(nonce[:])
	fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return errSaveConfig
	}
	defer unix.Unlinkat(dir, name, 0)
	f := os.NewFile(uintptr(fd), name)
	// Check directory sync support before the commit point as well.
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return errSaveConfig
	}
	written, writeErr := p.write(f, data)
	syncErr := f.Sync()
	staged, statErr := f.Stat()
	closeErr := f.Close()
	if writeErr != nil || written != len(data) || syncErr != nil || statErr != nil || closeErr != nil || p.syncDir(dir) != nil {
		return errSaveConfig
	}
	latest, err := readConfigTree(workspace)
	if err != nil {
		return err
	}
	defer latest.close()
	if !configMatches(current, latest) {
		return ErrConfigConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Ticket 02 shortcut: the home lock serializes cooperating Thras saves.
	// Existing-file replacement is atomic, but not compare-and-swap: a
	// writer ignoring the lock can edit between the final check and rename.
	// Missing-file publication still uses an atomic no-replace rename.
	err = p.replace(dir, name, current.file == nil)
	if errors.Is(err, unix.EEXIST) {
		return ErrConfigConflict
	}
	if err != nil {
		return errSaveConfig
	}
	if p.syncDir(dir) != nil {
		return errSyncConfig
	}
	published, err := readConfigTree(workspace)
	if err != nil {
		return err
	}
	defer published.close()
	if published.file == nil || !os.SameFile(staged, published.file) || !bytes.Equal(data, published.data) || !configLocationMatches(current, published) {
		return ErrConfigConflict
	}
	return nil
}
