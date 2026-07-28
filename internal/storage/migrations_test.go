package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"ludus/internal/model"
)

// A migration 0002 é a primeira a rodar sobre bancos que já existem em aparelho,
// com torneios reais dentro. Este teste monta um banco exatamente como a versão
// anterior o deixava, aplica a atualização e confere que nada se perdeu.
//
// Fica no pacote storage (e não no _test externo) porque precisa aplicar apenas
// a migration 0001, o que exige acesso ao runner interno.

func TestMigrationSobreBancoDaVersaoAnterior(t *testing.T) {
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "antigo.db")

	criarBancoNaVersao1(t, caminho)

	// abrir com o código novo precisa aplicar a 0002 sozinho
	db, err := Open(caminho)
	if err != nil {
		t.Fatalf("Open sobre banco antigo: %v", err)
	}
	defer db.Close()

	if v := versaoDoEsquema(t, db); v != 2 {
		t.Fatalf("versão do esquema = %d, esperado 2", v)
	}

	// ---- o torneio precisa estar inteiro ----
	tour, err := db.Load(ctx, 1)
	if err != nil {
		t.Fatalf("Load após a migration: %v", err)
	}

	if tour.Name != "Copa Antiga" || tour.FormatID != "single_elimination" {
		t.Errorf("cabeçalho perdido: %+v", tour)
	}
	if tour.Status != model.StatusInProgress || tour.CurrentRound != 1 {
		t.Errorf("estado perdido: status %q, rodada %d", tour.Status, tour.CurrentRound)
	}
	if !tour.Options.Bool("third_place", false) {
		t.Errorf("as opções não sobreviveram: %+v", tour.Options)
	}
	if len(tour.Participants) != 4 {
		t.Fatalf("%d participantes após a migration, esperado 4", len(tour.Participants))
	}
	if len(tour.Rounds) != 2 {
		t.Fatalf("%d rodadas após a migration, esperado 2", len(tour.Rounds))
	}

	confrontos := 0
	for _, r := range tour.Rounds {
		for _, m := range r.Matches {
			confrontos++
			// a coluna nova precisa nascer vazia, sem quebrar nada
			if m.Section != "" {
				t.Errorf("confronto %d veio com seção %q, esperado vazia", m.ID, m.Section)
			}
		}
	}
	if confrontos != 3 {
		t.Fatalf("%d confrontos após a migration, esperado 3", confrontos)
	}

	// o placar lançado antes da atualização continua lá
	primeiro := tour.Rounds[0].Matches[0]
	if primeiro.Score1 != 2 || primeiro.Score2 != 1 || primeiro.Status != model.MatchDone {
		t.Errorf("o resultado antigo se perdeu: %+v", primeiro)
	}
	if primeiro.WinnerID == nil || *primeiro.WinnerID != 1 {
		t.Errorf("o vencedor antigo se perdeu: %+v", primeiro.WinnerID)
	}
	// e a ligação de perdedor da disputa de 3º lugar também
	if primeiro.LoserTo == nil || primeiro.LoserTo.Round != 2 {
		t.Errorf("a ligação LoserTo se perdeu: %+v", primeiro.LoserTo)
	}

	// ---- o total de rodadas continua sendo contado, sem planned_rounds ----
	if tour.PlannedRounds != 0 {
		t.Errorf("PlannedRounds = %d, esperado 0 num torneio anterior à coluna", tour.PlannedRounds)
	}
	lista, err := db.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 || lista[0].TotalRounds != 2 {
		t.Fatalf("histórico = %+v, esperado 2 rodadas contadas", lista)
	}

	// ---- e gravar por cima já usa as colunas novas ----
	tour.PlannedRounds = 2
	tour.Rounds[1].Matches[0].Section = "Decisão do título"
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save após a migration: %v", err)
	}

	relido, err := db.Load(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if relido.PlannedRounds != 2 {
		t.Errorf("PlannedRounds = %d após gravar, esperado 2", relido.PlannedRounds)
	}
	if s := relido.Rounds[1].Matches[0].Section; s != "Decisão do título" {
		t.Errorf("seção = %q após gravar", s)
	}
}

// Reaplicar a atualização num banco já atualizado não pode fazer nada.
func TestMigrationNaoReaplicada(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "novo.db")

	db, err := Open(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if v := versaoDoEsquema(t, db); v != 2 {
		t.Fatalf("versão = %d", v)
	}
	db.Close()

	// um segundo ALTER TABLE na mesma coluna daria erro; abrir de novo tem que
	// simplesmente não fazer nada
	db2, err := Open(caminho)
	if err != nil {
		t.Fatalf("reabrir banco já atualizado: %v", err)
	}
	defer db2.Close()

	if v := versaoDoEsquema(t, db2); v != 2 {
		t.Errorf("versão = %d após reabrir, esperado 2", v)
	}
}

// ---------------------------------------------------------------- auxiliares

func versaoDoEsquema(t *testing.T, db *DB) int {
	t.Helper()
	var v int
	if err := db.sql.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// criarBancoNaVersao1 monta um banco com apenas a migration inicial aplicada e
// dados gravados como a versão anterior os gravava: sem section e sem
// planned_rounds.
func criarBancoNaVersao1(t *testing.T, caminho string) {
	t.Helper()

	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(caminho)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()

	var inicial migration
	migs, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migs {
		if m.version == 1 {
			inicial = m
		}
	}
	if inicial.sql == "" {
		t.Fatal("migration 0001 não encontrada")
	}

	agora := formatTime(time.Now().UTC())
	comandos := []struct {
		sql  string
		args []any
	}{
		{`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`, nil},
		{inicial.sql, nil},
		{`INSERT INTO schema_migrations (version, name, applied_at) VALUES (1, ?, ?)`, []any{inicial.name, agora}},

		{`INSERT INTO tournaments (id, name, format_id, options_json, status, current_round, champion_id, created_at, finished_at)
		  VALUES (1, 'Copa Antiga', 'single_elimination', '{"third_place":true}', 'in_progress', 1, NULL, ?, NULL)`, []any{agora}},

		{`INSERT INTO participants (id, tournament_id, name, nickname, seed, status, eliminated_in_round) VALUES
		  (1, 1, 'Alice', '', 1, 'active', 0),
		  (2, 1, 'Bruno', '', 2, 'eliminated', 1),
		  (3, 1, 'Carla', '', 3, 'active', 0),
		  (4, 1, 'Diego', '', 4, 'active', 0)`, nil},

		{`INSERT INTO rounds (id, tournament_id, number, label, status) VALUES
		  (1, 1, 1, 'Semifinal', 'open'),
		  (2, 1, 2, 'Final', 'pending')`, nil},

		// um confronto encerrado, um pendente e a disputa de 3º lugar,
		// com as ligações de vencedor e perdedor preenchidas
		{`INSERT INTO matches (id, round_id, slot_index, kind, status, p1_id, p2_id, score1, score2,
		                        winner_id, loser_id,
		                        winner_to_round, winner_to_slot, winner_to_pos,
		                        loser_to_round, loser_to_slot, loser_to_pos) VALUES
		  (1, 1, 0, 'normal', 'done',  1, 2, 2, 1, 1, 2, 2, 0, 1, 2, 1, 1),
		  (2, 1, 1, 'normal', 'ready', 3, 4, 0, 0, NULL, NULL, 2, 0, 2, 2, 1, 2),
		  (3, 2, 1, 'third_place', 'waiting', NULL, NULL, 0, 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)`, nil},
	}

	for i, c := range comandos {
		if _, err := raw.Exec(c.sql, c.args...); err != nil {
			t.Fatalf("montando o banco antigo (comando %d): %v", i, err)
		}
	}
}
