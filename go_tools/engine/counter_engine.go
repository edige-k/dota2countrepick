package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

type CounterEntry struct {
	Hero    string  `json:"hero"`
	Score   float64 `json:"score"`
	Games   int     `json:"games"`
	Winrate float64 `json:"winrate"`
}

type HeroGame struct {
	Start int `json:"start"`
	Mid   int `json:"mid"`
	Late  int `json:"late"`
}

type HeroProfile struct {
	Position string         `json:"position"`
	Counters []CounterEntry `json:"counters"`
	Game     HeroGame       `json:"game"`
}

type HeroesDataset struct {
	Heroes map[string]HeroProfile
	alias  map[string]string
}

type CandidateScore struct {
	Hero          string
	FinalScore    float64
	AvgScore      float64
	Coverage      int
	EnemyCount    int
	GamesSum      int
	Confidence    float64
	Position      string
	PhaseStrength float64
}

func LoadHeroesDataset(path string) (*HeroesDataset, error) {
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read data file: %w", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rawBytes, &raw); err != nil {
		return nil, fmt.Errorf("parse heroes json: %w", err)
	}

	heroes := make(map[string]HeroProfile, len(raw))
	for key, payload := range raw {
		if key == "__meta" {
			continue
		}
		var profile HeroProfile
		if err := json.Unmarshal(payload, &profile); err != nil {
			continue
		}
		heroes[key] = profile
	}

	ds := &HeroesDataset{
		Heroes: heroes,
		alias:  make(map[string]string, len(heroes)*4),
	}
	ds.buildAliases()
	return ds, nil
}

func (d *HeroesDataset) buildAliases() {
	for key := range d.Heroes {
		k := strings.ToLower(strings.TrimSpace(key))
		kebab := strings.ReplaceAll(k, "_", "-")
		flat := strings.ReplaceAll(kebab, "-", "")

		d.alias[k] = key
		d.alias[kebab] = key
		d.alias[flat] = key
	}
}

func normalizeInputKey(in string) string {
	x := strings.ToLower(strings.TrimSpace(in))
	x = strings.ReplaceAll(x, " ", "-")
	x = strings.ReplaceAll(x, "_", "-")
	x = strings.Trim(x, "-")
	return x
}

func (d *HeroesDataset) ResolveHeroKey(input string) (string, error) {
	norm := normalizeInputKey(input)
	if norm == "" {
		return "", fmt.Errorf("empty hero key")
	}
	if key, ok := d.alias[norm]; ok {
		return key, nil
	}
	flat := strings.ReplaceAll(norm, "-", "")
	if key, ok := d.alias[flat]; ok {
		return key, nil
	}
	return "", fmt.Errorf("hero key not found: %s", input)
}

func NormalizePosition(pos string) string {
	p := strings.ToLower(strings.TrimSpace(pos))
	p = strings.ReplaceAll(p, " ", "")
	switch p {
	case "", "any", "all":
		return "any"
	case "mid", "pos2":
		return "pos2"
	case "safe", "carry", "pos1":
		return "pos1"
	case "offlane", "off", "pos3":
		return "pos3"
	case "roam", "soft", "softsupport", "support4", "pos4":
		return "pos4"
	case "hardsupport", "support5", "sup5", "pos5":
		return "pos5"
	default:
		return p
	}
}

func ValidatePosition(pos string) error {
	p := NormalizePosition(pos)
	switch p {
	case "any", "pos1", "pos2", "pos3", "pos4", "pos5":
		return nil
	default:
		return fmt.Errorf("invalid position %q; allowed: any,pos1,pos2,pos3,pos4,pos5", pos)
	}
}

func positionMatches(required, heroPosition string) bool {
	r := NormalizePosition(required)
	if r == "any" {
		return true
	}
	return NormalizePosition(heroPosition) == r
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func phaseStrength(game HeroGame) float64 {
	avg := float64(game.Start+game.Mid+game.Late) / 30.0
	return clamp01(avg)
}

func confidenceByGames(games int) float64 {
	return clamp01(float64(games) / 1000.0)
}

func sortCandidates(items []CandidateScore) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].FinalScore == items[j].FinalScore {
			if items[i].Coverage == items[j].Coverage {
				return items[i].GamesSum > items[j].GamesSum
			}
			return items[i].Coverage > items[j].Coverage
		}
		return items[i].FinalScore > items[j].FinalScore
	})
}

func TopSingleCounters(ds *HeroesDataset, vsHero, requiredPos string, top int) ([]CandidateScore, error) {
	enemyKey, err := ds.ResolveHeroKey(vsHero)
	if err != nil {
		return nil, err
	}
	enemyProfile, ok := ds.Heroes[enemyKey]
	if !ok {
		return nil, fmt.Errorf("hero profile missing: %s", enemyKey)
	}

	out := make([]CandidateScore, 0, len(enemyProfile.Counters))
	for _, ctr := range enemyProfile.Counters {
		candidateProfile, ok := ds.Heroes[ctr.Hero]
		if !ok {
			continue
		}
		if !positionMatches(requiredPos, candidateProfile.Position) {
			continue
		}

		phase := phaseStrength(candidateProfile.Game)
		conf := confidenceByGames(ctr.Games)
		final := clamp01(ctr.Score*0.80 + conf*0.15 + phase*0.05)

		out = append(out, CandidateScore{
			Hero:          ctr.Hero,
			FinalScore:    final,
			AvgScore:      ctr.Score,
			Coverage:      1,
			EnemyCount:    1,
			GamesSum:      ctr.Games,
			Confidence:    conf,
			Position:      candidateProfile.Position,
			PhaseStrength: phase,
		})
	}

	sortCandidates(out)
	if top > 0 && len(out) > top {
		out = out[:top]
	}
	return out, nil
}

func ParseEnemyListCSV(csv string) []string {
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func ParseEnemyList(args []string) []string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		for _, item := range ParseEnemyListCSV(arg) {
			out = append(out, item)
		}
	}
	return out
}

func AggregateVsEnemyTeam(ds *HeroesDataset, enemyInputs []string, requiredPos string, top int) ([]CandidateScore, error) {
	enemyKeys := make([]string, 0, len(enemyInputs))
	for _, e := range enemyInputs {
		key, err := ds.ResolveHeroKey(e)
		if err != nil {
			return nil, err
		}
		enemyKeys = append(enemyKeys, key)
	}
	if len(enemyKeys) == 0 {
		return nil, fmt.Errorf("enemy list is empty")
	}

	type agg struct {
		scoreSum float64
		gamesSum int
		coverage int
	}
	acc := make(map[string]*agg)
	enemyCount := len(enemyKeys)
	for _, enemyKey := range enemyKeys {
		enemyProfile, ok := ds.Heroes[enemyKey]
		if !ok {
			continue
		}
		for _, ctr := range enemyProfile.Counters {
			candidateProfile, ok := ds.Heroes[ctr.Hero]
			if !ok {
				continue
			}
			if !positionMatches(requiredPos, candidateProfile.Position) {
				continue
			}
			a := acc[ctr.Hero]
			if a == nil {
				a = &agg{}
				acc[ctr.Hero] = a
			}
			a.scoreSum += ctr.Score
			a.gamesSum += ctr.Games
			a.coverage++
		}
	}

	out := make([]CandidateScore, 0, len(acc))
	for heroKey, a := range acc {
		p := ds.Heroes[heroKey]
		avg := a.scoreSum / float64(enemyCount)
		covRatio := float64(a.coverage) / float64(enemyCount)
		conf := confidenceByGames(int(math.Round(float64(a.gamesSum) / float64(a.coverage))))
		phase := phaseStrength(p.Game)
		final := clamp01(avg*0.70 + covRatio*0.20 + conf*0.05 + phase*0.05)

		out = append(out, CandidateScore{
			Hero:          heroKey,
			FinalScore:    final,
			AvgScore:      avg,
			Coverage:      a.coverage,
			EnemyCount:    enemyCount,
			GamesSum:      a.gamesSum,
			Confidence:    conf,
			Position:      p.Position,
			PhaseStrength: phase,
		})
	}

	sortCandidates(out)
	if top > 0 && len(out) > top {
		out = out[:top]
	}
	return out, nil
}

func FormatCandidateLine(i int, c CandidateScore) string {
	return fmt.Sprintf(
		"%2d) %-24s final=%.4f avg=%.4f cover=%d/%d pos=%s conf=%.3f games=%d",
		i+1, c.Hero, c.FinalScore, c.AvgScore, c.Coverage, c.EnemyCount, c.Position, c.Confidence, c.GamesSum,
	)
}
