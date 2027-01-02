package chain

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// On-disk layout in a chain directory (0700, files 0600):
//
//	genesis.json   the signed genesis, indented
//	blocks.jsonl   one block JSON per line, height 1 first
//
// SaveChain rewrites both files via write-temp-then-rename in the
// same directory, so a crash mid-save leaves either the old or the
// new file, never a torn one. It rewrites the whole block file each
// time; at Phase 1 scale (single node, no gossip) that is fine and
// keeps reload trivially auditable. LoadChain replays and fully
// revalidates everything it reads — disk contents are never trusted.
const (
	genesisFile = "genesis.json"
	blocksFile  = "blocks.jsonl"
)

// SaveChain persists the whole chain into dir, creating it 0700.
func SaveChain(dir string, c *Chain) error {
	if c == nil {
		return fmt.Errorf("chain: SaveChain of nil chain")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("chain: creating chain dir: %w", err)
	}
	genesisJSON, err := json.MarshalIndent(c.genesis, "", "  ")
	if err != nil {
		return err
	}
	genesisJSON = append(genesisJSON, '\n')

	var buf bytes.Buffer
	for _, b := range c.blocks {
		line, err := json.Marshal(b.normalized())
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}

	// Blocks first, genesis last: genesis.json appearing is the
	// commit point for a fresh directory. For an existing chain the
	// genesis is unchanged, and a crash between the renames leaves
	// a block file that still validates against it or fails loudly
	// on load — never silently wrong state.
	if err := writeFileAtomic(filepath.Join(dir, blocksFile), buf.Bytes()); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, genesisFile), genesisJSON); err != nil {
		return err
	}
	return nil
}

// LoadChain reads a chain directory and returns the chain only if
// genesis and every block revalidate from scratch.
func LoadChain(dir string) (*Chain, error) {
	genesisData, err := os.ReadFile(filepath.Join(dir, genesisFile))
	if err != nil {
		return nil, fmt.Errorf("chain: reading genesis: %w", err)
	}
	var genesis Genesis
	if err := json.Unmarshal(genesisData, &genesis); err != nil {
		return nil, fmt.Errorf("chain: parsing genesis: %w", err)
	}

	blocksData, err := os.ReadFile(filepath.Join(dir, blocksFile))
	if err != nil {
		return nil, fmt.Errorf("chain: reading blocks: %w", err)
	}
	var blocks []Block
	scanner := bufio.NewScanner(bytes.NewReader(blocksData))
	// Blocks with many txs exceed the default 64K line cap.
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var block Block
		if err := json.Unmarshal(line, &block); err != nil {
			return nil, fmt.Errorf("chain: parsing block at line %d: %w", lineNo, err)
		}
		blocks = append(blocks, block)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("chain: reading blocks: %w", err)
	}
	return ValidateChain(&genesis, blocks)
}

// writeFileAtomic writes data to path 0600 via a temp file in the
// same directory plus rename, fsyncing before the rename.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("chain: creating temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once renamed
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chain: chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("chain: writing %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("chain: syncing %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("chain: closing %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("chain: renaming into %s: %w", path, err)
	}
	return nil
}
