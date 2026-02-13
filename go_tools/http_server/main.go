package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type parsedCandidate struct {
	Hero       string  `json:"hero"`
	FinalScore float64 `json:"final_score"`
	AvgScore   float64 `json:"avg_score"`
	Coverage   int     `json:"coverage"`
	EnemyCount int     `json:"enemy_count"`
	Position   string  `json:"position"`
	Confidence float64 `json:"confidence"`
	Games      int     `json:"games"`
}

type oneHeroRequest struct {
	Hero string `json:"hero"`
	Pos  string `json:"pos"`
	Top  int    `json:"top"`
}

type teamRequest struct {
	Heroes []string `json:"heroes"`
	Pos    string   `json:"pos"`
	Top    int      `json:"top"`
}

type apiResponse struct {
	OK    bool              `json:"ok"`
	Items []parsedCandidate `json:"items,omitempty"`
	Error string            `json:"error,omitempty"`
	Raw   string            `json:"raw,omitempty"`
}

var lineRe = regexp.MustCompile(`^\s*\d+\)\s+([a-z0-9_]+)\s+final=([0-9.]+)\s+avg=([0-9.]+)\s+cover=(\d+)/(\d+)\s+pos=([a-z0-9]+)\s+conf=([0-9.]+)\s+games=(\d+)`)

func main() {
	rootDir, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/heroes-index", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, apiResponse{OK: false, Error: "method not allowed"})
			return
		}
		indexPath := filepath.Join(rootDir, "data", "heroes_index.json")
		data, err := os.ReadFile(indexPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, apiResponse{OK: false, Error: fmt.Sprintf("read heroes index: %v", err)})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/one-vs-one", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, apiResponse{OK: false, Error: "method not allowed"})
			return
		}
		var req oneHeroRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "invalid json"})
			return
		}
		hero := strings.TrimSpace(req.Hero)
		if hero == "" {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "hero is required"})
			return
		}
		pos := strings.TrimSpace(req.Pos)
		if pos == "" {
			pos = "any"
		}
		top := req.Top
		if top <= 0 {
			top = 10
		}

		out, err := runGoCommand(
			rootDir,
			"./go_tools/single_vs_one",
			"--vs", hero,
			"--pos", pos,
			"--top", strconv.Itoa(top),
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: err.Error(), Raw: out})
			return
		}
		items := parseCandidates(out)
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Items: items, Raw: out})
	})

	mux.HandleFunc("/api/one-vs-all", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, apiResponse{OK: false, Error: "method not allowed"})
			return
		}
		var req teamRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "invalid json"})
			return
		}
		if len(req.Heroes) == 0 {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "heroes list is required"})
			return
		}
		trimmed := make([]string, 0, len(req.Heroes))
		for _, h := range req.Heroes {
			h = strings.TrimSpace(h)
			if h != "" {
				trimmed = append(trimmed, h)
			}
		}
		if len(trimmed) == 0 {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "heroes list is empty"})
			return
		}
		if len(trimmed) > 5 {
			trimmed = trimmed[:5]
		}
		pos := strings.TrimSpace(req.Pos)
		if pos == "" {
			pos = "any"
		}
		enemyCSV := strings.Join(trimmed, ",")

		out, err := runGoCommand(
			rootDir,
			"./go_tools/team_vs_five_onepick",
			"--enemy", enemyCSV,
			"--pos", pos,
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: err.Error(), Raw: out})
			return
		}
		items := parseCandidates(out)
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Items: items, Raw: out})
	})

	mux.HandleFunc("/api/team-vs-five", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, apiResponse{OK: false, Error: "method not allowed"})
			return
		}
		var req teamRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "invalid json"})
			return
		}
		if len(req.Heroes) == 0 {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "heroes list is required"})
			return
		}
		trimmed := make([]string, 0, len(req.Heroes))
		for _, h := range req.Heroes {
			h = strings.TrimSpace(h)
			if h != "" {
				trimmed = append(trimmed, h)
			}
		}
		if len(trimmed) == 0 {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "heroes list is empty"})
			return
		}
		if len(trimmed) > 5 {
			trimmed = trimmed[:5]
		}
		pos := strings.TrimSpace(req.Pos)
		if pos == "" {
			pos = "any"
		}
		top := req.Top
		if top <= 0 {
			top = 5
		}

		enemyCSV := strings.Join(trimmed, ",")
		out, err := runGoCommand(
			rootDir,
			"./go_tools/team_vs_five",
			"--enemy", enemyCSV,
			"--pos", pos,
			"--top", strconv.Itoa(top),
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: err.Error(), Raw: out})
			return
		}
		items := parseCandidates(out)
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Items: items, Raw: out})
	})

	webDir := filepath.Join(rootDir, "web")
	fileServer := http.FileServer(http.Dir(webDir))
	mux.Handle("/", fileServer)

	addr := ":8080"
	fmt.Printf("Web server started on http://localhost%s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		panic(err)
	}
}

func runGoCommand(rootDir string, pkg string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmdArgs := []string{"run", pkg}
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.CommandContext(ctx, "go", cmdArgs...)
	cmd.Dir = rootDir
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("%s", text)
	}
	return text, nil
}

func parseCandidates(stdout string) []parsedCandidate {
	lines := strings.Split(stdout, "\n")
	items := make([]parsedCandidate, 0, len(lines))
	for _, line := range lines {
		m := lineRe.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) != 9 {
			continue
		}
		final, _ := strconv.ParseFloat(m[2], 64)
		avg, _ := strconv.ParseFloat(m[3], 64)
		cover, _ := strconv.Atoi(m[4])
		enemyCount, _ := strconv.Atoi(m[5])
		conf, _ := strconv.ParseFloat(m[7], 64)
		games, _ := strconv.Atoi(m[8])
		items = append(items, parsedCandidate{
			Hero:       m[1],
			FinalScore: final,
			AvgScore:   avg,
			Coverage:   cover,
			EnemyCount: enemyCount,
			Position:   m[6],
			Confidence: conf,
			Games:      games,
		})
	}
	return items
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
