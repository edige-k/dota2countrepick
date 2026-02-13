package main

import (
	"dota2/go_tools/engine"
	"flag"
	"fmt"
	"os"
)

func main() {
	dataPath := flag.String("data", "/home/user/Desktop/projects/pet/dota2/data/heroes.json", "Path to heroes.json")
	pos := flag.String("pos", "any", "Required position: any|pos1|pos2|pos3|pos4|pos5")
	enemyCSV := flag.String("enemy", "", "Comma-separated enemy heroes, kebab-case supported")
	flag.Parse()

	enemyList := engine.ParseEnemyList(append([]string{*enemyCSV}, flag.Args()...))
	if len(enemyList) == 0 {
		fmt.Fprintln(os.Stderr, "error: provide enemy heroes via --enemy or trailing args")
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

	results, err := engine.AggregateVsEnemyTeam(ds, enemyList, *pos, 1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if len(results) == 0 {
		fmt.Println("No candidates found with current filters.")
		return
	}

	best := results[0]
	fmt.Printf("Best one pick vs %v (pos=%s):\n", enemyList, engine.NormalizePosition(*pos))
	fmt.Println(engine.FormatCandidateLine(0, best))
}
