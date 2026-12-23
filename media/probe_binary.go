package media

import (
	"encoding/binary"
	"io"
)

func readFullAt(r io.ReaderAt, p []byte, off int64) error {
	if len(p) == 0 {
		return nil
	}
	n, err := r.ReadAt(p, off)
	if err == io.EOF && n == len(p) {
		return nil
	}
	return err
}

func readBE16At(r io.ReaderAt, off int64) (uint16, error) {
	var p [2]byte
	if err := readFullAt(r, p[:], off); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(p[:]), nil
}

func readBE24(p []byte) uint32 {
	return uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
}

func readBE32At(r io.ReaderAt, off int64) (uint32, error) {
	var p [4]byte
	if err := readFullAt(r, p[:], off); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(p[:]), nil
}

func readBE64At(r io.ReaderAt, off int64) (uint64, error) {
	var p [8]byte
	if err := readFullAt(r, p[:], off); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(p[:]), nil
}

func be16(p []byte) uint16 { return binary.BigEndian.Uint16(p) }
func be32(p []byte) uint32 { return binary.BigEndian.Uint32(p) }
func be64(p []byte) uint64 { return binary.BigEndian.Uint64(p) }
func le16(p []byte) uint16 { return binary.LittleEndian.Uint16(p) }
func le32(p []byte) uint32 { return binary.LittleEndian.Uint32(p) }
func le64(p []byte) uint64 { return binary.LittleEndian.Uint64(p) }

func syncSafe32(p []byte) uint32 {
	return uint32(p[0]&0x7f)<<21 |
		uint32(p[1]&0x7f)<<14 |
		uint32(p[2]&0x7f)<<7 |
		uint32(p[3]&0x7f)
}
