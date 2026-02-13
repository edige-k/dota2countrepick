package main

import (
	"dota2/go_tools/engine"
	"flag"
	"fmt"
	"os"
)

func main() {
	dataPath := flag.String("data", "/home/user/Desktop/projects/pet/dota2/data/heroes.json", "Path to heroes.json")
	vsHero := flag.String("vs", "", "Enemy hero key (kebab-case supported, e.g. storm-spirit)")
	pos := flag.String("pos", "any", "Required position: any|pos1|pos2|pos3|pos4|pos5")
	top := flag.Int("top", 10, "How many candidates to print")
	flag.Parse()

	if *vsHero == "" {
		fmt.Fprintln(os.Stderr, "error: --vs is required")
		os.Exit(2)
	}
	if err := engine.ValidatePosition(*pos); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	ds, err := engine.LoadHeroesDataset(*dataPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	results, err := engine.TopSingleCounters(ds, *vsHero, *pos, *top)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if len(results) == 0 {
		fmt.Println("No candidates found with current filters.")
		return
	}

	fmt.Printf("Single enemy: %s, position filter: %s\n", *vsHero, engine.NormalizePosition(*pos))
	for i, c := range results {
		fmt.Println(engine.FormatCandidateLine(i, c))
	}
}
