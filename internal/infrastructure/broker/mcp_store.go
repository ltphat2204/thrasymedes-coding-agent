package broker

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	values "thrasymedes/internal/domain/mcp"
)

var mcpToolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

func validMCPServer(name string) bool { return values.ValidServerName(name) }
func validMCPTool(name string) bool   { return mcpToolName.MatchString(name) }

func OpenMCP(workspace string, secrets ...string) (*MCP, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return nil, errors.New("MCP requires a workspace directory")
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256([]byte(abs))
	return &MCP{workspace: abs, store: filepath.Join(config, "thrasymedes", "mcp", hex.EncodeToString(key[:])), secrets: append([]string(nil), secrets...)}, nil
}

func privateMCPFile(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0077 == 0
}

func (b *MCP) openStore(create bool) (*os.Root, error) {
	if info, err := os.Lstat(b.store); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("MCP grant directories cannot alias another scope")
	}
	// Resolve existing ancestors before creating anything. Neither workspace files
	// nor a link from the user config directory into the workspace may grant access.
	dest := b.store
	for {
		resolved, err := filepath.EvalSymlinks(dest)
		if err == nil {
			suffix, _ := filepath.Rel(dest, b.store)
			final := filepath.Join(resolved, suffix)
			rel, err := filepath.Rel(b.workspace, final)
			if err != nil || filepath.IsLocal(rel) {
				return nil, errors.New("MCP grants must be stored outside the workspace")
			}
			if create {
				if err := os.MkdirAll(final, 0700); err != nil {
					return nil, err
				}
			}
			info, err := os.Lstat(final)
			if err != nil {
				return nil, err
			}
			if !info.IsDir() || !privateMCPFile(info) {
				return nil, errors.New("MCP grant directory is not private")
			}
			root, err := os.OpenRoot(final)
			if err != nil {
				return nil, err
			}
			opened, err := root.Stat(".")
			if err != nil || !os.SameFile(opened, info) {
				_ = root.Close()
				return nil, errors.New("MCP grant directory changed while opening")
			}
			return root, nil
		}
		if !errors.Is(err, os.ErrNotExist) || dest == filepath.Dir(dest) {
			return nil, err
		}
		dest = filepath.Dir(dest)
	}
}

func (b *MCP) List() ([]MCPGrant, error) {
	root, err := b.openStore(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer files.Close()
	entries, err := files.ReadDir(257)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > 256 {
		return nil, errors.New("too many MCP grant files")
	}
	grants := make([]MCPGrant, 0, len(entries))
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !validMCPServer(name) {
			continue
		}
		grant, err := readMCPGrant(root, name)
		if err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, nil
}

func (b *MCP) read(name string) (MCPGrant, error) {
	root, err := b.openStore(false)
	if err != nil {
		return MCPGrant{}, err
	}
	defer root.Close()
	return readMCPGrant(root, name)
}

func readMCPGrant(root *os.Root, name string) (MCPGrant, error) {
	var grant MCPGrant
	if !validMCPServer(name) {
		return grant, errors.New("invalid MCP server name")
	}
	path := name + ".json"
	info, err := root.Lstat(path)
	if err != nil {
		return grant, err
	}
	if !info.Mode().IsRegular() || !privateMCPFile(info) {
		return grant, errors.New("MCP grant file is not private")
	}
	file, err := root.Open(path)
	if err != nil {
		return grant, err
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return grant, errors.New("MCP grant file changed while reading")
	}
	raw, err := io.ReadAll(io.LimitReader(file, mcpMaxStore+1))
	if err != nil {
		return grant, err
	}
	if decodeMCPObject(raw, &grant) != nil || grant.Server != name || grant.Tools == nil {
		return grant, errors.New("invalid MCP grant file")
	}
	return grant, nil
}

// Save persists exactly the inventory approved by the use case.
func (b *MCP) Save(grant MCPGrant) error {
	raw, err := json.Marshal(grant)
	if err != nil || len(raw) > mcpMaxStore {
		return errors.New("MCP grant exceeds storage limits")
	}
	root, err := b.openStore(true)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := os.CreateTemp(root.Name(), ".mcp-grant-")
	if err != nil {
		return err
	}
	temp := filepath.Base(file.Name())
	defer root.Remove(temp)
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return root.Rename(temp, grant.Server+".json")
}

// Revoke removes both the ongoing connection authorization and tool grant.
func (b *MCP) Revoke(name string) error {
	if !validMCPServer(name) {
		return errors.New("invalid MCP server name")
	}
	root, err := b.openStore(false)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(name + ".json")
}

func sameMCPConfig(a, b MCPConfig) bool {
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return bytes.Equal(aa, bb)
}
