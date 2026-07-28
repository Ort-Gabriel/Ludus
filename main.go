// Command ludus é o aplicativo de chaveamento de torneios.
//
//	go run .                  # abre o app com o banco no storage privado
//	go run . -seed 3          # popula o histórico com torneios de exemplo
//	go run . -db ./teste.db   # usa um banco específico
package main

import (
	"flag"
	"fmt"
	"os"

	// Registra os formatos de chaveamento disponíveis. É o único ponto do app
	// que conhece a lista; a UI descobre tudo pelo registro em bracket.
	_ "ludus/internal/formats"

	"ludus/internal/ui"
)

func main() {
	opcoes := lerOpcoes(os.Args)

	if err := ui.Run(opcoes); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

// lerOpcoes interpreta os argumentos sem nunca derrubar o processo.
//
// O flag.Parse padrão encerra o programa ao encontrar algo inesperado. No
// Android os argumentos vêm do sistema e não há terminal para ler a mensagem —
// o app simplesmente não abriria. Aqui um argumento estranho é ignorado e o
// aplicativo sobe com os padrões.
func lerOpcoes(args []string) ui.Options {
	fs := flag.NewFlagSet("ludus", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	dbPath := fs.String("db", "", "caminho do banco (vazio = storage privado do app)")
	seed := fs.Int("seed", 0, "cria N torneios de exemplo na abertura (desenvolvimento)")

	if len(args) > 1 {
		if err := fs.Parse(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "argumentos ignorados:", err)
		}
	}
	return ui.Options{DBPath: *dbPath, Seed: *seed}
}
