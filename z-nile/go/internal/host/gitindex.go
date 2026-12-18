package host

import (
	"bytes"
	"encoding/binary"
)

// IndexAnswer reports whether indexEntryMode successfully parsed the git index or failed closed.
type IndexAnswer int

const (
	// IndexRead indicates the git index was parsed completely and the returned mode is authoritative.
	IndexRead IndexAnswer = iota
	// IndexCannot indicates the index was missing, unreadable, or used an unsupported version, extension, or unmerged stage.
	IndexCannot
)

const maxGitIndexBytes = 64 << 20

// indexEntryMode reads a v2 or v3 git index file and returns the stage-0 mode for path (0 when absent) with IndexRead,
// or (0, IndexCannot) on any unreadable, truncated, v4, required-extension, or unmerged-stage index.
func indexEntryMode(indexPath, path string, sha256 bool) (mode uint32, answer IndexAnswer) {
	data, ok := readRegularCapped(indexPath, maxGitIndexBytes)
	if !ok {
		return 0, IndexCannot
	}
	hashSize := 20
	if sha256 {
		hashSize = 32
	}
	if len(data) < 12+hashSize {
		return 0, IndexCannot
	}
	if string(data[:4]) != "DIRC" {
		return 0, IndexCannot
	}
	version := binary.BigEndian.Uint32(data[4:8])
	if version != 2 && version != 3 {
		return 0, IndexCannot
	}
	count := binary.BigEndian.Uint32(data[8:12])
	endOfBody := len(data) - hashSize
	fixedSize := 40 + hashSize + 2 // 62 for SHA-1, 74 for SHA-256
	pathBytes := []byte(path)

	pos := 12
	var foundMode uint32
	found := false

	for i := uint32(0); i < count; i++ {
		entryStart := pos
		if entryStart+fixedSize > endOfBody {
			return 0, IndexCannot
		}
		entryMode := binary.BigEndian.Uint32(data[entryStart+24 : entryStart+28])
		flags := binary.BigEndian.Uint16(data[entryStart+40+hashSize : entryStart+fixedSize])
		extended := (flags & 0x4000) != 0
		if extended && version != 3 {
			return 0, IndexCannot
		}
		nameStart := entryStart + fixedSize
		if extended {
			nameStart += 2
			if nameStart > endOfBody {
				return 0, IndexCannot
			}
		}
		nulRel := bytes.IndexByte(data[nameStart:endOfBody], 0)
		if nulRel < 0 {
			return 0, IndexCannot
		}
		flagLen := int(flags & 0x0FFF)
		if flagLen < 0x0FFF {
			if nulRel != flagLen {
				return 0, IndexCannot
			}
		} else if nulRel < 0x0FFF {
			return 0, IndexCannot
		}

		nameBytes := data[nameStart : nameStart+nulRel]
		if bytes.Equal(nameBytes, pathBytes) {
			stage := (flags >> 12) & 3
			if stage != 0 || found {
				return 0, IndexCannot
			}
			foundMode = entryMode
			found = true
		}

		rawLen := (nameStart + nulRel - entryStart) + 1
		paddedLen := (rawLen + 7) &^ 7
		nextPos := entryStart + paddedLen
		if nextPos > endOfBody {
			return 0, IndexCannot
		}
		for p := nameStart + nulRel; p < nextPos; p++ {
			if data[p] != 0 {
				return 0, IndexCannot
			}
		}
		pos = nextPos
	}

	for pos < endOfBody {
		if pos+8 > endOfBody {
			return 0, IndexCannot
		}
		sig0 := data[pos]
		if sig0 < 'A' || sig0 > 'Z' {
			return 0, IndexCannot
		}
		extSize := binary.BigEndian.Uint32(data[pos+4 : pos+8])
		rem := endOfBody - (pos + 8)
		if uint64(extSize) > uint64(rem) {
			return 0, IndexCannot
		}
		pos += 8 + int(extSize)
	}
	if pos != endOfBody {
		return 0, IndexCannot
	}
	return foundMode, IndexRead
}
