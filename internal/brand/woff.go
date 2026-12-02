package brand

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
)

// decodeWOFF1 converts a WOFF 1.0 font container into a standard SFNT
// (TrueType/OpenType) byte slice.
func decodeWOFF1(woff []byte) ([]byte, error) {
	const (
		woffHeaderSize = 44
		woffEntrySize  = 20
		sfntHeaderSize = 12
		sfntEntrySize  = 16
	)
	if len(woff) < woffHeaderSize {
		return nil, errors.New("brand: truncated WOFF header")
	}
	if string(woff[0:4]) != "wOFF" {
		return nil, fmt.Errorf("brand: unexpected WOFF signature %q", string(woff[0:4]))
	}
	be := binary.BigEndian
	flavor := be.Uint32(woff[4:8])
	numTables := int(be.Uint16(woff[12:14]))
	if numTables == 0 {
		return nil, errors.New("brand: WOFF has no tables")
	}
	dirEnd := woffHeaderSize + numTables*woffEntrySize
	if len(woff) < dirEnd {
		return nil, errors.New("brand: truncated WOFF table directory")
	}

	type tableRec struct {
		tag      [4]byte
		checksum uint32
		data     []byte
		origLen  uint32
	}
	tables := make([]tableRec, 0, numTables)
	for i := range numTables {
		off := woffHeaderSize + i*woffEntrySize
		var tag [4]byte
		copy(tag[:], woff[off:off+4])
		dataOff := be.Uint32(woff[off+4 : off+8])
		compLen := be.Uint32(woff[off+8 : off+12])
		origLen := be.Uint32(woff[off+12 : off+16])
		checksum := be.Uint32(woff[off+16 : off+20])
		if uint64(dataOff)+uint64(compLen) > uint64(len(woff)) {
			return nil, fmt.Errorf("brand: WOFF table %q out of bounds", string(tag[:]))
		}
		if compLen > origLen {
			return nil, fmt.Errorf("brand: WOFF table %q compressed length exceeds original", string(tag[:]))
		}
		raw := woff[dataOff : dataOff+compLen]
		var data []byte
		if compLen < origLen {
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				return nil, fmt.Errorf("brand: WOFF table %q zlib init: %w", string(tag[:]), err)
			}
			data, err = io.ReadAll(zr)
			closeErr := zr.Close()
			if err != nil {
				return nil, fmt.Errorf("brand: WOFF table %q zlib read: %w", string(tag[:]), err)
			}
			if closeErr != nil {
				return nil, fmt.Errorf("brand: WOFF table %q zlib close: %w", string(tag[:]), closeErr)
			}
			if uint32(len(data)) != origLen {
				return nil, fmt.Errorf("brand: WOFF table %q length mismatch: got %d want %d", string(tag[:]), len(data), origLen)
			}
		} else {
			data = raw
		}
		tables = append(tables, tableRec{
			tag:      tag,
			checksum: checksum,
			data:     data,
			origLen:  origLen,
		})
	}
	slices.SortFunc(tables, func(a, b tableRec) int {
		return bytes.Compare(a.tag[:], b.tag[:])
	})

	// Compute SFNT binary search header parameters.
	maxPow2 := 1
	entrySelector := 0
	for maxPow2*2 <= numTables {
		maxPow2 *= 2
		entrySelector++
	}
	searchRange := uint16(maxPow2 * 16)
	rangeShift := uint16(numTables*16) - searchRange

	totalSize := sfntHeaderSize + numTables*sfntEntrySize
	for _, t := range tables {
		totalSize += int((t.origLen + 3) &^ 3)
	}
	out := make([]byte, totalSize)
	be.PutUint32(out[0:4], flavor)
	be.PutUint16(out[4:6], uint16(numTables))
	be.PutUint16(out[6:8], searchRange)
	be.PutUint16(out[8:10], uint16(entrySelector))
	be.PutUint16(out[10:12], rangeShift)

	dataOffset := uint32(sfntHeaderSize + numTables*sfntEntrySize)
	for i, t := range tables {
		recOff := sfntHeaderSize + i*sfntEntrySize
		copy(out[recOff:recOff+4], t.tag[:])
		be.PutUint32(out[recOff+4:recOff+8], t.checksum)
		be.PutUint32(out[recOff+8:recOff+12], dataOffset)
		be.PutUint32(out[recOff+12:recOff+16], t.origLen)
		copy(out[dataOffset:dataOffset+t.origLen], t.data)
		dataOffset += (t.origLen + 3) &^ 3
	}
	return out, nil
}
