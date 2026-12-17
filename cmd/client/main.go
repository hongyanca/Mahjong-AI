package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/hongyanca/Mahjong-AI/internal/mahjong"
)

type cliClient struct {
	conn       net.Conn
	reader     *bufio.Reader
	stdin      *bufio.Reader
	username   string
	seat       int
	oya        int
	gameRound  int
	honba      int
	riichiBa   int
	leftNum    int
	doraInd    []int
	tiles      []int
	machi      []int
	furiten    bool
	observe    bool
	gameStart  bool
	agents     []map[string]any
	lastEvent  string
}

func (c *cliClient) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = c.conn.Write(b)
	return err
}

func (c *cliClient) recv() (map[string]any, error) {
	line, err := c.reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func asInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	default:
		return 0
	}
}

func asIntSlice(v any) []int {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]int, len(arr))
	for i, item := range arr {
		out[i] = asInt(item)
	}
	return out
}

func (c *cliClient) seatWind(seat int) string {
	winds := [4]string{"東家", "南家", "西家", "北家"}
	return winds[((seat-c.oya)%4+4)%4]
}

func (c *cliClient) printTable() {
	if !c.gameStart {
		return
	}
	winds := [4]string{"東", "南", "西", "北"}
	fmt.Print("\033[H\033[2J")
	prefix := ""
	if c.observe {
		prefix = "(观战) "
	}
	fmt.Println(mahjong.Green(fmt.Sprintf("%s%s%d局 - %d本场 | 场供: %d | 余牌: %d",
		prefix, winds[(c.gameRound/4)%4], c.gameRound%4+1, c.honba, c.riichiBa*1000, c.leftNum)))
	fmt.Println(mahjong.Yellow("宝牌指示牌: " + mahjong.FormatTiles(c.doraInd)))
	fmt.Println(strings.Repeat("-", 72))

	for i, ag := range c.agents {
		u, _ := ag["username"].(string)
		score := asInt(ag["score"]) * 100
		riichiTag := ""
		if asInt(ag["riichi"]) > 0 {
			riichiTag = mahjong.Red(" [立直]")
		}
		fmt.Printf("「%s」%s (%d)%s\n", c.seatWind(i), u, score, riichiTag)
		discards := asIntSlice(ag["discard"])
		fmt.Println(mahjong.Magenta("  牌河: ") + mahjong.FormatTiles(discards))
	}
	fmt.Println(strings.Repeat("-", 72))
	if c.lastEvent != "" {
		fmt.Println(mahjong.Yellow(c.lastEvent))
	}
	fmt.Println(mahjong.Cyan(fmt.Sprintf("手牌 (%s「%s」):", c.username, c.seatWind(c.seat))))
	var idxLine, tileLine []string
	for i, id := range c.tiles {
		idxLine = append(idxLine, fmt.Sprintf("%2d:%s", i+1, mahjong.TenhouTileString(id)))
		tileLine = append(tileLine, mahjong.TenhouTileUnicode(id))
	}
	fmt.Println("  " + strings.Join(idxLine, " "))
	fmt.Println("  " + strings.Join(tileLine, " "))
	if len(c.machi) > 0 {
		names := make([]string, len(c.machi))
		for i, t := range c.machi {
			names[i] = mahjong.TileString(t)
		}
		tag := ""
		if c.furiten {
			tag = mahjong.Red("(振听) ")
		}
		fmt.Println(tag + mahjong.Yellow("听牌: "+strings.Join(names, "、")))
	}
}

func (c *cliClient) handleDecision(msg map[string]any) {
	if c.observe {
		return
	}
	rawActions, _ := msg["actions"].([]any)
	fmt.Println("\n可执行操作:")
	for i, raw := range rawActions {
		act, _ := raw.(map[string]any)
		switch act["type"] {
		case "pass":
			fmt.Printf("  %d: Pass\n", i)
		case "agari":
			fmt.Printf("  %d: 和!\n", i)
		case "riichi":
			fmt.Printf("  %d: 立直!\n", i)
		case "ryuukyoku":
			fmt.Printf("  %d: 流局 (九种九牌)\n", i)
		case "chi":
			fmt.Printf("  %d: 吃 「%s」\n", i, mahjong.FormatTiles(asIntSlice(act["pattern"])))
		case "pon":
			fmt.Printf("  %d: 碰 「%s」\n", i, mahjong.FormatTiles(asIntSlice(act["pattern"])))
		case "kan":
			ptn := asIntSlice(act["pattern"])
			if len(ptn) >= 2 {
				fmt.Printf("  %d: 杠 「%s」\n", i, mahjong.TileString(ptn[1]))
			}
		}
	}
	for {
		fmt.Print("请输入操作编号: ")
		line, _ := c.stdin.ReadString('\n')
		idx, err := strconv.Atoi(strings.TrimSpace(line))
		if err == nil && idx >= 0 && idx < len(rawActions) {
			_ = c.send(map[string]any{"event": "decision", "action": rawActions[idx]})
			return
		}
		fmt.Println(mahjong.Red("输入无效，请重试"))
	}
}

func (c *cliClient) handleSelectTile(msg map[string]any) {
	if c.observe {
		return
	}
	if riichi, _ := msg["riichi"].(bool); riichi {
		tsumo := asInt(msg["tsumo"])
		fmt.Printf("立直自动摸切: %s\n", mahjong.TenhouTileString(tsumo))
		_ = c.send(map[string]any{"event": "discard", "tile_id": tsumo})
		return
	}
	banned := make(map[int]bool)
	for _, b := range asIntSlice(msg["banned"]) {
		banned[b] = true
	}
	allowed := make(map[int]bool)
	if s, ok := msg["tiles"].(string); ok && s == "all" {
		for _, id := range c.tiles {
			if !banned[id/4] {
				allowed[id] = true
			}
		}
	} else {
		for _, id := range asIntSlice(msg["tiles"]) {
			allowed[id] = true
		}
	}

	for {
		fmt.Printf("请选择要打出的牌编号 (1-%d): ", len(c.tiles))
		line, _ := c.stdin.ReadString('\n')
		idx, err := strconv.Atoi(strings.TrimSpace(line))
		if err == nil && idx >= 1 && idx <= len(c.tiles) {
			tid := c.tiles[idx-1]
			if allowed[tid] {
				c.tiles = append(c.tiles[:idx-1], c.tiles[idx:]...)
				sort.Ints(c.tiles)
				_ = c.send(map[string]any{"event": "discard", "tile_id": tid})
				return
			}
		}
		fmt.Println(mahjong.Red("该牌不可打出，请重新选择"))
	}
}

func (c *cliClient) run() {
	for {
		msg, err := c.recv()
		if err != nil {
			fmt.Println("已断开与服务器的连接")
			return
		}
		event, _ := msg["event"].(string)
		needReady := false

		switch event {
		case "start":
			c.gameStart = true
			if g, ok := msg["game"].(map[string]any); ok {
				c.gameRound = asInt(g["round"])
				c.honba = asInt(g["honba"])
				c.riichiBa = asInt(g["riichi_ba"])
				c.oya = asInt(g["oya"])
				c.leftNum = asInt(g["left_num"])
				c.doraInd = asIntSlice(g["dora_indicator"])
				if ags, ok := g["agents"].([]any); ok {
					c.agents = make([]map[string]any, len(ags))
					for i, a := range ags {
						c.agents[i], _ = a.(map[string]any)
					}
				}
			}
			if self, ok := msg["self"].(map[string]any); ok {
				c.username, _ = self["username"].(string)
				c.seat = asInt(self["seat"])
				c.tiles = asIntSlice(self["tiles"])
				sort.Ints(c.tiles)
				c.machi = asIntSlice(self["machi"])
			}
			c.furiten = false
			c.lastEvent = "新局开始"
		case "update":
			key, _ := msg["key"].(string)
			switch key {
			case "left_num":
				c.leftNum = asInt(msg["value"])
			case "dora_indicator":
				c.doraInd = asIntSlice(msg["value"])
			case "furiten":
				c.furiten, _ = msg["value"].(bool)
			case "machi":
				c.machi = asIntSlice(msg["value"])
			}
		case "draw":
			if tid, ok := msg["tile_id"]; ok && tid != nil {
				c.tiles = append(c.tiles, asInt(tid))
			}
		case "discard":
			who := asInt(msg["who"])
			tid := asInt(msg["tile_id"])
			if who >= 0 && who < len(c.agents) {
				d := append(asIntSlice(c.agents[who]["discard"]), tid)
				c.agents[who]["discard"] = toAnySlice(d)
				u, _ := c.agents[who]["username"].(string)
				c.lastEvent = fmt.Sprintf("%s 打出 %s", u, mahjong.TenhouTileString(tid))
			}
		case "riichi":
			if act, ok := msg["action"].(map[string]any); ok {
				who := asInt(act["who"])
				if asInt(act["step"]) == 2 && who < len(c.agents) {
					c.agents[who]["riichi"] = 1
					c.riichiBa++
				}
			}
		case "settlement":
			c.lastEvent = fmt.Sprintf("本局结算: %v", msg["score"])
			needReady = true
		case "score":
			c.lastEvent = fmt.Sprintf("终局积分: %v", msg["score"])
			needReady = true
		case "end":
			if m, ok := msg["message"].(string); ok {
				fmt.Println(mahjong.Green(m))
			}
			return
		}

		c.printTable()
		if m, ok := msg["message"].(string); ok && m != "" {
			fmt.Println(mahjong.Red(m))
		}
		switch event {
		case "decision":
			c.handleDecision(msg)
		case "select_tile":
			c.handleSelectTile(msg)
		}
		if needReady && !c.observe {
			fmt.Print(mahjong.Red("请按回车继续..."))
			_, _ = c.stdin.ReadString('\n')
			_ = c.send(map[string]any{"event": "ready"})
		}
	}
}

func toAnySlice(s []int) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = float64(v)
	}
	return out
}

func main() {
	host := flag.String("host", "127.0.0.1", "Server host")
	port := flag.Int("port", 9999, "Server TCP port")
	username := flag.String("username", "", "Username (max 8 chars)")
	observe := flag.Bool("ob", false, "Join in observer mode")
	flag.Parse()

	conn, err := net.Dial("tcp", fmt.Sprintf("%s:%d", *host, *port))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	c := &cliClient{
		conn:   conn,
		reader: bufio.NewReader(conn),
		stdin:  bufio.NewReader(os.Stdin),
	}
	_ = c.send(map[string]any{"username": *username, "observe": *observe})
	resp, err := c.recv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Handshake failed: %v\n", err)
		os.Exit(1)
	}
	status := asInt(resp["status"])
	message, _ := resp["message"].(string)
	if status == 0 {
		fmt.Println(mahjong.Red(message))
		return
	}
	if status == -1 {
		c.observe = true
	}
	fmt.Println(mahjong.Green(message))
	c.run()
}
