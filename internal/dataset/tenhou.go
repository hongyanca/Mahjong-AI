package dataset

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/hongyanca/Mahjong-AI/internal/mahjong"
)

// XMLNode is a flat representation of a single Tenhou replay XML tag and its attributes.
type XMLNode struct {
	Tag   string
	Attrs map[string]string
}

// TenhouReplay holds parsed XML events from a Tenhou replay file.
type TenhouReplay struct {
	File     string
	GameType int
	Nodes    []XMLNode
}

// Sample is a single (feature, label) training example extracted from a replay.
type Sample struct {
	Feature []float32
	Label   int
}

// ParseTenhouFile reads and parses a Tenhou XML replay file.
func ParseTenhouFile(path string) (*TenhouReplay, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	dec := xml.NewDecoder(f)
	replay := &TenhouReplay{File: path}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local == "mjloggm" {
			continue
		}
		attrs := make(map[string]string, len(se.Attr))
		for _, a := range se.Attr {
			attrs[a.Name.Local] = a.Value
		}
		node := XMLNode{Tag: se.Name.Local, Attrs: attrs}
		if node.Tag == "GO" {
			replay.GameType, _ = strconv.Atoi(attrs["type"])
		}
		replay.Nodes = append(replay.Nodes, node)
	}
	if replay.GameType&0x10 != 0 {
		return nil, fmt.Errorf("3-player mahjong (sanma) is not supported: %s", path)
	}
	return replay, nil
}

func parseCSVInts(s string) []int {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if v, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func initGameFromNode(game *mahjong.MahjongGame, attrs map[string]string, hasAka bool) {
	seed := parseCSVInts(attrs["seed"])
	if len(seed) < 6 {
		return
	}
	ten := parseCSVInts(attrs["ten"])
	var scores [4]int
	for i := 0; i < 4 && i < len(ten); i++ {
		scores[i] = ten[i]
	}
	var hands [4][]int
	for i := 0; i < 4; i++ {
		hands[i] = parseCSVInts(attrs[fmt.Sprintf("hai%d", i)])
	}
	oya, _ := strconv.Atoi(attrs["oya"])
	game.HasAka = hasAka
	game.InitFromInfo(seed[0], seed[1], seed[2], seed[5], oya, scores, hands)
}

func parseDrawTag(tag string) (who int, tileID int, ok bool) {
	if len(tag) < 2 {
		return 0, 0, false
	}
	idx := strings.IndexByte("TUVW", tag[0])
	if idx < 0 {
		return 0, 0, false
	}
	tid, err := strconv.Atoi(tag[1:])
	if err != nil {
		return 0, 0, false
	}
	return idx, tid, true
}

func parseDiscardTag(tag string) (who int, tileID int, ok bool) {
	if len(tag) < 2 {
		return 0, 0, false
	}
	idx := strings.IndexByte("DEFG", tag[0])
	if idx < 0 {
		return 0, 0, false
	}
	tid, err := strconv.Atoi(tag[1:])
	if err != nil {
		return 0, 0, false
	}
	return idx, tid, true
}

// ParseDiscardData extracts (291x34 feature, discard tile ID) training pairs for target seat.
func (r *TenhouReplay) ParseDiscardData(target int) []Sample {
	var samples []Sample
	game := mahjong.NewMahjongGame(true, true)
	hasAka := true

	for _, node := range r.Nodes {
		switch node.Tag {
		case "GO":
			t, _ := strconv.Atoi(node.Attrs["type"])
			hasAka = (t & 0x02) == 0
		case "INIT":
			initGameFromNode(game, node.Attrs, hasAka)
		case "N":
			who, _ := strconv.Atoi(node.Attrs["who"])
			code, _ := strconv.Atoi(node.Attrs["m"])
			game.DeclareFuro(who, code)
		case "REACH":
			who, _ := strconv.Atoi(node.Attrs["who"])
			if node.Attrs["step"] == "1" {
				game.Agents[who].DeclareRiichi = 1
			} else {
				game.Riichi(who, false)
			}
		case "DORA":
			hai, _ := strconv.Atoi(node.Attrs["hai"])
			game.NewDora(hai)
		default:
			if who, tid, ok := parseDrawTag(node.Tag); ok {
				game.Draw(who, tid, 0)
			} else if who, tid, ok := parseDiscardTag(node.Tag); ok {
				if who == target && game.Agents[target].RiichiStatus == 0 {
					samples = append(samples, Sample{
						Feature: game.GetFeature(target),
						Label:   tid,
					})
				}
				game.Discard(who, tid)
			}
		}
	}
	return samples
}

// ParseRiichiData extracts (291x34 feature, 0/1 label) riichi decision samples for target seat.
func (r *TenhouReplay) ParseRiichiData(target int) []Sample {
	var samples []Sample
	game := mahjong.NewMahjongGame(true, true)
	hasAka := true

	for i, node := range r.Nodes {
		switch node.Tag {
		case "GO":
			t, _ := strconv.Atoi(node.Attrs["type"])
			hasAka = (t & 0x02) == 0
		case "INIT":
			initGameFromNode(game, node.Attrs, hasAka)
		case "N":
			who, _ := strconv.Atoi(node.Attrs["who"])
			code, _ := strconv.Atoi(node.Attrs["m"])
			game.DeclareFuro(who, code)
		case "REACH":
			who, _ := strconv.Atoi(node.Attrs["who"])
			if node.Attrs["step"] == "1" {
				game.Agents[who].DeclareRiichi = 1
			} else {
				game.Riichi(who, false)
			}
		case "DORA":
			hai, _ := strconv.Atoi(node.Attrs["hai"])
			game.NewDora(hai)
		default:
			if who, tid, ok := parseDrawTag(node.Tag); ok {
				game.Draw(who, tid, 0)
				if who == target && game.CanDeclareRiichi(target) {
					label := 0
					if i+1 < len(r.Nodes) && r.Nodes[i+1].Tag == "REACH" {
						label = 1
					}
					samples = append(samples, Sample{
						Feature: game.GetFeature(target),
						Label:   label,
					})
				}
			} else if who, tid, ok := parseDiscardTag(node.Tag); ok {
				game.Discard(who, tid)
			}
		}
	}
	return samples
}
