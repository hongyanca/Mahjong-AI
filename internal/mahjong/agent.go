package mahjong

import (
	"sort"
)

// KanCandidate represents an available kan call.
type KanCandidate struct {
	Mode    int // 0=ankan, 1=minkan, 2=kakan
	Pattern int // 0-33
	TileID  int // tile ID
}

// Agent represents a single Mahjong player's hand and state.
type Agent struct {
	Score             int
	Tiles             map[int]struct{}
	HandTileCounter   [34]int
	HandTileCounterBk [34]int
	DiscardTiles      []int
	River             []int
	Furo              []FuroEntry
	KuiInfo           [][]int
	DeclareRiichi     int
	RiichiStatus      int // 0=none, 1=riichi, 2=double riichi
	RiichiRound       int
	RiichiTile        int
	IppatsuStatus     int
	Kui               bool
	Machi             map[int]struct{}
	Menfon            int // 27..30
	Nagashimangan     int
	DiscardFuriten    bool
	RiichiFuriten     bool
	RoundFuriten      bool
	IsPlayback        bool
}

// NewAgent initializes a player at the start of a round.
func NewAgent(score int, tiles []int, seat int, isPlayback bool) *Agent {
	a := &Agent{
		Score:         score,
		Tiles:         make(map[int]struct{}, len(tiles)),
		RiichiRound:   100,
		RiichiTile:    -1,
		Machi:         make(map[int]struct{}),
		Menfon:        27 + ((seat%4 + 4) % 4),
		Nagashimangan: 1,
		IsPlayback:    isPlayback,
	}
	for _, t := range tiles {
		a.Tiles[t] = struct{}{}
		a.HandTileCounter[t/4]++
	}
	a.HandTileCounterBk = a.HandTileCounter
	if !isPlayback {
		for _, m := range Machi(a.HandTileCounter) {
			a.Machi[m] = struct{}{}
		}
	}
	return a
}

// Furiten returns true if any furiten condition is active.
func (a *Agent) Furiten() bool {
	return a.DiscardFuriten || a.RiichiFuriten || a.RoundFuriten
}

// SortedTiles returns the player's hand tile IDs sorted ascending.
func (a *Agent) SortedTiles() []int {
	res := make([]int, 0, len(a.Tiles))
	for t := range a.Tiles {
		res = append(res, t)
	}
	sort.Ints(res)
	return res
}

// SortedMachi returns the player's current wait tile types sorted ascending.
func (a *Agent) SortedMachi() []int {
	res := make([]int, 0, len(a.Machi))
	for m := range a.Machi {
		res = append(res, m)
	}
	sort.Ints(res)
	return res
}

// IsAgari returns true if the player's hand is a winning shape.
func (a *Agent) IsAgari() bool {
	return IsAgari(a.HandTileCounter).IsWin
}

// Draw adds a tile to the player's hand.
func (a *Agent) Draw(tileID int) {
	a.Tiles[tileID] = struct{}{}
	a.HandTileCounter[tileID/4]++
}

// Discard removes a tile from the player's hand and updates furiten/machi.
func (a *Agent) Discard(tileID int) {
	tile := tileID / 4
	delete(a.Tiles, tileID)
	a.DiscardTiles = append(a.DiscardTiles, tileID)
	a.River = append(a.River, tileID)
	a.HandTileCounter[tile]--
	if a.IsPlayback {
		return
	}
	a.RoundFuriten = false
	if a.HandTileCounter == a.HandTileCounterBk {
		if _, ok := a.Machi[tile]; ok {
			a.DiscardFuriten = true
		}
		return
	}
	a.HandTileCounterBk = a.HandTileCounter
	if a.RiichiStatus == 0 {
		clear(a.Machi)
		if CheckMachi(a.HandTileCounter) {
			for _, m := range Machi(a.HandTileCounter) {
				a.Machi[m] = struct{}{}
			}
			a.DiscardFuriten = false
			for _, d := range a.DiscardTiles {
				if _, ok := a.Machi[d/4]; ok {
					a.DiscardFuriten = true
					break
				}
			}
		} else {
			a.DiscardFuriten = false
		}
	}
}

// Riichi declares riichi (or double riichi).
func (a *Agent) Riichi(doubleRiichi bool) bool {
	if a.RiichiStatus != 0 {
		return false
	}
	if doubleRiichi {
		a.RiichiStatus = 2
	} else {
		a.RiichiStatus = 1
	}
	a.IppatsuStatus = 1
	a.RiichiRound = len(a.DiscardTiles)
	a.Score -= 10
	clear(a.Machi)
	for _, m := range Machi(a.HandTileCounter) {
		a.Machi[m] = struct{}{}
	}
	return true
}

// CheckPon returns (true, pattern) if the player can pon tileID.
func (a *Agent) CheckPon(tileID int) (bool, int) {
	if a.RiichiStatus != 0 {
		return false, -1
	}
	tile := tileID / 4
	if a.HandTileCounter[tile] >= 2 {
		return true, tile
	}
	return false, -1
}

// CheckChi returns (true, patterns) if the player can chi tileID.
func (a *Agent) CheckChi(tileID int) (bool, []int) {
	if a.RiichiStatus != 0 {
		return false, nil
	}
	tile := tileID / 4
	if tile/9 == 3 {
		return false, nil
	}
	tileCount := len(a.Tiles)
	if a.HandTileCounter[tile] == tileCount-2 {
		return false, nil
	}
	d := tile % 9
	var patterns []int
	switch d {
	case 0:
		if a.HandTileCounter[tile+1] > 0 && a.HandTileCounter[tile+2] > 0 {
			if a.HandTileCounter[tile]+a.HandTileCounter[tile+3] == tileCount-2 {
				return false, nil
			}
			return true, []int{tile}
		}
		return false, nil
	case 8:
		if a.HandTileCounter[tile-1] > 0 && a.HandTileCounter[tile-2] > 0 {
			if a.HandTileCounter[tile]+a.HandTileCounter[tile-3] == tileCount-2 {
				return false, nil
			}
			return true, []int{tile - 2}
		}
		return false, nil
	case 1:
		if a.HandTileCounter[tile-1] > 0 && a.HandTileCounter[tile+1] > 0 {
			patterns = append(patterns, tile-1)
		}
		if a.HandTileCounter[tile+1] > 0 && a.HandTileCounter[tile+2] > 0 {
			if a.HandTileCounter[tile]+a.HandTileCounter[tile+3] != tileCount-2 {
				patterns = append(patterns, tile)
			}
		}
	case 7:
		if a.HandTileCounter[tile-1] > 0 && a.HandTileCounter[tile+1] > 0 {
			patterns = append(patterns, tile-1)
		}
		if a.HandTileCounter[tile-1] > 0 && a.HandTileCounter[tile-2] > 0 {
			if a.HandTileCounter[tile]+a.HandTileCounter[tile-3] != tileCount-2 {
				patterns = append(patterns, tile-2)
			}
		}
	default:
		if a.HandTileCounter[tile-1] > 0 && a.HandTileCounter[tile-2] > 0 {
			suji := 0
			if d >= 3 {
				suji = a.HandTileCounter[tile-3]
			}
			if a.HandTileCounter[tile]+suji != tileCount-2 {
				patterns = append(patterns, tile-2)
			}
		}
		if a.HandTileCounter[tile-1] > 0 && a.HandTileCounter[tile+1] > 0 {
			patterns = append(patterns, tile-1)
		}
		if a.HandTileCounter[tile+1] > 0 && a.HandTileCounter[tile+2] > 0 {
			suji := 0
			if d <= 5 {
				suji = a.HandTileCounter[tile+3]
			}
			if a.HandTileCounter[tile]+suji != tileCount-2 {
				patterns = append(patterns, tile)
			}
		}
	}
	if len(patterns) > 0 {
		return true, patterns
	}
	return false, nil
}

// CheckKan checks available kan options for mode: 0=ankan, 1=minkan, 2=kakan.
func (a *Agent) CheckKan(tileID, mode int) (bool, []KanCandidate) {
	if mode == 1 { // minkan
		if a.RiichiStatus != 0 {
			return false, nil
		}
		ptn := tileID / 4
		if a.HandTileCounter[ptn] == 3 {
			return true, []KanCandidate{{Mode: 1, Pattern: ptn, TileID: tileID}}
		}
		return false, nil
	}
	if mode == 0 { // ankan
		if a.RiichiStatus != 0 {
			ptn := tileID / 4
			if a.HandTileCounter[ptn] == 4 {
				c := a.HandTileCounter
				c[ptn] = 0
				newMachi := Machi(c)
				if len(newMachi) == len(a.Machi) {
					same := true
					for _, m := range newMachi {
						if _, ok := a.Machi[m]; !ok {
							same = false
							break
						}
					}
					if same {
						return true, []KanCandidate{{Mode: 0, Pattern: ptn, TileID: tileID}}
					}
				}
			}
			return false, nil
		}
		var res []KanCandidate
		for t := 0; t < 34; t++ {
			if a.HandTileCounter[t] == 4 {
				res = append(res, KanCandidate{Mode: 0, Pattern: t, TileID: t * 4})
			}
		}
		return len(res) > 0, res
	}
	// mode == 2: kakan (added kan)
	var res []KanCandidate
	for _, f := range a.Furo {
		if f.Type == 1 && a.HandTileCounter[f.Pattern] > 0 {
			inFuro := make(map[int]bool, len(f.Tiles))
			for _, id := range f.Tiles {
				inFuro[id] = true
			}
			for i := 0; i < 4; i++ {
				cand := f.Pattern*4 + i
				if !inFuro[cand] {
					res = append(res, KanCandidate{Mode: 2, Pattern: f.Pattern, TileID: cand})
					break
				}
			}
		}
	}
	return len(res) > 0, res
}

// CanDeclareRiichi checks whether the player can declare riichi.
func (a *Agent) CanDeclareRiichi() bool {
	if a.Kui || a.RiichiStatus != 0 || a.Score < 10 {
		return false
	}
	return len(CheckRiichi(a.HandTileCounter)) > 0
}

// Pon executes a pon meld.
func (a *Agent) Pon(tileIDs []int, kuiTile, fromWho int) {
	for _, id := range tileIDs {
		delete(a.Tiles, id)
	}
	ptn := kuiTile / 4
	cp := append([]int(nil), tileIDs...)
	a.Furo = append(a.Furo, FuroEntry{Type: 1, Pattern: ptn, Tiles: cp})
	a.KuiInfo = append(a.KuiInfo, []int{kuiTile, fromWho})
	a.Kui = true
	a.HandTileCounter[ptn] -= 2
}

// Chi executes a chi meld.
func (a *Agent) Chi(tileIDs []int, kuiTile, fromWho int) {
	minTile := tileIDs[0]
	for _, id := range tileIDs {
		if id != kuiTile {
			a.HandTileCounter[id/4]--
		}
		delete(a.Tiles, id)
		if id < minTile {
			minTile = id
		}
	}
	cp := append([]int(nil), tileIDs...)
	a.Furo = append(a.Furo, FuroEntry{Type: 0, Pattern: minTile / 4, Nth: len(a.Furo), Tiles: cp})
	a.KuiInfo = append(a.KuiInfo, []int{kuiTile, fromWho})
	a.Kui = true
}

// Kan executes a kan meld (mode: 0=ankan, 1=minkan, 2=kakan).
func (a *Agent) Kan(tileIDs []int, addTile, mode, kuiTile, fromWho int) {
	ptn := tileIDs[0] / 4
	switch mode {
	case 0: // ankan
		for _, id := range tileIDs {
			delete(a.Tiles, id)
		}
		a.Furo = append(a.Furo, FuroEntry{Type: 2, Pattern: ptn, Tiles: append([]int(nil), tileIDs...)})
		a.HandTileCounter[ptn] = 0
		a.KuiInfo = append(a.KuiInfo, []int{kuiTile, fromWho})
	case 1: // minkan
		for _, id := range tileIDs {
			delete(a.Tiles, id)
		}
		a.Furo = append(a.Furo, FuroEntry{Type: 3, Pattern: ptn, Tiles: append([]int(nil), tileIDs...)})
		a.Kui = true
		a.HandTileCounter[ptn] = 0
		a.KuiInfo = append(a.KuiInfo, []int{kuiTile, fromWho})
	default: // kakan
		delete(a.Tiles, addTile)
		for i := range a.Furo {
			if a.Furo[i].Type == 1 && a.Furo[i].Pattern == ptn {
				a.Furo[i].Type = 3
				a.Furo[i].Tiles = append(a.Furo[i].Tiles, addTile)
				a.KuiInfo[i] = append([]int{addTile}, a.KuiInfo[i]...)
				break
			}
		}
		a.HandTileCounter[ptn] = 0
	}
}

// SearchFuro finds deduplicated tile ID combinations for chi/pon, or the tile ID list for kan.
// furoType: 0=chi, 1=pon, 2=kakan, 3=minkan, 4=ankan.
func (a *Agent) SearchFuro(furoType, pattern, tileID int) [][]int {
	if furoType == 2 { // kakan
		for _, f := range a.Furo {
			if f.Type == 1 && f.Pattern == pattern {
				return [][]int{append([]int(nil), f.Tiles...)}
			}
		}
		return nil
	}
	if furoType == 3 || furoType == 4 { // minkan / ankan
		return [][]int{{pattern*4, pattern*4 + 1, pattern*4 + 2, pattern*4 + 3}}
	}

	tilesOf := func(t34 int) []int {
		var out []int
		for id := range a.Tiles {
			if id/4 == t34 {
				out = append(out, id)
			}
		}
		sort.Ints(out)
		return out
	}

	type pair struct{ a, b int }
	var pairs []pair

	if furoType == 0 { // chi
		kuiTile := tileID / 4
		var first, second []int
		if kuiTile == pattern {
			first = tilesOf(pattern + 1)
			second = tilesOf(pattern + 2)
		} else if kuiTile == pattern+1 {
			first = tilesOf(pattern)
			second = tilesOf(pattern + 2)
		} else {
			first = tilesOf(pattern)
			second = tilesOf(pattern + 1)
		}
		for _, x := range first {
			for _, y := range second {
				pairs = append(pairs, pair{x, y})
			}
		}
	} else { // pon
		same := tilesOf(pattern)
		for i := 0; i < len(same); i++ {
			for j := i + 1; j < len(same); j++ {
				pairs = append(pairs, pair{same[i], same[j]})
			}
		}
	}

	type ptnKey struct{ a, b int }
	seen := make(map[ptnKey]bool)
	akaSeen := make(map[ptnKey]bool)
	var unique [][]int
	for _, p := range pairs {
		pk := ptnKey{p.a / 4, p.b / 4}
		hasAka := IsAka(p.a) || IsAka(p.b)
		if (!hasAka && !seen[pk]) || (hasAka && !akaSeen[pk]) {
			cand := []int{p.a, p.b, tileID}
			sort.Ints(cand)
			unique = append(unique, cand)
			if hasAka {
				akaSeen[pk] = true
			} else {
				seen[pk] = true
			}
		}
	}
	return unique
}
