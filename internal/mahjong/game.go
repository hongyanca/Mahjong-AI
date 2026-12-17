package mahjong

import (
	"crypto/rand"
	"math/big"
	"sort"
)

// MahjongGame holds the state of a 4-player Riichi Mahjong match/round.
type MahjongGame struct {
	Yama               []int
	LeftNum            int
	HasAka             bool
	Round              int
	RoundWind          int // 27..30
	Honba              int
	RiichiBa           int
	DoraIndicator      []int
	Dora               []int
	UraDoraIndicator   []int
	UraDora            []int
	Oya                int
	KangNum            [4]int
	Agents             [4]*Agent
	Ranks              [4]int
	PublicVisibleTiles [34]int
	FirstRound         bool
	IsPlayback         bool
}

// NewMahjongGame creates a new 4-player game with 25,000 points (250) per player.
func NewMahjongGame(hasAka, isPlayback bool) *MahjongGame {
	g := &MahjongGame{
		HasAka:     hasAka,
		RoundWind:  27,
		FirstRound: true,
		IsPlayback: isPlayback,
	}
	for i := 0; i < 4; i++ {
		g.Agents[i] = NewAgent(250, nil, i, isPlayback)
		g.Ranks[i] = i
	}
	return g
}

// RankEntry holds (seat, score) for ranking results.
type RankEntry struct {
	Seat  int
	Score int
}

// GetRank returns players sorted descending by score.
func (g *MahjongGame) GetRank() []RankEntry {
	res := make([]RankEntry, 4)
	for i := 0; i < 4; i++ {
		res[i] = RankEntry{Seat: i, Score: g.Agents[i].Score}
	}
	sort.SliceStable(res, func(i, j int) bool {
		return res[i].Score > res[j].Score
	})
	return res
}

func cryptoIntn(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// NewGame deals a fresh wall and initializes all 4 agents for the given round.
func (g *MahjongGame) NewGame(gameRound, honba, riichiBa int) {
	dice1 := cryptoIntn(6) + 1
	dice2 := cryptoIntn(6) + 1
	startSide := (dice1 + dice2) % 4
	startPos := (-startSide*17*2 + (dice1+dice2)*2) % 136
	if startPos < 0 {
		startPos += 136
	}

	yama := make([]int, 136)
	for i := 0; i < 136; i++ {
		yama[i] = i
	}
	// Fisher-Yates shuffle using crypto/rand
	for i := 135; i > 0; i-- {
		j := cryptoIntn(i + 1)
		yama[i], yama[j] = yama[j], yama[i]
	}
	g.Yama = append(yama[startPos:], yama[:startPos]...)
	g.LeftNum = 136 - 13*4 - 14
	g.Round = gameRound
	winds := [4]int{27, 28, 29, 30}
	g.RoundWind = winds[(gameRound/4)%4]
	g.Honba = honba
	g.RiichiBa = riichiBa

	doraInd := g.Yama[len(g.Yama)-6]
	uraDoraInd := g.Yama[len(g.Yama)-5]
	g.DoraIndicator = []int{doraInd}
	g.Dora = []int{GetDora(doraInd)}
	g.UraDoraIndicator = []int{uraDoraInd}
	g.UraDora = []int{GetDora(uraDoraInd)}
	g.Oya = gameRound % 4
	g.KangNum = [4]int{}
	g.FirstRound = true

	for i := 0; i < 4; i++ {
		seat := (g.Oya + i) % 4
		prevScore := g.Agents[seat].Score
		hand := make([]int, 0, 13)
		hand = append(hand, g.Yama[i*4:i*4+4]...)
		hand = append(hand, g.Yama[i*4+16:i*4+20]...)
		hand = append(hand, g.Yama[i*4+32:i*4+36]...)
		hand = append(hand, g.Yama[i+48])
		g.Agents[seat] = NewAgent(prevScore, hand, i, g.IsPlayback)
	}
	g.Yama = g.Yama[52:]
	g.updateRanks()
	g.PublicVisibleTiles = [34]int{}
	g.PublicVisibleTiles[doraInd/4] = 1
}

// InitFromInfo initializes a round from Tenhou replay INIT attributes (playback mode).
func (g *MahjongGame) InitFromInfo(round, honba, riichi, doraInd, oya int, scores [4]int, hands [4][]int) {
	g.Yama = nil
	g.LeftNum = 136 - 13*4 - 14
	g.Round = round
	winds := [4]int{27, 28, 29, 30}
	g.RoundWind = winds[(round/4)%4]
	g.Honba = honba
	g.RiichiBa = riichi
	g.DoraIndicator = []int{doraInd}
	g.Dora = []int{GetDora(doraInd)}
	g.UraDoraIndicator = nil
	g.UraDora = nil
	g.Oya = oya
	g.KangNum = [4]int{}
	g.FirstRound = true

	for i := 0; i < 4; i++ {
		g.Agents[i] = NewAgent(scores[i], hands[i], i-round%4, g.IsPlayback)
	}
	g.updateRanks()
	g.PublicVisibleTiles = [34]int{}
	g.PublicVisibleTiles[doraInd/4] = 1
}

func (g *MahjongGame) updateRanks() {
	ranked := g.GetRank()
	for rankIdx, entry := range ranked {
		g.Ranks[entry.Seat] = rankIdx
	}
}

func (g *MahjongGame) totalKan() int {
	return g.KangNum[0] + g.KangNum[1] + g.KangNum[2] + g.KangNum[3]
}

// NewDora flips a new dora indicator (pass dora < 0 to draw from wall).
func (g *MahjongGame) NewDora(dora int) {
	if dora < 0 {
		idx := len(g.Yama) - 6 - 2*len(g.Dora) + g.totalKan()
		dora = g.Yama[idx]
		ura := g.Yama[idx+1]
		g.UraDoraIndicator = append(g.UraDoraIndicator, ura)
		g.UraDora = append(g.UraDora, GetDora(ura))
	}
	g.DoraIndicator = append(g.DoraIndicator, dora)
	g.Dora = append(g.Dora, GetDora(dora))
	g.PublicVisibleTiles[dora/4]++
}

// DeclareFuro replays a Tenhou meld bitfield (playback mode).
func (g *MahjongGame) DeclareFuro(who, meldCode int) {
	m := ParseMeld(meldCode)
	fromWho := (who + m.Where) % 4
	switch m.FuroType {
	case 0:
		g.Chi(who, m.Tiles, m.AddTile, fromWho)
	case 1:
		g.Pon(who, m.Tiles, m.AddTile, fromWho)
	case 2:
		g.Kan(who, m.Tiles, m.AddTile, -1, fromWho, 2)
	case 3:
		g.Kan(who, m.Tiles, -1, m.AddTile, fromWho, 1)
	case 4:
		g.Kan(who, m.Tiles, -1, -1, fromWho, 0)
	}
}

func (g *MahjongGame) CheckPon(who, tileID int) (bool, int) {
	if g.LeftNum == 0 {
		return false, -1
	}
	return g.Agents[who].CheckPon(tileID)
}

func (g *MahjongGame) CheckChi(who, tileID int) (bool, []int) {
	if g.LeftNum == 0 {
		return false, nil
	}
	return g.Agents[who].CheckChi(tileID)
}

func (g *MahjongGame) CheckKan(who, tileID, mode int) (bool, []KanCandidate) {
	if g.LeftNum == 0 {
		return false, nil
	}
	return g.Agents[who].CheckKan(tileID, mode)
}

func (g *MahjongGame) Pon(who int, tileIDs []int, kuiTile, fromWho int) {
	g.Agents[who].Pon(tileIDs, kuiTile, fromWho)
	g.PublicVisibleTiles[kuiTile/4] += 2
}

func (g *MahjongGame) Chi(who int, tileIDs []int, kuiTile, fromWho int) {
	for _, id := range tileIDs {
		if id != kuiTile {
			g.PublicVisibleTiles[id/4]++
		}
	}
	g.Agents[who].Chi(tileIDs, kuiTile, fromWho)
}

func (g *MahjongGame) Kan(who int, tileIDs []int, addTile, kuiTile, fromWho, mode int) {
	g.Agents[who].Kan(tileIDs, addTile, mode, kuiTile, fromWho)
	g.KangNum[who]++
	g.PublicVisibleTiles[tileIDs[0]/4] = 4
}

// Draw draws a tile from the wall (if tileID < 0) or uses the given tileID.
// where: 0=front of wall, -1=dead wall (rinshan).
func (g *MahjongGame) Draw(who, tileID, where int) int {
	if tileID < 0 {
		idx := 0
		if where == -1 {
			if g.totalKan()%2 == 0 {
				idx = len(g.Yama) - 1
			} else {
				idx = len(g.Yama) - 2
			}
		}
		tileID = g.Yama[idx]
		g.Yama = append(g.Yama[:idx], g.Yama[idx+1:]...)
	}
	g.Agents[who].Draw(tileID)
	g.LeftNum--
	return tileID
}

func (g *MahjongGame) Discard(who, tileID int) {
	g.Agents[who].Discard(tileID)
	g.PublicVisibleTiles[tileID/4]++
}

func (g *MahjongGame) CanDeclareRiichi(who int) bool {
	if g.LeftNum < 4 {
		return false
	}
	return g.Agents[who].CanDeclareRiichi()
}

func (g *MahjongGame) Riichi(who int, doubleRiichi bool) {
	if g.Agents[who].Riichi(doubleRiichi) {
		g.RiichiBa++
	}
}

// --- Feature extraction matching MahjongGame.get_feature (291 channels x 34) ---

const (
	BaseFeatureChannels = 291
	FuroExtraChannels   = 22
	FuroFeatureChannels = BaseFeatureChannels + FuroExtraChannels // 313
)

func fillRow(buf []float32, ch int, val float32) {
	off := ch * 34
	for i := 0; i < 34; i++ {
		buf[off+i] = val
	}
}

func writeHandFeature(buf []float32, startCh int, counter [34]int) {
	for t := 0; t < 34; t++ {
		c := counter[t]
		for row := 0; row < c && row < 4; row++ {
			buf[(startCh+row)*34+t] = 1
		}
	}
}

func writeFuroFeature(buf []float32, startCh int, furo []FuroEntry) {
	for idx, f := range furo {
		if idx >= 4 {
			break
		}
		ch := startCh + idx*4
		switch f.Type {
		case 0: // chi
			buf[ch*34+f.Pattern] = 1
			buf[ch*34+f.Pattern+1] = 1
			buf[ch*34+f.Pattern+2] = 1
		case 1: // pon
			buf[ch*34+f.Pattern] = 1
			buf[(ch+1)*34+f.Pattern] = 1
			buf[(ch+2)*34+f.Pattern] = 1
		default: // kan
			buf[ch*34+f.Pattern] = 1
			buf[(ch+1)*34+f.Pattern] = 1
			buf[(ch+2)*34+f.Pattern] = 1
			buf[(ch+3)*34+f.Pattern] = 1
		}
	}
}

func digitize(val int, bins []int) int {
	for i, b := range bins {
		if val < b {
			return i
		}
	}
	return len(bins)
}

func containsInt(slice []int, target int) bool {
	for _, v := range slice {
		if v == target {
			return true
		}
	}
	return false
}

// GetFeature builds the 291 x 34 float32 tensor for DiscardModel / RiichiModel.
func (g *MahjongGame) GetFeature(target int) []float32 {
	feat := make([]float32, BaseFeatureChannels*34)
	ch := 0

	// 1. hand_feature (4)
	writeHandFeature(feat, ch, g.Agents[target].HandTileCounter)
	ch += 4

	// 2. seat_feature (4)
	fillRow(feat, ch+target, 1)
	ch += 4

	// 3. rank_feature (4)
	fillRow(feat, ch+g.Ranks[target], 1)
	ch += 4

	// 4. discard_feature (4 * 24 = 96)
	for i := 0; i < 4; i++ {
		for j, tileID := range g.Agents[i].DiscardTiles {
			if j >= 24 {
				break
			}
			feat[(ch+i*24+j)*34+tileID/4] = 1
		}
	}
	ch += 96

	// 5. visible_tiles_feature (4)
	vis := g.PublicVisibleTiles
	for id := range g.Agents[target].Tiles {
		vis[id/4]++
	}
	writeHandFeature(feat, ch, vis)
	ch += 4

	// 6. dora_feature (5)
	for i, d := range g.Dora {
		if i >= 5 {
			break
		}
		feat[(ch+i)*34+d] = 1
	}
	ch += 5

	// 7. aka_feature (3)
	if _, ok := g.Agents[target].Tiles[16]; ok {
		fillRow(feat, ch, 1)
	}
	if _, ok := g.Agents[target].Tiles[52]; ok {
		fillRow(feat, ch+1, 1)
	}
	if _, ok := g.Agents[target].Tiles[88]; ok {
		fillRow(feat, ch+2, 1)
	}
	ch += 3

	// 8. wind_feature (2)
	feat[ch*34+g.Agents[target].Menfon] = 1
	feat[(ch+1)*34+g.RoundWind] = 1
	ch += 2

	// 9. left_num_feature (5)
	leftBin := digitize(g.LeftNum, []int{5, 10, 22, 46})
	fillRow(feat, ch+leftBin, 1)
	ch += 5

	// 10. furo_feature (4 * 16 = 64)
	for i := 0; i < 4; i++ {
		writeFuroFeature(feat, ch+i*16, g.Agents[i].Furo)
	}
	ch += 64

	// 11. round_feature (16)
	if g.Round >= 0 && g.Round < 16 {
		fillRow(feat, ch+g.Round, 1)
	}
	ch += 16

	// 12. honba_feature (20)
	if g.Honba >= 0 && g.Honba < 20 {
		fillRow(feat, ch+g.Honba, 1)
	}
	ch += 20

	// 13. riichi_ba_feature (20)
	if g.RiichiBa >= 0 && g.RiichiBa < 20 {
		fillRow(feat, ch+g.RiichiBa, 1)
	}
	ch += 20

	// 14. score_feature (4 * 9 = 36)
	scoreBins := []int{50, 100, 150, 200, 250, 300, 350, 400}
	for i := 0; i < 4; i++ {
		b := digitize(g.Agents[i].Score, scoreBins)
		fillRow(feat, ch+i*9+b, 1)
	}
	ch += 36

	// 15. riichi_feature (4)
	for i := 0; i < 4; i++ {
		if g.Agents[i].RiichiStatus != 0 {
			fillRow(feat, ch+i, float32(g.Agents[i].RiichiStatus))
		}
	}
	ch += 4

	// 16. oya_feature (4)
	fillRow(feat, ch+g.Oya, 1)
	// ch + 4 == 291

	return feat
}

// GetPonFeature builds the 22 x 34 float32 prefix tensor for PonModel.
func (g *MahjongGame) GetPonFeature(who, pattern, kuiTile int) []float32 {
	p := g.Agents[who]
	counter := p.HandTileCounter
	counter[pattern] -= 2
	furo := append(append([]FuroEntry(nil), p.Furo...), FuroEntry{Type: 1, Pattern: pattern})

	feat := make([]float32, FuroExtraChannels*34)
	if containsInt(g.Dora, pattern) {
		fillRow(feat, 0, 1)
	}
	if IsAka(kuiTile) {
		fillRow(feat, 1, 1)
	}
	writeHandFeature(feat, 2, counter)
	writeFuroFeature(feat, 6, furo)
	return feat
}

// GetChiFeature builds the 22 x 34 float32 prefix tensor for ChiModel.
func (g *MahjongGame) GetChiFeature(who, pattern, kuiTile int) []float32 {
	p := g.Agents[who]
	counter := p.HandTileCounter
	kuiPtn := kuiTile / 4
	switch {
	case kuiPtn == pattern:
		counter[kuiPtn+1]--
		counter[kuiPtn+2]--
	case kuiPtn == pattern+1:
		counter[kuiPtn-1]--
		counter[kuiPtn+1]--
	default:
		counter[kuiPtn-2]--
		counter[kuiPtn-1]--
	}
	furo := append(append([]FuroEntry(nil), p.Furo...), FuroEntry{Type: 0, Pattern: pattern, Nth: len(p.Furo)})

	feat := make([]float32, FuroExtraChannels*34)
	if containsInt(g.Dora, kuiPtn) {
		fillRow(feat, 0, 1)
	}
	if IsAka(kuiTile) {
		fillRow(feat, 1, 1)
	}
	writeHandFeature(feat, 2, counter)
	writeFuroFeature(feat, 6, furo)
	return feat
}

// GetKanFeature builds the 22 x 34 float32 prefix tensor for KanModel.
func (g *MahjongGame) GetKanFeature(who int, cand KanCandidate) []float32 {
	p := g.Agents[who]
	counter := p.HandTileCounter
	furo := append([]FuroEntry(nil), p.Furo...)
	switch cand.Mode {
	case 2: // kakan
		for i := range furo {
			if furo[i].Type == 1 && furo[i].Pattern == cand.Pattern {
				furo = append(furo[:i], furo[i+1:]...)
				break
			}
		}
		furo = append(furo, FuroEntry{Type: 3, Pattern: cand.Pattern})
	case 1: // minkan
		furo = append(furo, FuroEntry{Type: 3, Pattern: cand.Pattern})
	default: // ankan
		furo = append(furo, FuroEntry{Type: 2, Pattern: cand.Pattern})
	}
	counter[cand.Pattern] = 0

	feat := make([]float32, FuroExtraChannels*34)
	if containsInt(g.Dora, cand.TileID/4) {
		fillRow(feat, 0, 1)
	}
	if IsAka(cand.TileID) {
		fillRow(feat, 1, 1)
	}
	writeHandFeature(feat, 2, counter)
	writeFuroFeature(feat, 6, furo)
	return feat
}
