package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	mrand "math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hongyanca/Mahjong-AI/internal/ai"
	"github.com/hongyanca/Mahjong-AI/internal/mahjong"
)

type observerEntry struct {
	who    int
	client *Client
}

// GameEnv manages one 4-player Riichi Mahjong room and game state.
type GameEnv struct {
	mu            sync.RWMutex
	Game          *mahjong.MahjongGame
	Round         int
	Honba         int
	RiichiBa      int
	HasAka        bool
	Clients       []*Client
	ObserveInfo   map[int][]*Client
	Observers     map[string]*observerEntry
	CurrentPlayer int
	GameStart     bool
	AICount       int
	AIAgent       *ai.Agent
	MinScore      int
	Fast          bool
	AllowObserve  bool
	Debug         bool
}

func NewGameEnv(hasAka bool, aiCount, minScore int, fast, allowObserve, debug bool, aiCfg ai.Config) *GameEnv {
	env := &GameEnv{
		Game:         mahjong.NewMahjongGame(hasAka, false),
		HasAka:       hasAka,
		ObserveInfo:  make(map[int][]*Client),
		Observers:    make(map[string]*observerEntry),
		AICount:      aiCount,
		MinScore:     minScore,
		Fast:         fast,
		AllowObserve: allowObserve,
		Debug:        debug,
	}
	if aiCount > 0 {
		env.AIAgent = ai.NewAgent(aiCfg)
	}
	for i := 0; i < aiCount; i++ {
		name := fmt.Sprintf("一姬%d(简单)", i+1)
		env.Clients = append(env.Clients, NewAIClient(name))
	}
	return env
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (e *GameEnv) Start() {
	for _, c := range e.Clients {
		if c.IsHuman() {
			c.ResetQueue()
		}
	}
	e.Game.NewGame(e.Round, e.Honba, e.RiichiBa)
}

func (e *GameEnv) Reset() {
	log.Println("Game is reset")
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Game = mahjong.NewMahjongGame(e.HasAka, false)
	e.Round = 0
	e.Honba = 0
	e.RiichiBa = 0
	e.Clients = nil
	e.ObserveInfo = make(map[int][]*Client)
	e.Observers = make(map[string]*observerEntry)
	e.CurrentPlayer = 0
	e.GameStart = false
	for i := 0; i < e.AICount; i++ {
		name := fmt.Sprintf("一姬%d(简单)", i+1)
		e.Clients = append(e.Clients, NewAIClient(name))
	}
}

func (e *GameEnv) clientIndex(c *Client) int {
	for i, cl := range e.Clients {
		if cl == c {
			return i
		}
	}
	return -1
}

func (e *GameEnv) findClientByName(name string) int {
	for i, cl := range e.Clients {
		if cl.Username == name {
			return i
		}
	}
	return -1
}

func (e *GameEnv) SendPersonal(c *Client, msg any) {
	if c != nil && c.IsHuman() {
		_ = c.SendJSON(msg)
	}
}

func (e *GameEnv) SendObservers(who int, msg any) {
	e.mu.RLock()
	obs := append([]*Client(nil), e.ObserveInfo[who]...)
	e.mu.RUnlock()
	for _, o := range obs {
		_ = o.SendJSON(msg)
	}
}

func (e *GameEnv) SendMultiply(msg any, exception, exceptionOb int) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	b = append(b, '\n')

	e.mu.RLock()
	clients := append([]*Client(nil), e.Clients...)
	var observers []*observerEntry
	for _, o := range e.Observers {
		observers = append(observers, o)
	}
	e.mu.RUnlock()

	for i, c := range clients {
		if i == exception || !c.IsHuman() {
			continue
		}
		_ = c.SendRaw(b)
	}
	for _, o := range observers {
		if o.who == exceptionOb {
			continue
		}
		_ = o.client.SendRaw(b)
	}
}

func (e *GameEnv) Update(key string, value any, client *Client) {
	msg := map[string]any{"event": "update", "key": key, "value": value}
	if client == nil {
		e.SendMultiply(msg, -1, -1)
		return
	}
	if client.IsHuman() {
		e.SendPersonal(client, msg)
	}
	if idx := e.clientIndex(client); idx >= 0 {
		e.SendObservers(idx, msg)
	}
}

// PlayerJoin handles a new human player or observer joining the room.
func (e *GameEnv) PlayerJoin(t Transport, username string, observe bool) (bool, *Client) {
	e.mu.Lock()
	if observe {
		if !e.AllowObserve {
			e.mu.Unlock()
			sendJSONToTransport(t, map[string]any{"event": "join", "status": 0, "message": "服务端未开启观战"})
			return false, nil
		}
		if username == "" && len(e.Clients) > 0 {
			username = e.Clients[mrand.Intn(len(e.Clients))].Username
		}
		idx := e.findClientByName(username)
		var resp map[string]any
		if idx < 0 {
			resp = map[string]any{"event": "join", "status": -1, "message": "该玩家不在房间内，已为你随机选择"}
			idx = mrand.Intn(4)
		} else {
			resp = map[string]any{"event": "join", "status": -1, "message": "成功加入观战位"}
		}
		obID := newUUID()
		client := NewHumanClient(t, obID)
		e.Observers[obID] = &observerEntry{who: idx, client: client}
		e.ObserveInfo[idx] = append(e.ObserveInfo[idx], client)
		started := e.GameStart
		e.mu.Unlock()

		log.Printf("observer %s join (watching seat %d)", obID, idx)
		e.SendPersonal(client, resp)
		if started {
			e.SendAllGameInfo(client)
		} else {
			e.SendPersonal(client, map[string]any{"event": "join", "status": -1, "message": "请等待其他玩家加入"})
		}
		return true, client
	}

	if len([]rune(username)) > 8 {
		e.mu.Unlock()
		sendJSONToTransport(t, map[string]any{"event": "join", "status": 0, "message": "用户名长度不能超过8"})
		return false, nil
	}

	if idx := e.findClientByName(username); idx >= 0 {
		existing := e.Clients[idx]
		if existing.IsHuman() && !e.GameStart {
			e.mu.Unlock()
			sendJSONToTransport(t, map[string]any{"event": "join", "status": 0, "message": "用户名已被占用"})
			return false, nil
		}
		if e.GameStart && existing.IsDisconnected() {
			existing.Reconnect(t)
			e.mu.Unlock()
			e.SendPersonal(existing, map[string]any{"event": "join", "status": 1, "message": "欢迎重新加入游戏！"})
			e.SendAllGameInfo(existing)
			return true, existing
		}
	}

	if len(e.Clients) >= 4 {
		if e.AllowObserve {
			obID := newUUID()
			client := NewHumanClient(t, obID)
			idx := mrand.Intn(4)
			e.Observers[obID] = &observerEntry{who: idx, client: client}
			e.ObserveInfo[idx] = append(e.ObserveInfo[idx], client)
			e.mu.Unlock()
			e.SendPersonal(client, map[string]any{"event": "join", "status": -1, "message": "房间人数已满，已加入观战位"})
			e.SendAllGameInfo(client)
			return true, client
		}
		e.mu.Unlock()
		sendJSONToTransport(t, map[string]any{"event": "join", "status": 0, "message": "房间人数已满"})
		return false, nil
	}

	if username == "" {
		for i := 1; ; i++ {
			cand := fmt.Sprintf("匿名玩家%d", i)
			if e.findClientByName(cand) < 0 {
				username = cand
				break
			}
		}
	}

	client := NewHumanClient(t, username)
	e.Clients = append(e.Clients, client)
	count := len(e.Clients)
	e.mu.Unlock()

	log.Printf("username: %s join", username)
	e.SendPersonal(client, map[string]any{"event": "join", "status": 1, "message": fmt.Sprintf("成功加入房间, 您的用户名为「%s」", username)})
	if count < 4 {
		e.SendMultiply(map[string]any{"event": "join", "message": fmt.Sprintf("当前人数:%d, 等待其他玩家加入...", count)}, -1, -1)
	}
	return true, client
}

func (e *GameEnv) PlayerDisconnect(client *Client) {
	log.Printf("%s leave", client.Username)
	e.mu.Lock()
	if idx := e.clientIndex(client); idx >= 0 {
		if !e.GameStart {
			client.Close()
			e.Clients = append(e.Clients[:idx], e.Clients[idx+1:]...)
			count := len(e.Clients)
			e.mu.Unlock()
			e.SendMultiply(map[string]any{"event": "quit", "message": fmt.Sprintf("当前人数:%d,等待其他玩家加入...", count)}, -1, -1)
			return
		}
		client.SetDisconnected()
		e.mu.Unlock()
		return
	}
	if ob, ok := e.Observers[client.Username]; ok {
		delete(e.Observers, client.Username)
		list := e.ObserveInfo[ob.who]
		for i, c := range list {
			if c == client {
				e.ObserveInfo[ob.who] = append(list[:i], list[i+1:]...)
				break
			}
		}
		client.Close()
	}
	e.mu.Unlock()
}

func (e *GameEnv) ChangeObserver(client *Client, targetUsername string) {
	e.mu.Lock()
	ob, ok := e.Observers[client.Username]
	if !ok {
		e.mu.Unlock()
		return
	}
	target := e.findClientByName(targetUsername)
	if target < 0 {
		e.mu.Unlock()
		return
	}
	oldWho := ob.who
	ob.who = target
	list := e.ObserveInfo[oldWho]
	for i, c := range list {
		if c == client {
			e.ObserveInfo[oldWho] = append(list[:i], list[i+1:]...)
			break
		}
	}
	e.ObserveInfo[target] = append(e.ObserveInfo[target], client)
	e.mu.Unlock()
	e.SendAllGameInfo(client)
}

func formatFuroMap(furo []mahjong.FuroEntry) map[string][]int {
	m := make(map[string][]int, len(furo))
	for _, f := range furo {
		var key string
		if f.Type == 0 {
			key = fmt.Sprintf("(0, (%d, %d))", f.Pattern, f.Nth)
		} else {
			key = fmt.Sprintf("(%d, %d)", f.Type, f.Pattern)
		}
		m[key] = f.Tiles
	}
	return m
}

func nonNilInts(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}

func nonNilKuiInfo(s [][]int) [][]int {
	if s == nil {
		return [][]int{}
	}
	return s
}

func (e *GameEnv) GetGameInfo() map[string]any {
	agents := make([]map[string]any, 4)
	for i := 0; i < 4; i++ {
		p := e.Game.Agents[i]
		agents[i] = map[string]any{
			"username":     e.Clients[i].Username,
			"score":        p.Score,
			"tile_count":   len(p.Tiles),
			"furo":         formatFuroMap(p.Furo),
			"kui_info":     nonNilKuiInfo(p.KuiInfo),
			"riichi":       p.RiichiStatus,
			"riichi_round": p.RiichiRound,
			"discard":      nonNilInts(p.DiscardTiles),
			"river":        nonNilInts(p.River),
			"riichi_tile":  p.RiichiTile,
			"is_ai":        e.Clients[i].IsAI(),
		}
	}
	return map[string]any{
		"round":          e.Game.Round,
		"honba":          e.Game.Honba,
		"riichi_ba":      e.Game.RiichiBa,
		"dora_indicator": nonNilInts(e.Game.DoraIndicator),
		"oya":            e.Game.Oya,
		"agents":         agents,
		"left_num":       e.Game.LeftNum,
	}
}

func (e *GameEnv) GetPlayerInfo(who int) map[string]any {
	p := e.Game.Agents[who]
	return map[string]any{
		"username": e.Clients[who].Username,
		"seat":     who,
		"tiles":    nonNilInts(p.SortedTiles()),
		"furo":     formatFuroMap(p.Furo),
		"kui_info": nonNilKuiInfo(p.KuiInfo),
		"machi":    nonNilInts(p.SortedMachi()),
	}
}

func (e *GameEnv) SendAllGameInfo(target *Client) {
	gameInfo := e.GetGameInfo()
	if target == nil {
		for i := 0; i < 4; i++ {
			pInfo := e.GetPlayerInfo(i)
			c := e.Clients[i]
			msg := map[string]any{"event": "start", "game": gameInfo, "self": pInfo}
			if c.IsHuman() {
				e.SendPersonal(c, msg)
			}
			e.SendObservers(i, msg)
		}
		return
	}
	if idx := e.clientIndex(target); idx >= 0 {
		e.SendPersonal(target, map[string]any{"event": "start", "game": gameInfo, "self": e.GetPlayerInfo(idx)})
		return
	}
	e.mu.RLock()
	ob, ok := e.Observers[target.Username]
	e.mu.RUnlock()
	if ok {
		e.SendPersonal(target, map[string]any{"event": "start", "game": gameInfo, "self": e.GetPlayerInfo(ob.who)})
	}
}

func (e *GameEnv) SendPlayerScore() {
	ranked := e.Game.GetRank()
	scores := make([][2]int, len(ranked))
	for i, r := range ranked {
		scores[i] = [2]int{r.Seat, r.Score}
	}
	e.SendMultiply(map[string]any{"event": "score", "score": scores}, -1, -1)
}

func sleepRandom1to2s() {
	time.Sleep(time.Duration((1.0 + mrand.Float64()) * float64(time.Second)))
}

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	case int64:
		return int(x)
	default:
		return 0
	}
}

func toIntSlice(v any) []int {
	switch s := v.(type) {
	case []int:
		return s
	case []any:
		out := make([]int, len(s))
		for i, item := range s {
			out[i] = toInt(item)
		}
		return out
	default:
		return nil
	}
}

func (e *GameEnv) DecisionByAI(who int, actions []map[string]any, afterTsumo bool) map[string]any {
	state := e.Game.GetFeature(who)
	actionScores := make(map[int]float64)

	type indexedFeat struct {
		idx  int
		feat []float32
	}
	var ponAction *indexedFeat
	chiActions := make(map[int]indexedFeat)
	var kanActions []indexedFeat

	for i, act := range actions {
		switch act["type"] {
		case "agari":
			actionScores[i] = 1.0
		case "riichi":
			score := e.AIAgent.RiichiDecision(state)
			if e.Debug {
				log.Println(mahjong.Yellow(fmt.Sprintf("「%s」「立直」行为意愿: %.3f", e.Clients[who].Username, score)))
			}
			actionScores[i] = score
		case "ryuukyoku":
			if toInt(act["kyuuhai_type_count"]) == 9 && e.Game.Agents[who].Score >= 100 {
				actionScores[i] = 1.0
			}
		case "pon":
			ptn := toIntSlice(act["pattern"])
			kui := toInt(act["kui"])
			if ponAction == nil {
				ponAction = &indexedFeat{idx: i, feat: e.Game.GetPonFeature(who, ptn[0]/4, kui)}
			} else if containsAka(ptn) {
				ponAction.idx = i
			}
		case "chi":
			ptn := toIntSlice(act["pattern"])
			kui := toInt(act["kui"])
			chiPtn := minInt(ptn) / 4
			if prev, exists := chiActions[chiPtn]; !exists {
				chiActions[chiPtn] = indexedFeat{idx: i, feat: e.Game.GetChiFeature(who, chiPtn, kui)}
			} else if containsAka(ptn) {
				prev.idx = i
				chiActions[chiPtn] = prev
			}
		case "kan":
			ptn := toIntSlice(act["pattern"])
			cand := mahjong.KanCandidate{Mode: ptn[0], Pattern: ptn[1], TileID: ptn[2]}
			kanActions = append(kanActions, indexedFeat{idx: i, feat: e.Game.GetKanFeature(who, cand)})
		}
	}

	if ponAction != nil {
		score := e.AIAgent.PonDecision(ponAction.feat, state)
		actionScores[ponAction.idx] = score
		if e.Debug {
			log.Println(mahjong.Yellow(fmt.Sprintf("「%s」「碰」行为意愿: %.3f", e.Clients[who].Username, score)))
		}
	}
	for _, ca := range chiActions {
		score := e.AIAgent.ChiDecision(ca.feat, state)
		actionScores[ca.idx] = score
		if e.Debug {
			log.Println(mahjong.Yellow(fmt.Sprintf("「%s」「吃」行为意愿: %.3f", e.Clients[who].Username, score)))
		}
	}
	for _, ka := range kanActions {
		score := e.AIAgent.KanDecision(ka.feat, state)
		actionScores[ka.idx] = score
		if e.Debug {
			log.Println(mahjong.Yellow(fmt.Sprintf("「%s」「杠」行为意愿: %.3f", e.Clients[who].Username, score)))
		}
	}

	if len(actionScores) > 0 {
		bestIdx := -1
		bestScore := -1.0
		for idx, sc := range actionScores {
			if sc > bestScore {
				bestScore = sc
				bestIdx = idx
			}
		}
		if bestScore < 0.5 {
			if !afterTsumo && !e.Fast && mrand.Float64() < 0.7 {
				sleepRandom1to2s()
			}
			return actions[0]
		}
		if !e.Fast {
			sleepRandom1to2s()
		}
		return actions[bestIdx]
	}
	return actions[0]
}

func (e *GameEnv) DiscardByAI(who int, tiles []int, banned []int) int {
	if !e.Fast {
		sleepRandom1to2s()
	}
	if len(banned) > 0 {
		banSet := make(map[int]bool, len(banned))
		for _, b := range banned {
			banSet[b] = true
		}
		filtered := make([]int, 0, len(tiles))
		for _, t := range tiles {
			if !banSet[t/4] {
				filtered = append(filtered, t)
			}
		}
		if len(filtered) > 0 {
			tiles = filtered
		}
	}
	state := e.Game.GetFeature(who)
	discard, conf := e.AIAgent.Discard(state, tiles)
	if e.Debug {
		log.Println(mahjong.Yellow(fmt.Sprintf("「%s」以置信度:%.3f 切出「%s」", e.Clients[who].Username, conf, mahjong.TenhouTileString(discard))))
	}
	return discard
}

func (e *GameEnv) fetchDecisionMessage(client *Client, actions []map[string]any, afterTsumo bool) map[string]any {
	if client.IsHuman() {
		msg := client.FetchMessage()
		if act, ok := msg["action"].(map[string]any); ok {
			return act
		}
	}
	return e.DecisionByAI(e.clientIndex(client), actions, afterTsumo)
}

func (e *GameEnv) fetchDiscardMessage(who int, client *Client, tiles []int, allTiles bool, banned []int) int {
	if client.IsHuman() {
		msg := client.FetchMessage()
		if tid, ok := msg["tile_id"]; ok {
			return toInt(tid)
		}
	}
	if allTiles {
		tiles = e.Game.Agents[who].SortedTiles()
	}
	return e.DiscardByAI(who, tiles, banned)
}

func containsAka(tiles []int) bool {
	for _, t := range tiles {
		if mahjong.IsAka(t) {
			return true
		}
	}
	return false
}

func minInt(s []int) int {
	m := s[0]
	for _, v := range s[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func (e *GameEnv) buildAgariAction(who, fromWho, tileID int, res mahjong.YakuScore, tsumo bool, handTiles []int, furo []mahjong.FuroEntry, tenhou bool) map[string]any {
	han := res.Han
	fu := res.Fu
	score := res.Score
	isYakuman := res.IsYakuman
	yakuman := append([]int(nil), res.Yakuman...)

	if tenhou {
		if isYakuman {
			han++
			if who == e.Game.Oya {
				for i, y := range yakuman {
					switch y {
					case mahjong.YakumanKokushimuso:
						yakuman[i] = mahjong.YakumanKokushiJusanmen
						han++
					case mahjong.YakumanChurenpoto:
						yakuman[i] = mahjong.YakumanChurenChumen
						han++
					case mahjong.YakumanSuanko:
						yakuman[i] = mahjong.YakumanSuankotanki
						han++
					}
				}
				yakuman = append(yakuman, mahjong.YakumanTenhou)
			} else {
				yakuman = append(yakuman, mahjong.YakumanChihou)
			}
			score += 8000
		} else {
			isYakuman = true
			if who == e.Game.Oya {
				yakuman = []int{mahjong.YakumanTenhou}
			} else {
				yakuman = []int{mahjong.YakumanChihou}
			}
			han = 1
			score = 8000
		}
	}

	var yakuField any
	var yakuNames []string
	if isYakuman {
		yakuField = yakuman
		yakuNames = mahjong.ParseYakumanNames(yakuman)
	} else {
		yakuField = res.RetMask
		yakuNames = mahjong.ParseYakuNames(res.RetMask, tsumo)
	}

	furoTiles := make([][]int, len(furo))
	for i, f := range furo {
		furoTiles[i] = f.Tiles
	}
	sortedHand := append([]int(nil), handTiles...)
	sort.Ints(sortedHand)

	return map[string]any{
		"type":      "agari",
		"who":       who,
		"from_who":  fromWho,
		"machi":     tileID,
		"yaku":      yakuField,
		"han":       han,
		"fu":        fu,
		"score":     score,
		"yaku_list": yakuNames,
		"hai":       sortedHand,
		"furo":      furoTiles,
	}
}

func (e *GameEnv) CheckDraw(who, tileID, where int) map[string]any {
	player := e.Game.Agents[who]
	conn := e.Clients[who]
	actions := []map[string]any{{"type": "pass"}}
	canAgari := false
	var agariRes mahjong.YakuScore
	tenhou := false

	if _, ok := player.Machi[tileID/4]; ok {
		tokusyu := 0
		if where == -1 {
			tokusyu = 1
		} else if e.Game.LeftNum == 0 {
			tokusyu = 3
		}
		agariRes = mahjong.EvaluateYaku(mahjong.YakuInput{
			HandTiles: player.SortedTiles(),
			Furo:      player.Furo,
			AgariHai:  tileID,
			Dora:      e.Game.Dora,
			UraDora:   e.Game.UraDora,
			Bahai:     e.Game.RoundWind,
			Menfon:    player.Menfon,
			Tsumo:     true,
			Riichi:    player.RiichiStatus,
			Ippatsu:   player.IppatsuStatus,
			Tokusyu:   tokusyu,
			HasAka:    e.HasAka,
		})
		if e.Game.FirstRound && player.IsAgari() {
			tenhou = true
			canAgari = true
			actions = append(actions, map[string]any{"type": "agari", "who": who, "from_who": who, "machi": tileID})
		} else if agariRes.Valid {
			canAgari = true
			actions = append(actions, map[string]any{"type": "agari", "who": who, "from_who": who, "machi": tileID})
		}
	}

	// Kyuushu kyuuhai (nine terminals/honors)
	if e.Game.FirstRound {
		yaochuu := make(map[int]bool)
		for id := range player.Tiles {
			t := id / 4
			if t >= 27 || t%9 == 0 || t%9 == 8 {
				yaochuu[t] = true
			}
		}
		if len(yaochuu) >= 9 {
			actions = append(actions, map[string]any{
				"type":               "ryuukyoku",
				"who":                who,
				"why":                "yao9",
				"kyuuhai_type_count": len(yaochuu),
			})
		}
	}

	// Riichi
	if e.Game.CanDeclareRiichi(who) {
		actions = append(actions, map[string]any{
			"type":          "riichi",
			"who":           who,
			"step":          1,
			"double_riichi": e.Game.FirstRound,
		})
	}

	// Ankan & Kakan
	_, ankanList := e.Game.CheckKan(who, tileID, 0)
	_, kakanList := e.Game.CheckKan(who, tileID, 2)
	for _, k := range append(ankanList, kakanList...) {
		actions = append(actions, map[string]any{
			"type":     "kan",
			"pattern":  []int{k.Mode, k.Pattern, k.TileID},
			"who":      who,
			"from_who": who,
		})
	}

	if len(actions) <= 1 {
		return nil
	}

	msg := map[string]any{"event": "decision", "actions": actions}
	e.SendObservers(who, msg)
	var chosen map[string]any
	if conn.IsHuman() {
		e.SendPersonal(conn, msg)
		chosen = e.fetchDecisionMessage(conn, actions, true)
	} else {
		chosen = e.DecisionByAI(who, actions, true)
	}

	if chosen["type"] == "agari" {
		return e.buildAgariAction(who, who, tileID, agariRes, true, player.SortedTiles(), player.Furo, tenhou)
	}
	if canAgari && player.RiichiStatus != 0 {
		player.RiichiFuriten = true
		e.Update("furiten", true, conn)
	}
	return chosen
}

func (e *GameEnv) CheckDiscard(who, fromWho int, isNextPlayer bool, tileID int, addKan bool) map[string]any {
	player := e.Game.Agents[who]
	conn := e.Clients[who]
	actions := []map[string]any{{"type": "pass", "who": who}}
	canAgari := false
	var agariRes mahjong.YakuScore
	var handWithTile []int

	if !player.Furiten() {
		if _, ok := player.Machi[tileID/4]; ok {
			tokusyu := 0
			if addKan {
				tokusyu = 2
			} else if e.Game.LeftNum == 0 {
				tokusyu = 3
			}
			handWithTile = append(player.SortedTiles(), tileID)
			agariRes = mahjong.EvaluateYaku(mahjong.YakuInput{
				HandTiles: handWithTile,
				Furo:      player.Furo,
				AgariHai:  tileID,
				Dora:      e.Game.Dora,
				UraDora:   e.Game.UraDora,
				Bahai:     e.Game.RoundWind,
				Menfon:    player.Menfon,
				Tsumo:     false,
				Riichi:    player.RiichiStatus,
				Ippatsu:   player.IppatsuStatus,
				Tokusyu:   tokusyu,
				HasAka:    e.HasAka,
			})
			if agariRes.Valid {
				canAgari = true
				actions = append(actions, map[string]any{"type": "agari", "who": who, "from_who": fromWho, "machi": tileID})
			} else {
				player.RoundFuriten = true
				e.Update("furiten", true, conn)
			}
		}
	}

	if !addKan {
		if isNextPlayer {
			if ok, patterns := e.Game.CheckChi(who, tileID); ok {
				for _, ptn := range patterns {
					for _, furo := range player.SearchFuro(0, ptn, tileID) {
						actions = append(actions, map[string]any{
							"type":     "chi",
							"who":      who,
							"from_who": fromWho,
							"pattern":  furo,
							"kui":      tileID,
						})
					}
				}
			}
		}
		if ok, ptn := e.Game.CheckPon(who, tileID); ok {
			for _, furo := range player.SearchFuro(1, ptn, tileID) {
				actions = append(actions, map[string]any{
					"type":     "pon",
					"who":      who,
					"from_who": fromWho,
					"pattern":  furo,
					"kui":      tileID,
				})
			}
		}
		if ok, kans := e.Game.CheckKan(who, tileID, 1); ok && len(kans) > 0 {
			k := kans[0]
			actions = append(actions, map[string]any{
				"type":     "kan",
				"who":      who,
				"from_who": fromWho,
				"pattern":  []int{k.Mode, k.Pattern, k.TileID},
				"kui":      tileID,
			})
		}
	}

	if len(actions) <= 1 {
		return nil
	}

	msg := map[string]any{"event": "decision", "actions": actions}
	e.SendObservers(who, msg)
	var chosen map[string]any
	if conn.IsHuman() {
		e.SendPersonal(conn, msg)
		chosen = e.fetchDecisionMessage(conn, actions, false)
	} else {
		chosen = e.DecisionByAI(who, actions, false)
	}

	if chosen["type"] == "agari" {
		return e.buildAgariAction(who, fromWho, tileID, agariRes, false, handWithTile, player.Furo, false)
	}
	if canAgari {
		if player.RiichiStatus != 0 {
			player.RiichiFuriten = true
		}
		player.RoundFuriten = true
		e.Update("furiten", true, conn)
	}
	return chosen
}

func (e *GameEnv) HandleDraw(who, where int) (int, map[string]any) {
	tileID := e.Game.Draw(who, -1, where)
	conn := e.Clients[who]

	msg := map[string]any{"event": "draw", "who": who, "tile_id": tileID, "where": where}
	if conn.IsHuman() {
		e.SendPersonal(conn, msg)
	}
	e.SendObservers(who, msg)
	e.SendMultiply(map[string]any{"event": "draw", "who": who, "where": where}, who, who)
	e.Update("left_num", e.Game.LeftNum, nil)

	action := e.CheckDraw(who, tileID, where)
	return tileID, action
}

func (e *GameEnv) randomDelay() {
	if !e.Fast && mrand.Float64() < 0.1 {
		sleepRandom1to2s()
	}
}

// HandleDiscard broadcasts a discard and concurrently gathers responses from the other 3 players.
// Returns either []map[string]any (agari list), map[string]any (pon/kan/chi), or nil.
func (e *GameEnv) HandleDiscard(who, tileID int, mode, afterTsumo, isRiichiTile bool) any {
	e.Game.Discard(who, tileID)
	conn := e.Clients[who]
	e.Update("furiten", e.Game.Agents[who].Furiten(), conn)
	e.Update("machi", nonNilInts(e.Game.Agents[who].SortedMachi()), conn)
	e.SendMultiply(map[string]any{
		"event":       "discard",
		"who":         who,
		"tile_id":     tileID,
		"mode":        mode,
		"after_tsumo": afterTsumo,
		"is_riichi":   isRiichiTile,
	}, who, -1)

	e.SendMultiply(map[string]any{"event": "wait", "message": "等待他人响应..."}, -1, -1)

	results := make([]map[string]any, 3)
	var wg sync.WaitGroup
	for i := 1; i <= 3; i++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			pos := (who + offset) % 4
			results[offset-1] = e.CheckDiscard(pos, who, offset == 1, tileID, false)
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.randomDelay()
	}()
	wg.Wait()

	var agariActions []map[string]any
	var ponKanAction map[string]any
	var chiAction map[string]any
	for _, act := range results {
		if act == nil {
			continue
		}
		switch act["type"] {
		case "agari":
			agariActions = append(agariActions, act)
		case "pon", "kan":
			ponKanAction = act
		case "chi":
			chiAction = act
		}
	}
	if len(agariActions) > 0 {
		return agariActions
	}
	if ponKanAction != nil {
		return ponKanAction
	}
	if chiAction != nil {
		return chiAction
	}
	if !e.Fast {
		time.Sleep(400 * time.Millisecond)
	}
	return nil
}

// HandleTsumoAction processes draw-phase actions (agari, riichi, kyuushu, ankan/kakan).
// Returns (tileID, result) where result is []map[string]any, map[string]any, or nil.
func (e *GameEnv) HandleTsumoAction(tileID int, action map[string]any) (int, any) {
	p := e.Game.Agents[e.CurrentPlayer]
	for action != nil {
		switch action["type"] {
		case "pass", "agari", "ryuukyoku":
			return tileID, action
		case "riichi":
			log.Println(mahjong.Blue(fmt.Sprintf("「%s」「立直」!", e.Clients[e.CurrentPlayer].Username)))
			p.DeclareRiichi = 1
			return tileID, action
		case "kan":
			e.Game.FirstRound = false
			for _, ag := range e.Game.Agents {
				ag.IppatsuStatus = 0
			}
			ptn := toIntSlice(action["pattern"])
			kanType, pattern, add := ptn[0], ptn[1], ptn[2]
			if kanType == 0 {
				kanTiles := p.SearchFuro(4, pattern, add)[0]
				e.Game.Kan(e.CurrentPlayer, kanTiles, -1, -1, e.CurrentPlayer, 0)
				log.Println(mahjong.Blue(fmt.Sprintf("「%s」暗杠「%s」", e.Clients[e.CurrentPlayer].Username, mahjong.FormatTiles(kanTiles))))
			} else {
				kanTiles := p.SearchFuro(2, pattern, add)[0]
				e.SendMultiply(map[string]any{"event": "addkan", "action": action}, -1, -1)

				// Check chankan (robbing a kan)
				chankanResults := make([]map[string]any, 3)
				var wg sync.WaitGroup
				for i := 1; i <= 3; i++ {
					wg.Add(1)
					go func(offset int) {
						defer wg.Done()
						pos := (e.CurrentPlayer + offset) % 4
						chankanResults[offset-1] = e.CheckDiscard(pos, e.CurrentPlayer, offset == 1, add, true)
					}(i)
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					e.randomDelay()
				}()
				wg.Wait()

				var agariActions []map[string]any
				for _, act := range chankanResults {
					if act != nil && act["type"] == "agari" {
						agariActions = append(agariActions, act)
					}
				}
				if len(agariActions) > 0 {
					return tileID, agariActions
				}
				e.Game.Kan(e.CurrentPlayer, kanTiles, add, -1, e.CurrentPlayer, 2)
				log.Println(mahjong.Blue(fmt.Sprintf("「%s」加杠「%s」", e.Clients[e.CurrentPlayer].Username, mahjong.FormatTiles(kanTiles))))
			}
			e.SendMultiply(map[string]any{"event": "kan", "action": action}, -1, -1)
			e.Game.NewDora(-1)
			e.Update("dora_indicator", nonNilInts(e.Game.DoraIndicator), nil)
			tileID, action = e.HandleDraw(e.CurrentPlayer, -1)
		default:
			return tileID, action
		}
	}
	return tileID, nil
}

func (e *GameEnv) SelectTile(client *Client, tiles any, banned []int, tsumo int, riichi, isRiichiTile bool) (int, bool) {
	if banned == nil {
		banned = []int{}
	}
	who := e.clientIndex(client)
	msg := map[string]any{
		"event":          "select_tile",
		"tiles":          tiles,
		"banned":         banned,
		"tsumo":          tsumo,
		"riichi":         riichi,
		"is_riichi_tile": isRiichiTile,
	}
	e.SendObservers(who, msg)

	allTiles := false
	var tileList []int
	if s, ok := tiles.(string); ok && s == "all" {
		allTiles = true
	} else {
		tileList = toIntSlice(tiles)
	}

	var chosen int
	if client.IsHuman() {
		e.SendPersonal(client, msg)
		chosen = e.fetchDiscardMessage(who, client, tileList, allTiles, banned)
	} else {
		if allTiles {
			tileList = e.Game.Agents[who].SortedTiles()
		}
		chosen = e.DiscardByAI(who, tileList, banned)
	}
	return chosen, chosen == tsumo
}

func (e *GameEnv) handleTsumoResult(res any, p *mahjong.Agent) (any, bool) {
	if res == nil {
		return nil, false
	}
	if list, ok := res.([]map[string]any); ok {
		if len(list) == 3 {
			e.SendMultiply(map[string]any{"event": "ryuukyoku", "why": "ron3", "action": list}, -1, -1)
			return map[string]any{"event": "ryuukyoku", "why": "ron3", "action": list}, true
		}
		e.SendMultiply(map[string]any{"event": "agari", "action": list}, -1, -1)
		return list, true
	}
	if m, ok := res.(map[string]any); ok {
		evType, _ := m["type"].(string)
		switch evType {
		case "agari":
			list := []map[string]any{m}
			e.SendMultiply(map[string]any{"event": "agari", "action": list}, -1, -1)
			return list, true
		case "ryuukyoku":
			e.SendMultiply(map[string]any{"event": "ryuukyoku", "why": "yao9", "who": m["who"], "hai": p.SortedTiles()}, -1, -1)
			return m, true
		case "pass":
			return nil, false
		default:
			e.SendMultiply(map[string]any{"event": evType, "action": m}, -1, -1)
		}
	}
	return nil, false
}

// GameLoop runs a single hand until agari or ryuukyoku.
func (e *GameEnv) GameLoop() any {
	e.CurrentPlayer = e.Game.Oya
	p := e.Game.Agents[e.CurrentPlayer]
	conn := e.Clients[e.CurrentPlayer]

	tileID, action := e.HandleDraw(e.CurrentPlayer, 0)
	tileID, res := e.HandleTsumoAction(tileID, action)
	if out, done := e.handleTsumoResult(res, p); done {
		return out
	}

	var banned []int
	afterTsumo := true

	for {
		isRiichiTile := p.DeclareRiichi != 0 && p.RiichiTile == -1
		var mode bool
		if p.RiichiStatus == 0 {
			if p.DeclareRiichi != 0 {
				riichiOpts := mahjong.CheckRiichi(p.HandTileCounter)
				optSet := make(map[int]bool, len(riichiOpts))
				for _, t := range riichiOpts {
					optSet[t] = true
				}
				var candidates []int
				for _, id := range p.SortedTiles() {
					if optSet[id/4] {
						candidates = append(candidates, id)
					}
				}
				tileID, mode = e.SelectTile(conn, candidates, nil, tileID, false, isRiichiTile)
			} else {
				tileID, mode = e.SelectTile(conn, "all", banned, tileID, false, isRiichiTile)
			}
		} else {
			tileID, mode = e.SelectTile(conn, []int{tileID}, nil, tileID, true, isRiichiTile)
		}

		if p.DeclareRiichi != 0 && p.RiichiTile == -1 {
			p.RiichiTile = tileID
		}
		banned = nil

		actions := e.HandleDiscard(e.CurrentPlayer, tileID, mode, afterTsumo, isRiichiTile)
		if !e.GameStart {
			return nil
		}

		if list, ok := actions.([]map[string]any); ok {
			if len(list) == 3 {
				e.SendMultiply(map[string]any{"event": "ryuukyoku", "why": "ron3", "action": list}, -1, -1)
				return map[string]any{"event": "ryuukyoku", "why": "ron3", "action": list}
			}
			e.SendMultiply(map[string]any{"event": "agari", "action": list}, -1, -1)
			return list
		}

		// Four winds draw (suufon renda)
		if e.Game.FirstRound && p.Menfon == 30 && len(p.DiscardTiles) > 0 && p.DiscardTiles[0]/4 >= 27 && p.DiscardTiles[0]/4 <= 30 {
			firstWind := p.DiscardTiles[0] / 4
			allSame := true
			for _, ag := range e.Game.Agents {
				if len(ag.DiscardTiles) == 0 || ag.DiscardTiles[0]/4 != firstWind {
					allSame = false
					break
				}
			}
			if allSame {
				e.SendMultiply(map[string]any{"event": "ryuukyoku", "why": "kaze4"}, -1, -1)
				return map[string]any{"type": "ryuukyoku", "why": "kaze4"}
			}
		}

		// Complete riichi declaration if no one won on the riichi discard
		if p.DeclareRiichi != 0 && p.RiichiStatus == 0 {
			e.Game.Riichi(e.CurrentPlayer, e.Game.FirstRound)
			e.SendMultiply(map[string]any{"event": "riichi", "action": map[string]any{"type": "riichi", "who": e.CurrentPlayer, "step": 2}}, -1, -1)
			allRiichi := true
			for _, ag := range e.Game.Agents {
				if ag.RiichiStatus == 0 {
					allRiichi = false
					break
				}
			}
			if allRiichi {
				e.SendMultiply(map[string]any{"event": "ryuukyoku", "why": "reach4"}, -1, -1)
				return map[string]any{"type": "ryuukyoku", "why": "reach4"}
			}
		}

		if p.Menfon == 30 {
			e.Game.FirstRound = false
		}

		if act, ok := actions.(map[string]any); ok && act != nil {
			if len(p.River) > 0 {
				p.River = p.River[:len(p.River)-1]
			}
			if tileID == p.RiichiTile {
				p.RiichiTile = -1
			}
			afterTsumo = false
			p.Nagashimangan = 0
			e.Game.FirstRound = false
			for _, ag := range e.Game.Agents {
				ag.IppatsuStatus = 0
			}

			playerID := toInt(act["who"])
			fromWho := toInt(act["from_who"])
			e.CurrentPlayer = playerID
			p = e.Game.Agents[e.CurrentPlayer]
			conn = e.Clients[e.CurrentPlayer]
			ptn := toIntSlice(act["pattern"])

			switch act["type"] {
			case "chi":
				chiPtn := minInt(ptn) / 4
				banned = append(banned, tileID/4)
				if tileID/4 == chiPtn && chiPtn%9 != 7 {
					banned = append(banned, chiPtn+3)
				} else if tileID/4 == chiPtn+2 && chiPtn%9 != 0 {
					banned = append(banned, chiPtn-1)
				}
				e.Game.Chi(playerID, ptn, tileID, fromWho)
				e.SendMultiply(map[string]any{"event": "chi", "action": act}, -1, -1)
				log.Println(mahjong.Blue(fmt.Sprintf("「%s」吃了「%s」", e.Clients[playerID].Username, mahjong.FormatTiles(ptn))))
			case "pon":
				banned = append(banned, tileID/4)
				e.Game.Pon(playerID, ptn, tileID, fromWho)
				e.SendMultiply(map[string]any{"event": "pon", "action": act}, -1, -1)
				log.Println(mahjong.Blue(fmt.Sprintf("「%s」碰了「%s」", e.Clients[playerID].Username, mahjong.FormatTiles(ptn))))
			case "kan":
				kanTiles := []int{ptn[1]*4, ptn[1]*4 + 1, ptn[1]*4 + 2, ptn[1]*4 + 3}
				e.Game.Kan(playerID, kanTiles, -1, tileID, fromWho, 1)
				e.SendMultiply(map[string]any{"event": "kan", "action": act}, -1, -1)
				e.Game.NewDora(-1)
				e.Update("dora_indicator", nonNilInts(e.Game.DoraIndicator), nil)
				log.Println(mahjong.Blue(fmt.Sprintf("「%s」杠了「%s」", e.Clients[playerID].Username, mahjong.FormatTiles(kanTiles))))

				tileID, action = e.HandleDraw(playerID, -1)
				tileID, res = e.HandleTsumoAction(tileID, action)
				if out, done := e.handleTsumoResult(res, p); done {
					return out
				}
				afterTsumo = true
			}
			continue
		}

		e.CurrentPlayer = (e.CurrentPlayer + 1) % 4
		p = e.Game.Agents[e.CurrentPlayer]
		conn = e.Clients[e.CurrentPlayer]

		// Four kans draw (suukaikan)
		totalKan := e.Game.KangNum[0] + e.Game.KangNum[1] + e.Game.KangNum[2] + e.Game.KangNum[3]
		if totalKan == 4 && e.Game.KangNum[0] != 4 && e.Game.KangNum[1] != 4 && e.Game.KangNum[2] != 4 && e.Game.KangNum[3] != 4 {
			e.SendMultiply(map[string]any{"event": "ryuukyoku", "why": "kan4"}, -1, -1)
			return map[string]any{"type": "ryuukyoku", "why": "kan4"}
		}

		// Exhaustive draw (yama_end)
		if e.Game.LeftNum == 0 {
			nagashi := []int{}
			for i := 0; i < 4; i++ {
				if e.Game.Agents[i].Nagashimangan != 0 {
					allYao := true
					for _, id := range e.Game.Agents[i].DiscardTiles {
						t := id / 4
						if !(t >= 27 || t%9 == 0 || t%9 == 8) {
							allYao = false
							break
						}
					}
					if allYao {
						nagashi = append(nagashi, i)
					}
				}
			}
			machiState := make(map[string][2][]int)
			for i := 0; i < 4; i++ {
				if len(e.Game.Agents[i].Machi) > 0 {
					machiState[fmt.Sprintf("%d", i)] = [2][]int{
						nonNilInts(e.Game.Agents[i].SortedTiles()),
						nonNilInts(e.Game.Agents[i].SortedMachi()),
					}
				}
			}
			e.SendMultiply(map[string]any{
				"event":         "ryuukyoku",
				"why":           "yama_end",
				"nagashimangan": nagashi,
				"machi_state":   machiState,
			}, -1, -1)
			return map[string]any{
				"type":          "ryuukyoku",
				"why":           "yama_end",
				"nagashimangan": nagashi,
				"machi_state":   machiState,
			}
		}

		tileID, action = e.HandleDraw(e.CurrentPlayer, 0)
		tileID, res = e.HandleTsumoAction(tileID, action)
		if out, done := e.handleTsumoResult(res, p); done {
			return out
		}
		p.IppatsuStatus = 0
		afterTsumo = true
	}
}

func (e *GameEnv) printAgariInfo(who, fromWho int, act map[string]any) {
	han := toInt(act["han"])
	fu := toInt(act["fu"])
	score := toInt(act["score"])
	yakuNames, _ := act["yaku_list"].([]string)
	var info string
	if who != fromWho {
		info = fmt.Sprintf("「%s」放铳！「%s」荣和！役种: %s->", e.Clients[fromWho].Username, e.Clients[who].Username, strings.Join(yakuNames, "、"))
	} else {
		info = fmt.Sprintf("「%s」自摸！役种: %s->", e.Clients[who].Username, strings.Join(yakuNames, "、"))
	}
	if _, isYm := act["yaku"].([]int); isYm {
		if han >= 2 {
			info += fmt.Sprintf("%d倍役满！", han)
		} else {
			info += "役满！"
		}
	} else {
		info += fmt.Sprintf("%d番(%d符)->基本点: %d", han, fu, score)
	}
	log.Println(mahjong.Cyan(info))
}

// GameUpdate applies round settlement scores and returns (gameOver, scoreDelta).
func (e *GameEnv) GameUpdate(res any) (bool, [4]int) {
	changeOya := true
	e.Honba = e.Game.Honba
	e.RiichiBa = e.Game.RiichiBa
	honba := e.Honba
	riichiBa := e.RiichiBa
	oya := e.Game.Oya
	var scoreDelta [4]int

	if list, ok := res.([]map[string]any); ok {
		firstWinner := toInt(list[0]["who"])
		for _, act := range list {
			who := toInt(act["who"])
			fromWho := toInt(act["from_who"])
			score := toInt(act["score"])
			if who == fromWho {
				if who == oya {
					sc := ((score * 2) + 90) / 100
					for i := 0; i < 4; i++ {
						if i != oya {
							e.Game.Agents[i].Score -= sc + honba
							scoreDelta[i] -= sc + honba
						}
					}
					e.Game.Agents[who].Score += sc*3 + honba*3
					scoreDelta[who] += sc*3 + honba*3
					changeOya = false
				} else {
					scOya := ((score * 2) + 90) / 100
					sc := (score + 90) / 100
					for i := 0; i < 4; i++ {
						switch i {
						case who:
							e.Game.Agents[i].Score += scOya + sc*2 + honba*3
							scoreDelta[i] += scOya + sc*2 + honba*3
						case oya:
							e.Game.Agents[i].Score -= scOya + honba
							scoreDelta[i] -= scOya + honba
						default:
							e.Game.Agents[i].Score -= sc + honba
							scoreDelta[i] -= sc + honba
						}
					}
				}
			} else {
				var sc int
				if who == oya {
					sc = ((score*6)+90)/100 + honba*3
					changeOya = false
				} else {
					sc = ((score*4)+90)/100 + honba*3
				}
				e.Game.Agents[fromWho].Score -= sc
				e.Game.Agents[who].Score += sc
				scoreDelta[fromWho] -= sc
				scoreDelta[who] += sc
			}
			e.printAgariInfo(who, fromWho, act)
		}
		if riichiBa > 0 {
			e.Game.Agents[firstWinner].Score += riichiBa * 10
			scoreDelta[firstWinner] += riichiBa * 10
		}
		e.RiichiBa = 0
		if !changeOya {
			e.Honba++
		} else {
			e.Honba = 0
		}
	} else if m, ok := res.(map[string]any); ok {
		why, _ := m["why"].(string)
		if why == "yama_end" {
			log.Println(mahjong.Cyan("荒牌流局"))
			nagashi := toIntSlice(m["nagashimangan"])
			machiState, _ := m["machi_state"].(map[string][2][]int)
			_, oyaTenpai := machiState[fmt.Sprintf("%d", oya)]
			changeOya = !oyaTenpai
			if len(nagashi) > 0 {
				for _, i := range nagashi {
					log.Println(mahjong.Cyan(fmt.Sprintf("「%s」流局满贯！", e.Clients[i].Username)))
					for j := 0; j < 4; j++ {
						if j == i {
							if j == oya {
								e.Game.Agents[j].Score += 120
								scoreDelta[j] += 120
							} else {
								e.Game.Agents[j].Score += 80
								scoreDelta[j] += 80
							}
						} else {
							if j == oya {
								e.Game.Agents[j].Score -= 40
								scoreDelta[j] -= 40
							} else {
								e.Game.Agents[j].Score -= 20
								scoreDelta[j] -= 20
							}
						}
					}
				}
			} else if len(machiState) >= 1 && len(machiState) < 4 {
				scoreGet := 30 / len(machiState)
				scoreGive := 30 / (4 - len(machiState))
				for i := 0; i < 4; i++ {
					if _, ok := machiState[fmt.Sprintf("%d", i)]; ok {
						e.Game.Agents[i].Score += scoreGet
						scoreDelta[i] += scoreGet
					} else {
						e.Game.Agents[i].Score -= scoreGive
						scoreDelta[i] -= scoreGive
					}
				}
			}
		} else {
			log.Println(mahjong.Cyan("流局: " + why))
			changeOya = false
		}
		e.Honba++
	}

	if changeOya {
		e.Round++
	}

	minScore := e.Game.Agents[0].Score
	maxScore := e.Game.Agents[0].Score
	for i := 1; i < 4; i++ {
		if e.Game.Agents[i].Score < minScore {
			minScore = e.Game.Agents[i].Score
		}
		if e.Game.Agents[i].Score > maxScore {
			maxScore = e.Game.Agents[i].Score
		}
	}
	if minScore*100 < e.MinScore {
		return true, scoreDelta
	}
	if e.Round > 11 {
		return true, scoreDelta
	}
	if e.Round > 7 || (e.Round == 7 && !changeOya) {
		if maxScore < 300 {
			return false, scoreDelta
		}
		if changeOya {
			if e.RiichiBa > 0 {
				winner := e.Game.GetRank()[0].Seat
				e.Game.Agents[winner].Score += e.RiichiBa * 10
				e.RiichiBa = 0
			}
			return true, scoreDelta
		}
		winner := e.Game.GetRank()[0].Seat
		return winner == oya, scoreDelta
	}
	return false, scoreDelta
}
