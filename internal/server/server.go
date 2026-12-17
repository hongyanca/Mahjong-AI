package server

import (
	"encoding/json"
	"fmt"
	"log"
	mrand "math/rand"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hongyanca/Mahjong-AI/internal/ai"
	"github.com/hongyanca/Mahjong-AI/internal/mahjong"
)

// Config holds server network and game options.
type Config struct {
	Host         string
	TCPPort      int
	WSPort       int
	HTTPPort     int
	WebDir       string
	AICount      int
	MinScore     int
	Fast         bool
	AllowObserve bool
	Debug        bool
	AIConfig     ai.Config
}

// Server hosts TCP, WebSocket, and HTTP static file endpoints for Mahjong-AI.
type Server struct {
	cfg      Config
	env      *GameEnv
	upgrader websocket.Upgrader
}

func New(cfg Config) *Server {
	env := NewGameEnv(true, cfg.AICount, cfg.MinScore, cfg.Fast, cfg.AllowObserve, cfg.Debug, cfg.AIConfig)
	return &Server{
		cfg: cfg,
		env: env,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) Close() {
	if s.env != nil && s.env.AIAgent != nil {
		s.env.AIAgent.Close()
	}
}

func (s *Server) handleTransport(t Transport) {
	line, err := t.ReadLine()
	if err != nil {
		_ = t.Close()
		return
	}
	var joinMsg map[string]any
	if err := json.Unmarshal(line, &joinMsg); err != nil {
		_ = t.Close()
		return
	}
	username, _ := joinMsg["username"].(string)
	observe, _ := joinMsg["observe"].(bool)

	ok, client := s.env.PlayerJoin(t, username, observe)
	if !ok {
		_ = t.Close()
		return
	}
	s.handleClient(client)
}

func (s *Server) handleClient(client *Client) {
	defer s.env.PlayerDisconnect(client)
	for {
		line, err := client.ReadLine()
		if err != nil || len(line) == 0 {
			client.PutMessage(map[string]any{"event": "quit"})
			return
		}
		var data map[string]any
		if err := json.Unmarshal(line, &data); err != nil {
			continue
		}
		if s.cfg.Debug {
			log.Println(mahjong.Yellow(fmt.Sprintf("Recv (%s): %v", client.Username, data)))
		}
		event, _ := data["event"].(string)
		switch event {
		case "quit":
			client.PutMessage(data)
			return
		case "discard", "decision", "ready":
			client.PutMessage(data)
		case "change_ob":
			if target, ok := data["username"].(string); ok {
				s.env.ChangeObserver(client, target)
			}
		}
	}
}

func (s *Server) startTCP() error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.TCPPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen tcp %s: %w", addr, err)
	}
	log.Println(mahjong.Red(fmt.Sprintf("TCP server running at %s with %d AI...", addr, s.cfg.AICount)))
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				continue
			}
			go s.handleTransport(NewTCPTransport(conn))
		}
	}()
	return nil
}

func (s *Server) startWS() error {
	if s.cfg.WSPort <= 0 {
		return nil
	}
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.WSPort)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		wsConn, err := s.upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("WebSocket upgrade failed: %v", err)
			return
		}
		go s.handleTransport(NewWSTransport(wsConn))
	})
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen ws %s: %w", addr, err)
	}
	log.Println(mahjong.Green(fmt.Sprintf("WebSocket server running at ws://%s", addr)))
	go func() {
		if err := http.Serve(ln, mux); err != nil {
			log.Printf("WebSocket server error: %v", err)
		}
	}()
	return nil
}

func (s *Server) startHTTP() error {
	if s.cfg.HTTPPort <= 0 || s.cfg.WebDir == "" {
		return nil
	}
	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.HTTPPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen http %s: %w", addr, err)
	}
	fs := http.FileServer(http.Dir(s.cfg.WebDir))
	log.Println(mahjong.Green(fmt.Sprintf("Web client HTTP server running at http://127.0.0.1:%d/ (dir: %s)", s.cfg.HTTPPort, s.cfg.WebDir)))
	go func() {
		if err := http.Serve(ln, fs); err != nil {
			log.Printf("HTTP server error: %v", err)
		}
	}()
	return nil
}

func (s *Server) waitReady(allHuman []*Client, aiOnlySleep time.Duration) {
	if len(allHuman) > 0 {
		var wg sync.WaitGroup
		for _, c := range allHuman {
			wg.Add(1)
			go func(cl *Client) {
				defer wg.Done()
				msg := cl.FetchMessage()
				if msg["event"] == "ready" {
					log.Printf("%s is ready", cl.Username)
				}
			}(c)
		}
		wg.Wait()
	} else if !s.env.Fast {
		time.Sleep(aiOnlySleep)
	}
}

func (s *Server) humanClients() []*Client {
	var out []*Client
	for _, c := range s.env.Clients {
		if c.IsHuman() {
			out = append(out, c)
		}
	}
	return out
}

func (s *Server) runGameMainLoop() {
	s.env.mu.Lock()
	s.env.GameStart = true
	mrand.Shuffle(len(s.env.Clients), func(i, j int) {
		s.env.Clients[i], s.env.Clients[j] = s.env.Clients[j], s.env.Clients[i]
	})
	s.env.mu.Unlock()

	winds := [4]string{"東", "南", "西", "北"}

	for s.env.GameStart {
		s.env.Start()
		s.env.SendAllGameInfo(nil)

		wind := winds[(s.env.Round/4)%4]
		windRound := s.env.Round%4 + 1
		log.Println(mahjong.Green(fmt.Sprintf("%s%d局 - %d本场------场供: %d", wind, windRound, s.env.Honba, s.env.RiichiBa*1000)))

		res := s.env.GameLoop()
		if res == nil {
			log.Println(mahjong.Yellow("游戏中断..."))
			break
		}

		gameOver, scoreDelta := s.env.GameUpdate(res)
		if !s.env.Fast {
			time.Sleep(2 * time.Second)
		}
		s.env.SendMultiply(map[string]any{
			"event":    "settlement",
			"res":      res,
			"score":    scoreDelta[:],
			"ura_dora": nonNilInts(s.env.Game.UraDoraIndicator),
		}, -1, -1)

		s.waitReady(s.humanClients(), 15*time.Second)
		log.Println(mahjong.Green("Continue..."))

		if gameOver {
			log.Println(mahjong.Green("游戏结束！"))
			for _, r := range s.env.Game.GetRank() {
				log.Println(mahjong.Green(fmt.Sprintf("「%s」积分「%d」", s.env.Clients[r.Seat].Username, r.Score*100)))
			}
			s.env.GameStart = false
			if !s.env.Fast {
				time.Sleep(100 * time.Millisecond)
			}
			s.env.SendPlayerScore()
			s.waitReady(s.humanClients(), 10*time.Second)
			s.env.SendMultiply(map[string]any{"event": "end", "message": "游戏结束！请重新加入房间～"}, -1, -1)
			if !s.env.Fast {
				time.Sleep(100 * time.Millisecond)
			}
			for _, c := range s.env.Clients {
				c.Close()
			}
			s.env.Reset()
			break
		}
	}
}

// Run starts all network listeners and blocks in the matchmaking loop.
func (s *Server) Run() error {
	if err := s.startTCP(); err != nil {
		return err
	}
	if err := s.startWS(); err != nil {
		return err
	}
	if err := s.startHTTP(); err != nil {
		return err
	}
	for {
		s.env.mu.RLock()
		ready := len(s.env.Clients) == 4 && !s.env.GameStart
		s.env.mu.RUnlock()
		if ready {
			s.runGameMainLoop()
		}
		time.Sleep(100 * time.Millisecond)
	}
}
