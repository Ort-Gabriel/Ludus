package main

import "testing"

// No Android os argumentos vêm do sistema e não há terminal para ler mensagem
// de erro: um argumento inesperado não pode impedir o aplicativo de abrir.
func TestLerOpcoes(t *testing.T) {
	casos := []struct {
		nome string
		args []string
		db   string
		seed int
	}{
		{"sem argumentos", []string{"ludus"}, "", 0},
		{"banco informado", []string{"ludus", "-db", "/tmp/x.db"}, "/tmp/x.db", 0},
		{"semente informada", []string{"ludus", "-seed", "3"}, "", 3},
		{"os dois", []string{"ludus", "-db", "a.db", "-seed", "2"}, "a.db", 2},
		{"argumento desconhecido", []string{"ludus", "-naoexiste"}, "", 0},
		{"lixo do sistema", []string{"/data/app/com.gabort.ludus/base.apk"}, "", 0},
		{"valor inválido", []string{"ludus", "-seed", "abc"}, "", 0},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			// não pode entrar em panic nem chamar os.Exit
			got := lerOpcoes(c.args)
			if got.DBPath != c.db {
				t.Errorf("DBPath = %q, esperado %q", got.DBPath, c.db)
			}
			if got.Seed != c.seed {
				t.Errorf("Seed = %d, esperado %d", got.Seed, c.seed)
			}
		})
	}
}
