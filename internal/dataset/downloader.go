package dataset

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/115.0.0.0 Safari/537.36"

var (
	sccRegex  = regexp.MustCompile(`scc\d+\.html\.gz`)
	hrefRegex = regexp.MustCompile(`<a href="([^"]+)">`)
	goRegex   = regexp.MustCompile(`<GO type="(\d+)"`)
)

func httpGet(client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Host", "tenhou.net")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}

// DownloadLogs fetches recent 7-day Tenhou game log indices into logDir.
func DownloadLogs(logDir string, workers int) error {
	if workers <= 0 {
		workers = 8
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return err
	}
	client := &http.Client{}
	body, err := httpGet(client, "https://tenhou.net/sc/raw/list.cgi")
	if err != nil {
		return fmt.Errorf("fetch list.cgi: %w", err)
	}

	existing := make(map[string]bool)
	if entries, err := os.ReadDir(logDir); err == nil {
		for _, e := range entries {
			name := strings.TrimSuffix(e.Name(), ".txt")
			existing[name] = true
		}
	}

	seen := make(map[string]bool)
	var todo []string
	for _, match := range sccRegex.FindAllString(string(body), -1) {
		base := strings.TrimSuffix(match, ".html.gz")
		if !existing[base] && !seen[base] {
			seen[base] = true
			todo = append(todo, base)
		}
	}
	fmt.Printf("Found %d new logs\n", len(todo))

	ch := make(chan string, len(todo))
	for _, name := range todo {
		ch <- name
	}
	close(ch)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := &http.Client{}
			for filename := range ch {
				url := fmt.Sprintf("https://tenhou.net/sc/raw/dat/%s.html.gz", filename)
				raw, err := httpGet(c, url)
				if err != nil {
					continue
				}
				gr, err := gzip.NewReader(strings.NewReader(string(raw)))
				if err != nil {
					continue
				}
				decoded, err := io.ReadAll(gr)
				_ = gr.Close()
				if err != nil {
					continue
				}
				outPath := filepath.Join(logDir, filename+".txt")
				if err := os.WriteFile(outPath, decoded, 0o644); err == nil {
					fmt.Printf("Downloaded %s.txt\n", filename)
				}
			}
		}()
	}
	wg.Wait()
	return nil
}

// DownloadData parses Phoenix-table (四鳳) links from logDir and downloads XML replays into dataDir.
func DownloadData(logDir, dataDir string, workers int) error {
	if workers <= 0 {
		workers = 8
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}

	existing := make(map[string]bool)
	if entries, err := os.ReadDir(dataDir); err == nil {
		for _, e := range entries {
			id := strings.TrimSuffix(e.Name(), ".xml")
			existing[id] = true
		}
	}

	logEntries, err := os.ReadDir(logDir)
	if err != nil {
		return fmt.Errorf("read log dir %s: %w", logDir, err)
	}

	linkSet := make(map[string]bool)
	var todo []string
	for _, entry := range logEntries {
		if entry.IsDir() {
			continue
		}
		f, err := os.Open(filepath.Join(logDir, entry.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if !strings.Contains(line, "四鳳") {
				continue
			}
			m := hrefRegex.FindStringSubmatch(line)
			if len(m) < 2 {
				continue
			}
			link := strings.Replace(m[1], "?log=", "log/?", 1)
			parts := strings.SplitN(link, "?", 2)
			if len(parts) < 2 {
				continue
			}
			id := parts[1]
			if !existing[id] && !linkSet[link] {
				linkSet[link] = true
				todo = append(todo, link)
			}
		}
		_ = f.Close()
	}
	fmt.Printf("Found %d new Phoenix-table replays\n", len(todo))

	ch := make(chan string, len(todo))
	for _, u := range todo {
		ch <- u
	}
	close(ch)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := &http.Client{}
			for u := range ch {
				parts := strings.SplitN(u, "?", 2)
				if len(parts) < 2 {
					continue
				}
				fileName := parts[1] + ".xml"
				raw, err := httpGet(c, u)
				if err != nil {
					continue
				}
				m := goRegex.FindSubmatch(raw)
				if len(m) < 2 {
					continue
				}
				gameType, err := strconv.Atoi(string(m[1]))
				if err != nil {
					continue
				}
				// Filter out 3-player, no-aka, no-kuitan games
				if gameType&0x10 != 0 || gameType&0x04 != 0 || gameType&0x02 != 0 {
					continue
				}
				outPath := filepath.Join(dataDir, fileName)
				if err := os.WriteFile(outPath, raw, 0o644); err == nil {
					fmt.Printf("Downloaded %s\n", fileName)
				}
			}
		}()
	}
	wg.Wait()
	return nil
}
