package main

import (
	"flag"
	"fmt"
	"os"

	"ezgrs/quinteto/server/internal/adapters"
)

func main() {
	path := flag.String("catalog", "../content/catalog.json", "arquivo do catálogo")
	release := flag.Bool("release", false, "validar os requisitos de lançamento")
	flag.Parse()
	catalog, err := adapters.LoadCatalog(*path)
	if err == nil && *release {
		err = catalog.ValidateRelease()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	first, last, daily, themes, clues := catalog.Summary()
	fmt.Printf("Catálogo válido. %d desafios entre %s e %s. Treino com %d pistas em %d temas.\n", daily, first, last, clues, themes)
}
