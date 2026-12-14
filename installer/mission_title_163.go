package main

import (
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

const title163OldHash = "c195336275640f27f5d3ae510199fbbef9ff981039ecc10c6c6305424952dbde"
const title163NewHash = "eaaded5873b78a7426644cb10ecf1ac6c4428c07145979576af0d47db6d31954"

// Exact, hash-bound delta for the verified base-game MAIN key 0x59032357.
// Stock title: One Last Thing... . All other strings and tables stay unchanged.
func applyMissionTitle163(mode string, p Package) (Package, error) {
	path := "common/text/american.gxt"
	if mode == "fusionfix" {
		path = "update/" + path
	}
	old := p.Files[path]
	if digest(old) != title163OldHash || p.Hashes[path] != title163OldHash {
		return p, errors.New("미션명 수정 대상 GXT 해시 불일치")
	}
	const (
		tableCount = 524
		mainKey = 6300
		mainData = 91116
		mainEnd = 599496
		entry = 3700
	)
	keyPos := mainKey + 8 + entry*8
	if len(old) != 3448446 || binary.LittleEndian.Uint32(old[keyPos+4:]) != 0x59032357 {
		return p, errors.New("미션명 수정 대상 GXT 구조 불일치")
	}
	title := utf16.Encode([]rune("One Last Thing..."))
	extra := make([]byte, (len(title)+1)*2)
	for i, v := range title {
		binary.LittleEndian.PutUint16(extra[i*2:], v)
	}
	out := make([]byte, 0, len(old)+len(extra))
	out = append(out, old[:mainEnd]...)
	binary.LittleEndian.PutUint32(out[keyPos:], mainEnd-mainData-8)
	binary.LittleEndian.PutUint32(out[mainData+4:], uint32(mainEnd-mainData-8+len(extra)))
	for i := 1; i < tableCount; i++ {
		pos := 12+i*12+8
		offset := binary.LittleEndian.Uint32(out[pos:])
		binary.LittleEndian.PutUint32(out[pos:], offset+uint32(len(extra)))
	}
	out = append(out, extra...)
	out = append(out, old[mainEnd:]...)
	if digest(out) != title163NewHash {
		return p, errors.New("미션명 수정 결과 해시 불일치")
	}
	p.Files[path] = out
	p.Hashes[path] = title163NewHash
	return p, nil
}
