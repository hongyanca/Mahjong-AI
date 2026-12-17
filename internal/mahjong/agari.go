package mahjong

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"io"
	"sync"
)

//go:embed data/agari_table.bin.gz
var agariTableGZ []byte

//go:embed data/machi_table.bin.gz
var machiTableGZ []byte

var (
	tablesOnce    sync.Once
	agariNormal   map[uint64][]uint32
	agariKokushi  map[uint64]struct{}
	machiNormal   map[uint64]struct{}
	machiKokushi  map[uint64]struct{}
	kokushiTiles  = [13]int{0, 8, 9, 17, 18, 26, 27, 28, 29, 30, 31, 32, 33}
)

func initTables() {
	tablesOnce.Do(func() {
		loadAgariTable()
		loadMachiTable()
	})
}

func loadAgariTable() {
	gr, err := gzip.NewReader(bytes.NewReader(agariTableGZ))
	if err != nil {
		panic("mahjong: failed to open agari_table.bin.gz: " + err.Error())
	}
	defer gr.Close()

	data, err := io.ReadAll(gr)
	if err != nil {
		panic("mahjong: failed to read agari_table.bin.gz: " + err.Error())
	}

	off := 0
	count0 := binary.LittleEndian.Uint32(data[off : off+4])
	off += 4
	agariNormal = make(map[uint64][]uint32, count0)
	for i := uint32(0); i < count0; i++ {
		key := binary.LittleEndian.Uint64(data[off : off+8])
		off += 8
		n := int(data[off])
		off++
		vals := make([]uint32, n)
		for j := 0; j < n; j++ {
			vals[j] = binary.LittleEndian.Uint32(data[off : off+4])
			off += 4
		}
		agariNormal[key] = vals
	}

	count1 := binary.LittleEndian.Uint32(data[off : off+4])
	off += 4
	agariKokushi = make(map[uint64]struct{}, count1)
	for i := uint32(0); i < count1; i++ {
		key := binary.LittleEndian.Uint64(data[off : off+8])
		off += 8
		agariKokushi[key] = struct{}{}
	}
}

func loadMachiTable() {
	gr, err := gzip.NewReader(bytes.NewReader(machiTableGZ))
	if err != nil {
		panic("mahjong: failed to open machi_table.bin.gz: " + err.Error())
	}
	defer gr.Close()

	data, err := io.ReadAll(gr)
	if err != nil {
		panic("mahjong: failed to read machi_table.bin.gz: " + err.Error())
	}

	off := 0
	count0 := binary.LittleEndian.Uint32(data[off : off+4])
	off += 4
	machiNormal = make(map[uint64]struct{}, count0)
	for i := uint32(0); i < count0; i++ {
		key := binary.LittleEndian.Uint64(data[off : off+8])
		off += 8
		machiNormal[key] = struct{}{}
	}

	count1 := binary.LittleEndian.Uint32(data[off : off+4])
	off += 4
	machiKokushi = make(map[uint64]struct{}, count1)
	for i := uint32(0); i < count1; i++ {
		key := binary.LittleEndian.Uint64(data[off : off+8])
		off += 8
		machiKokushi[key] = struct{}{}
	}
}

// AgariInfo holds unpacked fields from an agari table entry.
type AgariInfo struct {
	NumKotsu   int
	NumShuntsu int
	Atama      int
	M          [4]int
	Chitoi     bool
	Cyuren     bool
	Ikki       bool
	Ryanpeikou bool
	Ippeikou   bool
}

// ParseAgariInfo unpacks the bitfield stored in AGARI_TABLE_2.
func ParseAgariInfo(v uint32) AgariInfo {
	return AgariInfo{
		NumKotsu:   int(v & 0b111),
		NumShuntsu: int((v >> 3) & 0b111),
		Atama:      int((v >> 6) & 0b1111),
		M: [4]int{
			int((v >> 10) & 0b1111),
			int((v >> 14) & 0b1111),
			int((v >> 18) & 0b1111),
			int((v >> 22) & 0b1111),
		},
		Chitoi:     (v & (1 << 26)) != 0,
		Cyuren:     (v & (1 << 27)) != 0,
		Ikki:       (v & (1 << 28)) != 0,
		Ryanpeikou: (v & (1 << 29)) != 0,
		Ippeikou:   (v & (1 << 30)) != 0,
	}
}

// ToPattern converts a 34-tile count array into grouped connected runs, matching Python's to_pattern.
func ToPattern(counts [34]int) [][]int {
	var pattern [][]int
	currentDigit := -100
	currentType := -1
	var cur []int
	for tile := 0; tile < 34; tile++ {
		c := counts[tile]
		if c == 0 {
			continue
		}
		digit, t := tile%9, tile/9
		if t != currentType || digit-2 > currentDigit || t == 3 {
			if len(cur) > 0 {
				pattern = append(pattern, cur)
				cur = nil
			}
		}
		if t == currentType && t != 3 && digit-2 == currentDigit {
			cur = append(cur, 0, c)
		} else {
			cur = append(cur, c)
		}
		currentDigit = digit
		currentType = t
	}
	if len(cur) > 0 {
		pattern = append(pattern, cur)
	}
	return pattern
}

// CalcKey encodes a pattern into a 64-bit lookup key, matching Python's calc_key.
func CalcKey(pattern [][]int) uint64 {
	var ret uint64
	length := -1
	for _, b := range pattern {
		for _, i := range b {
			length++
			switch i {
			case 1:
				ret |= 0b11 << uint(length)
				length += 2
			case 2:
				ret |= 0b1111 << uint(length)
				length += 4
			case 3:
				ret |= 0b111111 << uint(length)
				length += 6
			case 4:
				ret |= 0b11111111 << uint(length)
				length += 8
			}
		}
		ret |= 1 << uint(length)
		length++
	}
	return ret
}

// AgariResult represents the outcome of IsAgari.
type AgariResult struct {
	IsWin   bool
	Kokushi bool
	Values  []uint32
}

// IsAgari checks whether a 34-tile hand count is a winning shape.
func IsAgari(counts [34]int) AgariResult {
	initTables()
	key := CalcKey(ToPattern(counts))
	if vals, ok := agariNormal[key]; ok {
		return AgariResult{IsWin: true, Values: vals}
	}
	if _, ok := agariKokushi[key]; ok {
		sum := 0
		for _, idx := range kokushiTiles {
			sum += counts[idx]
		}
		if sum == 14 {
			return AgariResult{IsWin: true, Kokushi: true}
		}
	}
	return AgariResult{}
}

// CheckMachi returns true if a 13-tile (or 1/4/7/10-tile) hand is tenpai.
func CheckMachi(counts [34]int) bool {
	initTables()
	key := CalcKey(ToPattern(counts))
	if _, ok := machiNormal[key]; ok {
		return true
	}
	if _, ok := machiKokushi[key]; ok {
		sum := 0
		for _, idx := range kokushiTiles {
			sum += counts[idx]
		}
		if sum == 13 {
			return true
		}
	}
	return false
}

// CheckRiichi returns the list of tile types (0-33) whose discard leaves the hand in tenpai.
func CheckRiichi(counts [34]int) []int {
	var hai []int
	for t := 0; t < 34; t++ {
		if counts[t] > 0 {
			counts[t]--
			if CheckMachi(counts) {
				hai = append(hai, t)
			}
			counts[t]++
		}
	}
	return hai
}

// Machi returns the set of waiting tile types (0-33) for a tenpai hand.
func Machi(counts [34]int) []int {
	var res []int
	for i := 0; i < 34; i++ {
		if counts[i] == 4 {
			continue
		}
		counts[i]++
		if IsAgari(counts).IsWin {
			res = append(res, i)
		}
		counts[i]--
	}
	return res
}
