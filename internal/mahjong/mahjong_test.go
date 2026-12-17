package mahjong

import (
	"testing"
)

func TestAgariAndMachi(t *testing.T) {
	// Pinfu Tanyao hand: 234m 456p 567s 678s 55m (14 tiles)
	var hand [34]int
	for _, tile := range []int{1, 2, 3, 12, 13, 14, 22, 23, 24, 23, 24, 25, 4, 4} {
		hand[tile]++
	}
	res := IsAgari(hand)
	if !res.IsWin || res.Kokushi || len(res.Values) == 0 {
		t.Fatalf("expected standard winning hand, got %+v", res)
	}

	// Remove one 5m -> tenpai waiting on 5m (4)
	hand[4]--
	if !CheckMachi(hand) {
		t.Fatalf("expected tenpai hand")
	}
	waits := Machi(hand)
	found := false
	for _, w := range waits {
		if w == 4 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected wait on 5m (4), got %v", waits)
	}
}

func TestKokushiMusou(t *testing.T) {
	// 13-wait Kokushi: 1m9m1p9p1s9s + 7 honors + extra 1m
	var hand [34]int
	for _, idx := range []int{0, 8, 9, 17, 18, 26, 27, 28, 29, 30, 31, 32, 33, 0} {
		hand[idx]++
	}
	res := IsAgari(hand)
	if !res.IsWin || !res.Kokushi {
		t.Fatalf("expected kokushi win, got %+v", res)
	}

	tiles := []int{0, 1, 32, 36, 68, 72, 104, 108, 112, 116, 120, 124, 128, 132}
	y := EvaluateYaku(YakuInput{
		HandTiles: tiles,
		AgariHai:  0,
		Bahai:     27,
		Menfon:    27,
		Tsumo:     true,
		HasAka:    true,
	})
	if !y.Valid || !y.IsYakuman || y.Han != 2 || y.Score != 16000 {
		t.Fatalf("expected double yakuman kokushi 13-wait, got %+v", y)
	}
}

func TestEvaluateYakuPinfuTsumo(t *testing.T) {
	// 234m 456p 567s 678s 55m, tsumo 4m (tileID 12 -> 3*4=12), menzen
	tiles := []int{4, 8, 12, 48, 53, 56, 89, 92, 96, 93, 97, 100, 17, 18}
	y := EvaluateYaku(YakuInput{
		HandTiles: tiles,
		AgariHai:  12,
		Dora:      []int{0},
		Bahai:     27,
		Menfon:    28,
		Tsumo:     true,
		HasAka:    true,
	})
	if !y.Valid {
		t.Fatalf("expected valid yaku, got %+v", y)
	}
	if y.RetMask&YakuPinfu == 0 || y.RetMask&YakuTanyao == 0 || y.RetMask&YakuTsumo == 0 {
		t.Fatalf("expected pinfu+tanyao+tsumo, got names=%v", y.Names)
	}
	if y.Fu != 20 {
		t.Fatalf("expected 20 fu for pinfu tsumo, got %d", y.Fu)
	}
}

func TestGameDealAndFeatureShape(t *testing.T) {
	g := NewMahjongGame(true, false)
	g.NewGame(0, 0, 0)
	if g.LeftNum != 70 {
		t.Fatalf("expected 70 tiles left after deal, got %d", g.LeftNum)
	}
	for i := 0; i < 4; i++ {
		if len(g.Agents[i].Tiles) != 13 {
			t.Fatalf("seat %d expected 13 tiles, got %d", i, len(g.Agents[i].Tiles))
		}
		feat := g.GetFeature(i)
		if len(feat) != BaseFeatureChannels*34 {
			t.Fatalf("expected feature len %d, got %d", BaseFeatureChannels*34, len(feat))
		}
	}
}

func TestGetDora(t *testing.T) {
	if got := GetDora(8 * 4); got != 0 {
		t.Fatalf("9m indicator should give 1m (0), got %d", got)
	}
	if got := GetDora(30 * 4); got != 27 {
		t.Fatalf("North indicator should give East (27), got %d", got)
	}
	if got := GetDora(33 * 4); got != 31 {
		t.Fatalf("Chun indicator should give Haku (31), got %d", got)
	}
}
