package mahjong

import (
	"fmt"
	"sort"
)

// Yakuman IDs (matching YakuList in mahjong/yaku.py).
const (
	YakumanSukantsu        = 1
	YakumanSuanko          = 2
	YakumanChinroto        = 3
	YakumanDaisangen       = 4
	YakumanDaisushi        = 5
	YakumanSyosushi        = 6
	YakumanTsuiso          = 7
	YakumanRyuiso          = 8
	YakumanChurenpoto      = 9
	YakumanKokushimuso     = 10
	YakumanSuankotanki     = 11
	YakumanKokushiJusanmen = 12
	YakumanChurenChumen    = 13
	YakumanTenhou          = 14
	YakumanChihou          = 15
)

// Standard Yaku bitmask constants (uint64 because bits go up to 43).
const (
	YakuTsumo        uint64 = 1 << 4
	YakuPinfu        uint64 = 1 << 5
	YakuHonroto      uint64 = 1 << 6
	YakuChinitsu     uint64 = 1 << 7
	YakuHonitsu      uint64 = 1 << 8
	YakuJunchanta    uint64 = 1 << 9
	YakuHonchanta    uint64 = 1 << 10
	YakuSananko      uint64 = 1 << 11
	YakuSankantsu    uint64 = 1 << 12
	YakuSansyokudoko uint64 = 1 << 13
	YakuSansyokudojun uint64 = 1 << 14
	YakuIkkitsukan   uint64 = 1 << 15
	YakuToitoi       uint64 = 1 << 16
	YakuRyanpeko     uint64 = 1 << 17
	YakuIpeko        uint64 = 1 << 18
	YakuChitoitsu    uint64 = 1 << 19
	YakuTanyao       uint64 = 1 << 20
	YakuSyosangen    uint64 = 1 << 21

	YakuSangenhaiShift = 22
	YakuSangenhaiMask  uint64 = (1 << 22) | (1 << 23)
	YakuBakazehai      uint64 = 1 << 24
	YakuMenfonhai      uint64 = 1 << 25
	YakuDoraShift      = 26
	YakuDoraMask       uint64 = 0x1F << 26
	YakuUraDoraShift   = 31
	YakuUraDoraMask    uint64 = 0x1F << 31
	YakuAkaDoraShift   = 36
	YakuAkaDoraMask    uint64 = 0x3 << 36

	YakuRiichi       uint64 = 1 << 38
	YakuDoubleRiichi uint64 = 1 << 39
	YakuRobKan       uint64 = 1 << 40
	YakuRinshan      uint64 = 1 << 41
	YakuHaitei       uint64 = 1 << 42
	YakuIppatsu      uint64 = 1 << 43
)

// FuroEntry represents one open or concealed meld on a player's hand.
type FuroEntry struct {
	Type    int   // 0=chi, 1=pon, 2=ankan, 3=minkan/kakan
	Pattern int   // base tile type (0-33)
	Nth     int   // disambiguator for chi (len of furo at call time)
	Tiles   []int // tile IDs (0-135)
}

// YakuInput holds all state needed to evaluate a winning hand.
type YakuInput struct {
	HandTiles []int
	Furo      []FuroEntry
	AgariHai  int // tile ID (0-135)
	Dora      []int
	UraDora   []int
	Bahai     int  // round wind (27-30)
	Menfon    int  // seat wind (27-30)
	Tsumo     bool
	Riichi    int  // 0=none, 1=riichi, 2=double riichi
	Ippatsu   int  // 0 or 1
	Tokusyu   int  // 0=none, 1=rinshan, 2=chankan, 3=haitei/houtei
	HasAka    bool
}

// YakuScore holds the evaluated han, fu, base score, and yaku details.
type YakuScore struct {
	Valid    bool
	Han      int
	Fu       int
	Score    int // base points (e.g. 2000 for mangan, 8000*N for yakuman)
	IsYakuman bool
	Yakuman  []int
	RetMask  uint64
	Names    []string
}

// EvaluateYaku computes han, fu, base score, and yaku names for a hand.
func EvaluateYaku(in YakuInput) YakuScore {
	sorted := make([]int, len(in.HandTiles))
	copy(sorted, in.HandTiles)
	sort.Ints(sorted)

	var counter [34]int
	for _, id := range sorted {
		counter[id/4]++
	}

	agari := IsAgari(counter)
	if !agari.IsWin {
		return YakuScore{}
	}

	agariHai := in.AgariHai / 4

	var pon, chi, ankan, minkan []int
	for _, f := range in.Furo {
		switch f.Type {
		case 0:
			chi = append(chi, f.Pattern)
		case 1:
			pon = append(pon, f.Pattern)
		case 2:
			ankan = append(ankan, f.Pattern)
		case 3:
			minkan = append(minkan, f.Pattern)
		}
	}
	kui := 0
	if len(pon)+len(chi)+len(minkan) > 0 {
		kui = 1
	}

	// Kokushi Musou
	if agari.Kokushi {
		if counter[agariHai] == 2 {
			ym := []int{YakumanKokushiJusanmen}
			return YakuScore{
				Valid: true, Han: 2, Fu: 0, Score: 16000,
				IsYakuman: true, Yakuman: ym,
				Names: ParseYakumanNames(ym),
			}
		}
		ym := []int{YakumanKokushimuso}
		return YakuScore{
			Valid: true, Han: 1, Fu: 0, Score: 8000,
			IsYakuman: true, Yakuman: ym,
			Names: ParseYakumanNames(ym),
		}
	}

	// Count dora, ura dora, aka dora
	var totalCounter [34]int
	akaCount := 0
	for _, id := range sorted {
		totalCounter[id/4]++
		if in.HasAka && IsAka(id) {
			akaCount++
		}
	}
	for _, f := range in.Furo {
		for _, id := range f.Tiles {
			totalCounter[id/4]++
			if in.HasAka && IsAka(id) {
				akaCount++
			}
		}
	}
	doraCount := 0
	for _, d := range in.Dora {
		doraCount += totalCounter[d]
	}
	uraDoraCount := 0
	if in.Riichi > 0 {
		for _, d := range in.UraDora {
			uraDoraCount += totalCounter[d]
		}
	}

	// Ordered distinct tile types in hand
	var tilesPos []int
	for t := 0; t < 34; t++ {
		if counter[t] > 0 {
			tilesPos = append(tilesPos, t)
		}
	}

	xs := agari.Values
	hanList := make([]int, len(xs))
	fuList := make([]int, len(xs))
	retList := make([]uint64, len(xs))

	numAnkan := len(ankan)
	numMinkan := len(minkan)
	numChi := len(chi)

	futei := 20
	if in.Tsumo {
		futei += 2
	} else if kui == 0 {
		futei += 10
	}

	for k, x := range xs {
		han := 0
		var ret uint64
		fu := futei
		numPon := len(pon)
		info := ParseAgariInfo(x)
		numAnko := info.NumKotsu
		numShuntsu := info.NumShuntsu
		numKotsu := numAnko + numPon + numAnkan + numMinkan

		var yakuman []int
		hanYakuman := 0

		mentsu := make([]int, 0, 5)
		mentsu = append(mentsu, tilesPos[info.Atama])
		for i := 0; i < numAnko; i++ {
			mentsu = append(mentsu, tilesPos[info.M[i]])
		}
		mentsu = append(mentsu, pon...)
		mentsu = append(mentsu, ankan...)
		mentsu = append(mentsu, minkan...)
		for i := 0; i < numShuntsu; i++ {
			mentsu = append(mentsu, tilesPos[info.M[numAnko+i]])
		}
		mentsu = append(mentsu, chi...)

		machi := 0
		ronPos := 0
		if mentsu[0] == agariHai {
			machi |= 0x10 // tanki
		}
		for m := 0; m < numAnko; m++ {
			if mentsu[m+1] == agariHai {
				machi |= 0x2 // shanpon
				ronPos = m + 1
				break
			}
		}
		for m := 0; m < numShuntsu; m++ {
			shuntsuPtn := mentsu[4-m]
			if shuntsuPtn == agariHai {
				if agariHai%9 != 6 {
					machi |= 0x1 // ryanmen
				} else {
					machi |= 0x8 // penchan
				}
			} else if shuntsuPtn+2 == agariHai {
				if agariHai%9 != 2 {
					machi |= 0x1
				} else {
					machi |= 0x8
				}
			} else if shuntsuPtn+1 == agariHai {
				machi |= 0x4 // kanchan
			}
		}
		if machi >= 4 {
			fu += 2
		}
		if !in.Tsumo && machi == 2 {
			mentsu[ronPos], mentsu[numAnko] = mentsu[numAnko], mentsu[ronPos]
			numAnko--
			numPon++
		}

		roto := 0
		ji := 0
		sangen := 0
		for i := 0; i <= numKotsu; i++ {
			ptn := mentsu[i]
			if ptn >= 27 {
				ji++
				if i > 0 && ptn >= 31 && ptn <= 33 {
					sangen++
				}
			} else if ptn%9 == 0 || ptn%9 == 8 {
				roto++
			}
		}

		if mentsu[0] >= 31 {
			fu += 2
		} else if mentsu[0] == in.Bahai {
			fu += 2
		}
		if mentsu[0] == in.Menfon {
			fu += 2
		}

		for i := 0; i < numAnko; i++ {
			ptn := mentsu[i+1]
			if ptn >= 27 || ptn%9 == 0 || ptn%9 == 8 {
				fu += 8
			} else {
				fu += 4
			}
		}
		for i := numAnko; i < numAnko+numPon; i++ {
			ptn := mentsu[i+1]
			if ptn >= 27 || ptn%9 == 0 || ptn%9 == 8 {
				fu += 4
			} else {
				fu += 2
			}
		}
		for i := numAnko + numPon; i < numAnko+numPon+numAnkan; i++ {
			ptn := mentsu[i+1]
			if ptn >= 27 || ptn%9 == 0 || ptn%9 == 8 {
				fu += 32
			} else {
				fu += 16
			}
		}
		for i := numAnko + numPon + numAnkan; i < numKotsu; i++ {
			ptn := mentsu[i+1]
			if ptn >= 27 || ptn%9 == 0 || ptn%9 == 8 {
				fu += 16
			} else {
				fu += 8
			}
		}

		if numKotsu >= 2 {
			if numKotsu == 4 {
				if numAnkan+numMinkan == 4 {
					yakuman = append(yakuman, YakumanSukantsu)
					hanYakuman++
				}
				if numAnko+numAnkan == 4 {
					if machi&0x10 != 0 {
						yakuman = append(yakuman, YakumanSuankotanki)
						hanYakuman += 2
					} else {
						yakuman = append(yakuman, YakumanSuanko)
						hanYakuman++
					}
				}
				if ji == 5 {
					yakuman = append(yakuman, YakumanTsuiso)
					hanYakuman++
				} else if roto == 5 {
					yakuman = append(yakuman, YakumanChinroto)
					hanYakuman++
				}
				ret |= YakuToitoi
				han += 2
				if roto+ji == 5 {
					ret |= YakuHonroto
					han += 2
				}
			}
			if numKotsu >= 3 {
				if ji >= 4 {
					fonhai := 0
					for i := 0; i < numKotsu; i++ {
						if mentsu[i+1] >= 27 && mentsu[i+1] <= 30 {
							fonhai++
						}
					}
					if fonhai == 4 {
						yakuman = append(yakuman, YakumanDaisushi)
						hanYakuman += 2
					} else if fonhai == 3 && mentsu[0] >= 27 && mentsu[0] <= 30 {
						yakuman = append(yakuman, YakumanSyosushi)
						hanYakuman++
					}
				}
				if numAnko+numAnkan == 3 {
					ret |= YakuSananko
					han += 2
				}
				if numAnkan+numMinkan == 3 {
					ret |= YakuSankantsu
					han += 2
				}
				var pre []int
				numDoko := 0
				for i := 0; i < numKotsu; i++ {
					ptn := mentsu[i+1]
					if ptn < 27 {
						for _, c := range pre {
							if c == ptn%9 {
								numDoko++
							}
						}
						pre = append(pre, ptn%9)
					}
				}
				if numDoko >= 3 {
					ret |= YakuSansyokudoko
					han += 2
				}
			}
			if sangen == 3 {
				yakuman = append(yakuman, YakumanDaisangen)
				hanYakuman++
			} else if sangen == 2 && mentsu[0] >= 31 && mentsu[0] <= 33 {
				ret |= YakuSyosangen
				han += 2
			}
		}

		if numShuntsu+numChi >= 2 {
			if numShuntsu == 4 {
				if mentsu[0] < 31 && mentsu[0] != in.Bahai && mentsu[0] != in.Menfon && (machi&0x1) != 0 {
					ret |= YakuPinfu
					han++
					if in.Tsumo {
						fu = 20
					} else {
						fu = 30
					}
				}
				if info.Ryanpeikou {
					ret |= YakuRyanpeko
					han += 3
				}
			} else if numShuntsu+numChi == 4 {
				if fu == 20 {
					fu = 30
				}
			}
			if numShuntsu+numChi >= 3 {
				if info.Ikki {
					ret |= YakuIkkitsukan
					han += 2 - kui
				} else {
					ikki := 0
					for i := 0; i < numShuntsu+numChi; i++ {
						ptn := mentsu[4-i]
						if ptn%3 == 0 {
							ikki |= 1 << uint(ptn/3)
						}
					}
					if ikki&0x7 == 7 || ikki&0x38 == 0x38 || ikki&0x1c0 == 0x1c0 {
						ret |= YakuIkkitsukan
						han += 2 - kui
					} else {
						var pre []int
						numDojun := 0
						for i := 0; i < numShuntsu+numChi; i++ {
							ptn := mentsu[4-i]
							if ptn < 27 {
								for _, c := range pre {
									if c%9 == ptn%9 && c != ptn {
										numDojun++
									}
								}
								pre = append(pre, ptn)
							}
						}
						if numDojun >= 3 {
							ret |= YakuSansyokudojun
							han += 2 - kui
						}
					}
				}
			}
			if info.Cyuren {
				if counter[agariHai] == 4 || counter[agariHai] == 2 {
					yakuman = append(yakuman, YakumanChurenChumen)
					hanYakuman += 2
				} else {
					yakuman = append(yakuman, YakumanChurenpoto)
					hanYakuman++
				}
			}
			if info.Ippeikou {
				ret |= YakuIpeko
				han++
			}
		}

		man, pin, sou := 0, 0, 0
		if !info.Chitoi {
			for i := 0; i < numShuntsu+numChi; i++ {
				if mentsu[4-i]%9 == 0 || mentsu[4-i]%9 == 6 {
					roto++
				}
			}
			for _, ptn := range mentsu {
				switch {
				case ptn >= 0 && ptn <= 8:
					man++
				case ptn >= 9 && ptn <= 17:
					pin++
				case ptn >= 18 && ptn <= 26:
					sou++
				}
			}
			if roto == 5 {
				ret |= YakuJunchanta
				han += 3 - kui
			} else if roto+ji == 5 && numShuntsu+numChi > 0 {
				ret |= YakuHonchanta
				han += 2 - kui
			} else {
				g := true
				for _, m := range mentsu {
					if m != 32 && m != 19 && m != 20 && m != 21 && m != 23 && m != 25 {
						g = false
						break
					}
				}
				if g {
					for i := 0; i < numShuntsu+numChi; i++ {
						if mentsu[4-i] != 19 {
							g = false
							break
						}
					}
					if g {
						yakuman = append(yakuman, YakumanRyuiso)
						hanYakuman++
					}
				}
			}
			ret |= uint64(sangen) << YakuSangenhaiShift
			han += sangen
			for i := 0; i < numKotsu; i++ {
				if mentsu[i+1] == in.Bahai {
					ret |= YakuBakazehai
					han++
				}
				if mentsu[i+1] == in.Menfon {
					ret |= YakuMenfonhai
					han++
				}
			}
		} else {
			fu = 25
			ret |= YakuChitoitsu
			han += 2
			roto = counter[0] + counter[8] + counter[9] + counter[17] + counter[18] + counter[26]
			ji = 0
			for t := 27; t < 34; t++ {
				ji += counter[t]
			}
			for t := 0; t < 9; t++ {
				man += counter[t]
			}
			for t := 9; t < 18; t++ {
				pin += counter[t]
			}
			for t := 18; t < 27; t++ {
				sou += counter[t]
			}
			if ji == 14 {
				yakuman = append(yakuman, YakumanTsuiso)
				hanYakuman++
			} else if roto+ji == 14 {
				ret |= YakuHonroto
				han += 2
			}
		}

		if roto+ji == 0 {
			ret |= YakuTanyao
			han++
		}
		emptySuits := 0
		if man == 0 {
			emptySuits++
		}
		if pin == 0 {
			emptySuits++
		}
		if sou == 0 {
			emptySuits++
		}
		if emptySuits == 2 {
			if ji == 0 {
				ret |= YakuChinitsu
				han += 6 - kui
			} else {
				ret |= YakuHonitsu
				han += 3 - kui
			}
		}

		if fu != 25 {
			fu = ((fu + 9) / 10) * 10
		}
		if hanYakuman > 0 {
			return YakuScore{
				Valid: true, Han: hanYakuman, Fu: fu, Score: 8000 * hanYakuman,
				IsYakuman: true, Yakuman: yakuman,
				Names: ParseYakumanNames(yakuman),
			}
		}
		hanList[k] = han
		fuList[k] = fu
		retList[k] = ret
	}

	// Situational yaku + dora
	for k := range xs {
		if in.Tsumo && kui == 0 {
			retList[k] |= YakuTsumo
			hanList[k]++
		}
		if in.Riichi == 1 {
			retList[k] |= YakuRiichi
			hanList[k]++
			if in.Ippatsu != 0 {
				retList[k] |= YakuIppatsu
				hanList[k]++
			}
		} else if in.Riichi == 2 {
			retList[k] |= YakuDoubleRiichi
			hanList[k] += 2
			if in.Ippatsu != 0 {
				retList[k] |= YakuIppatsu
				hanList[k]++
			}
		}
		if in.Tokusyu > 0 {
			switch in.Tokusyu {
			case 1:
				retList[k] |= YakuRinshan
			case 2:
				retList[k] |= YakuRobKan
			case 3:
				retList[k] |= YakuHaitei
			}
			hanList[k]++
		}
		retList[k] |= uint64(doraCount) << YakuDoraShift
		hanList[k] += doraCount
		if in.Riichi > 0 {
			retList[k] |= uint64(uraDoraCount) << YakuUraDoraShift
			hanList[k] += uraDoraCount
		}
		retList[k] |= uint64(akaCount) << YakuAkaDoraShift
		hanList[k] += akaCount
	}

	// Pick best scoring decomposition
	bestIdx := 0
	bestRawScore := int64(-1)
	for k := range xs {
		h := hanList[k]
		var s int64
		if h >= 13 {
			s = 8000
		} else {
			s = int64(fuList[k]) << uint(h+2)
		}
		if s > bestRawScore || (s == bestRawScore && hanList[k] > hanList[bestIdx]) {
			bestRawScore = s
			bestIdx = k
		}
	}

	fu := fuList[bestIdx]
	ret := retList[bestIdx]
	han := hanList[bestIdx]
	if han == doraCount+akaCount+uraDoraCount {
		return YakuScore{}
	}

	var score int
	switch {
	case han < 5:
		score = int(bestRawScore)
		if score >= 2000 {
			score = 2000
		}
	case han == 5:
		score = 2000
	case han >= 6 && han <= 7:
		score = 3000
	case han >= 8 && han <= 10:
		score = 4000
	case han >= 11 && han <= 12:
		score = 6000
	default:
		score = 8000
	}

	return YakuScore{
		Valid:   true,
		Han:     han,
		Fu:      fu,
		Score:   score,
		RetMask: ret,
		Names:   ParseYakuNames(ret, in.Tsumo),
	}
}

// ParseYakumanNames converts yakuman IDs to Chinese display names.
func ParseYakumanNames(ids []int) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		switch id {
		case YakumanTenhou:
			out = append(out, "天和")
		case YakumanChihou:
			out = append(out, "地和")
		case YakumanSukantsu:
			out = append(out, "四杠子")
		case YakumanSuanko:
			out = append(out, "四暗刻")
		case YakumanChinroto:
			out = append(out, "清老头")
		case YakumanDaisangen:
			out = append(out, "大三元")
		case YakumanDaisushi:
			out = append(out, "大四喜")
		case YakumanSyosushi:
			out = append(out, "小四喜")
		case YakumanTsuiso:
			out = append(out, "字一色")
		case YakumanRyuiso:
			out = append(out, "绿一色")
		case YakumanChurenpoto:
			out = append(out, "九莲宝灯")
		case YakumanKokushimuso:
			out = append(out, "国士无双")
		case YakumanSuankotanki:
			out = append(out, "四暗刻单骑")
		case YakumanKokushiJusanmen:
			out = append(out, "国士十三面")
		case YakumanChurenChumen:
			out = append(out, "纯正九莲宝灯")
		}
	}
	return out
}

// ParseYakuNames converts a standard yaku bitmask into Chinese display names.
func ParseYakuNames(ret uint64, tsumo bool) []string {
	var out []string
	riichi := false
	if ret&YakuRiichi != 0 {
		out = append(out, "立直")
		riichi = true
	}
	if ret&YakuDoubleRiichi != 0 {
		out = append(out, "两立直")
		riichi = true
	}
	if ret&YakuIppatsu != 0 {
		out = append(out, "一发")
	}
	if ret&YakuTsumo != 0 {
		out = append(out, "门清自摸")
	}
	if ret&YakuPinfu != 0 {
		out = append(out, "平和")
	}
	if ret&YakuMenfonhai != 0 {
		out = append(out, "门风")
	}
	if ret&YakuBakazehai != 0 {
		out = append(out, "场风")
	}
	if sangen := (ret & YakuSangenhaiMask) >> YakuSangenhaiShift; sangen > 0 {
		out = append(out, fmt.Sprintf("三元牌の役牌: %d", sangen))
	}
	if ret&YakuTanyao != 0 {
		out = append(out, "断幺")
	}
	if ret&YakuIpeko != 0 {
		out = append(out, "一杯口")
	}
	if ret&YakuRobKan != 0 {
		out = append(out, "抢杠")
	} else if ret&YakuRinshan != 0 {
		out = append(out, "岭上开花")
	} else if ret&YakuHaitei != 0 {
		if tsumo {
			out = append(out, "海底摸月")
		} else {
			out = append(out, "河底捞鱼")
		}
	}
	if ret&YakuSansyokudoko != 0 {
		out = append(out, "三色同刻")
	}
	if ret&YakuSankantsu != 0 {
		out = append(out, "三杠子")
	}
	if ret&YakuToitoi != 0 {
		out = append(out, "对对和")
	}
	if ret&YakuSananko != 0 {
		out = append(out, "三暗刻")
	}
	if ret&YakuSyosangen != 0 {
		out = append(out, "小三元")
	}
	if ret&YakuHonroto != 0 {
		out = append(out, "混老头")
	}
	if ret&YakuChitoitsu != 0 {
		out = append(out, "七对子")
	}
	if ret&YakuHonchanta != 0 {
		out = append(out, "混全带幺九")
	}
	if ret&YakuIkkitsukan != 0 {
		out = append(out, "一气通贯")
	} else if ret&YakuSansyokudojun != 0 {
		out = append(out, "三色同顺")
	}
	if ret&YakuRyanpeko != 0 {
		out = append(out, "两杯口")
	}
	if ret&YakuJunchanta != 0 {
		out = append(out, "纯全带幺九")
	}
	if ret&YakuHonitsu != 0 {
		out = append(out, "混一色")
	} else if ret&YakuChinitsu != 0 {
		out = append(out, "清一色")
	}
	if dora := (ret & YakuDoraMask) >> YakuDoraShift; dora > 0 {
		out = append(out, fmt.Sprintf("宝牌: %d", dora))
	}
	if aka := (ret & YakuAkaDoraMask) >> YakuAkaDoraShift; aka > 0 {
		out = append(out, fmt.Sprintf("赤宝牌: %d", aka))
	}
	if riichi {
		ura := (ret & YakuUraDoraMask) >> YakuUraDoraShift
		out = append(out, fmt.Sprintf("里宝牌: %d", ura))
	}
	return out
}
