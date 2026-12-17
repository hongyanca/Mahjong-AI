package mahjong

import "strings"

var YakuListNames = strings.Split(
	"門前清自摸和;立直;一發;槍槓;嶺上開花;海底摸月;河底撈魚;平和;斷么九;一盃口;"+
		"自風 東;自風 南;自風 西;自風 北;場風 東;場風 南;場風 西;場風 北;"+
		"役牌 白;役牌 發;役牌 中;兩立直;七對子;混全帶么九;一氣通貫;三色同順;"+
		"三色同刻;三槓子;對對和;三暗刻;小三元;混老頭;二盃口;純全帶么九;混一色;"+
		"清一色;人和;天和;地和;大三元;四暗刻;四暗刻單騎;字一色;綠一色;清老頭;"+
		"九蓮寶燈;純正九蓮寶燈;國士無雙;國士無雙13面;大四喜;小四喜;四槓子;ドラ;裏ドラ;赤ドラ",
	";",
)

// IsAka returns true if tileID is a red five (5m=16, 5p=52, 5s=88).
func IsAka(tileID int) bool {
	return tileID == 16 || tileID == 52 || tileID == 88
}

// GetDora converts a dora indicator tile ID (0-135) to its dora tile type (0-33).
func GetDora(doraIndicatorID int) int {
	d := doraIndicatorID / 4
	switch {
	case d < 27 && d%9 == 8:
		return d - 8
	case d == 30:
		return 27
	case d == 33:
		return 31
	default:
		return d + 1
	}
}

func indexOf(slice []int, val int) int {
	for i, v := range slice {
		if v == val {
			return i
		}
	}
	return -1
}

// EncodeShunzi encodes a chi meld in Tenhou meld format.
func EncodeShunzi(tileIDs []int, kuiTile int) int {
	kuiIndex := indexOf(tileIDs, kuiTile)
	pattern := (tileIDs[0]/4)*3 + kuiIndex
	code := 3 | 0x004
	for i, tileID := range tileIDs {
		code |= (tileID % 4) << (3 + i*2)
	}
	code |= pattern << 10
	return code
}

// EncodeKezi encodes a pon meld in Tenhou meld format.
func EncodeKezi(tileIDs []int, kuiTile, where int) int {
	kuiIndex := indexOf(tileIDs, kuiTile)
	code := (where % 4) | 0x0008
	pattern := tileIDs[0] / 4
	sum := 0
	for _, id := range tileIDs {
		sum += id
	}
	unused := pattern*3 + 6 - sum
	pattern = pattern*3 + kuiIndex
	code |= unused << 5
	code |= pattern << 9
	return code
}

// EncodeKanzi encodes a kan meld in Tenhou meld format.
func EncodeKanzi(tileIDs []int, kuiTile, where int, isAdd bool, ponCode int) int {
	if isAdd {
		return ponCode | (1 << 4)
	}
	code := where % 4
	kuiIndex := 0
	if code != 0 {
		kuiIndex = indexOf(tileIDs, kuiTile)
	}
	pattern := (kuiTile/4)*4 + kuiIndex
	code |= pattern << 8
	return code
}

// MeldInfo is the decoded result of a Tenhou meld bitfield.
type MeldInfo struct {
	FuroType int   // 0=chi, 1=pon, 2=kakan, 3=minkan, 4=ankan
	Tiles    []int // tile IDs
	AddTile  int   // called or added tile ID
	Where    int   // relative player offset (0-3)
}

// ParseMeld decodes a Tenhou meld bitfield.
func ParseMeld(m int) MeldInfo {
	kui := m & 3
	if m&(1<<2) != 0 { // chi
		t := (m & 0xfc00) >> 10
		r := t % 3
		t /= 3
		t = (t/7)*9 + t%7
		t *= 4
		h := []int{
			t + ((m & 0x0018) >> 3),
			t + 4 + ((m & 0x0060) >> 5),
			t + 8 + ((m & 0x0180) >> 7),
		}
		return MeldInfo{FuroType: 0, Tiles: h, AddTile: h[r], Where: kui}
	}
	if m&(1<<3) != 0 { // pon
		unused := (m & 0x0060) >> 5
		t := (m & 0xfe00) >> 9
		r := t % 3
		t /= 3
		t *= 4
		h := []int{t, t, t}
		switch unused {
		case 0:
			h[0] += 1
			h[1] += 2
			h[2] += 3
		case 1:
			h[0] += 0
			h[1] += 2
			h[2] += 3
		case 2:
			h[0] += 0
			h[1] += 1
			h[2] += 3
		case 3:
			h[0] += 0
			h[1] += 1
			h[2] += 2
		}
		return MeldInfo{FuroType: 1, Tiles: h, AddTile: h[r], Where: kui}
	}
	if m&(1<<4) != 0 { // kakan (added kan)
		added := (m & 0x0060) >> 5
		t := (m & 0xfe00) >> 9
		r := t % 3
		t /= 3
		t *= 4
		n := t + added
		h := []int{t, t, t}
		switch added {
		case 0:
			h[0] += 1
			h[1] += 2
			h[2] += 3
		case 1:
			h[0] += 0
			h[1] += 2
			h[2] += 3
		case 2:
			h[0] += 0
			h[1] += 1
			h[2] += 3
		default:
			h[0] += 0
			h[1] += 1
			h[2] += 2
		}
		if r == 1 {
			h = []int{h[1], h[0], h[2]}
		} else if r == 2 {
			h = []int{h[2], h[0], h[1]}
		}
		return MeldInfo{FuroType: 2, Tiles: h, AddTile: n, Where: kui}
	}
	// ankan or daiminkan
	hai0 := (m & 0xff00) >> 8
	r := hai0 % 4
	if kui == 0 {
		hai0 = (hai0 & ^3) + 3
	}
	t := (hai0 / 4) * 4
	h := []int{t, t + 1, t + 2, t + 3}
	if kui != 0 {
		return MeldInfo{FuroType: 3, Tiles: h, AddTile: h[r], Where: kui}
	}
	return MeldInfo{FuroType: 4, Tiles: h, AddTile: h[r], Where: kui}
}
