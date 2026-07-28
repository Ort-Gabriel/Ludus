package storage_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/groupknockout"
	"ludus/internal/bracket/roundrobin"
	"ludus/internal/bracket/singleelim"
	"ludus/internal/bracket/swiss"
	"ludus/internal/model"
	"ludus/internal/storage"
)

// ---------------------------------------------------------------- helpers

func openAt(t *testing.T, path string) *storage.DB {
	t.Helper()
	db, err := storage.Open(path)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func openTemp(t *testing.T) (*storage.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "torneio.db")
	return openAt(t, path), path
}

func participants(n int) []*model.Participant {
	out := make([]*model.Participant, n)
	for i := range out {
		out[i] = &model.Participant{Name: fmt.Sprintf("Jogador %d", i+1), Status: model.ParticipantActive}
	}
	return out
}

// criarTorneio reproduz exatamente a sequência que o service vai usar na etapa 3:
// grava o torneio para os participantes ganharem ID, monta o chaveamento com
// esses IDs e grava de novo.
func criarTorneio(t *testing.T, db *storage.DB, nome string, n int, opts model.Options) *model.Tournament {
	t.Helper()
	ctx := context.Background()

	tour := &model.Tournament{
		Name:         nome,
		FormatID:     singleelim.FormatID,
		Options:      opts,
		Status:       model.StatusDraft,
		Participants: participants(n),
	}
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}
	for _, p := range tour.Participants {
		if p.ID == 0 {
			t.Fatal("participante ficou sem ID após o Save")
		}
	}

	rounds, err := singleelim.New().Build(bracket.Setup{
		Options:      opts,
		Participants: tour.Participants,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	tour.Rounds = rounds
	tour.Status = model.StatusInProgress
	tour.CurrentRound = 1

	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save do chaveamento: %v", err)
	}
	return tour
}

// conferirIguais compara a estrutura relevante de dois torneios.
func conferirIguais(t *testing.T, esperado, obtido *model.Tournament) {
	t.Helper()

	if obtido.ID != esperado.ID || obtido.Name != esperado.Name ||
		obtido.FormatID != esperado.FormatID || obtido.Status != esperado.Status ||
		obtido.CurrentRound != esperado.CurrentRound {
		t.Fatalf("cabeçalho divergente:\n esperado %+v\n obtido   %+v", esperado, obtido)
	}
	if len(obtido.Participants) != len(esperado.Participants) {
		t.Fatalf("participantes = %d, esperado %d", len(obtido.Participants), len(esperado.Participants))
	}
	for _, ep := range esperado.Participants {
		op := obtido.Participant(ep.ID)
		if op == nil {
			t.Fatalf("participante %d sumiu", ep.ID)
		}
		if op.Name != ep.Name || op.Seed != ep.Seed || op.Status != ep.Status ||
			op.EliminatedInRound != ep.EliminatedInRound {
			t.Errorf("participante %d divergente:\n esperado %+v\n obtido   %+v", ep.ID, ep, op)
		}
	}
	if len(obtido.Rounds) != len(esperado.Rounds) {
		t.Fatalf("rodadas = %d, esperado %d", len(obtido.Rounds), len(esperado.Rounds))
	}
	for i, er := range esperado.Rounds {
		or := obtido.Rounds[i]
		if or.ID != er.ID || or.Number != er.Number || or.Label != er.Label || or.Status != er.Status {
			t.Errorf("rodada %d divergente:\n esperado %+v\n obtido   %+v", er.Number, er, or)
		}
		if len(or.Matches) != len(er.Matches) {
			t.Fatalf("rodada %d: confrontos = %d, esperado %d", er.Number, len(or.Matches), len(er.Matches))
		}
		for j, em := range er.Matches {
			conferirConfronto(t, er.Number, em, or.Matches[j])
		}
	}
}

func conferirConfronto(t *testing.T, rodada int, esperado, obtido *model.Match) {
	t.Helper()
	ctx := fmt.Sprintf("rodada %d slot %d", rodada, esperado.SlotIndex)

	if obtido.ID != esperado.ID || obtido.SlotIndex != esperado.SlotIndex ||
		obtido.Kind != esperado.Kind || obtido.Status != esperado.Status ||
		obtido.Score1 != esperado.Score1 || obtido.Score2 != esperado.Score2 {
		t.Errorf("%s divergente:\n esperado %+v\n obtido   %+v", ctx, esperado, obtido)
	}
	conferirID(t, ctx+" p1", esperado.P1ID, obtido.P1ID)
	conferirID(t, ctx+" p2", esperado.P2ID, obtido.P2ID)
	conferirID(t, ctx+" vencedor", esperado.WinnerID, obtido.WinnerID)
	conferirID(t, ctx+" perdedor", esperado.LoserID, obtido.LoserID)
	conferirLink(t, ctx+" WinnerTo", esperado.WinnerTo, obtido.WinnerTo)
	conferirLink(t, ctx+" LoserTo", esperado.LoserTo, obtido.LoserTo)
}

func conferirID(t *testing.T, ctx string, esperado, obtido *int64) {
	t.Helper()
	switch {
	case esperado == nil && obtido == nil:
	case esperado == nil || obtido == nil:
		t.Errorf("%s: esperado %v, obtido %v", ctx, esperado, obtido)
	case *esperado != *obtido:
		t.Errorf("%s: esperado %d, obtido %d", ctx, *esperado, *obtido)
	}
}

func conferirLink(t *testing.T, ctx string, esperado, obtido *model.Link) {
	t.Helper()
	switch {
	case esperado == nil && obtido == nil:
	case esperado == nil || obtido == nil:
		t.Errorf("%s: esperado %v, obtido %v", ctx, esperado, obtido)
	case *esperado != *obtido:
		t.Errorf("%s: esperado %+v, obtido %+v", ctx, *esperado, *obtido)
	}
}

// ---------------------------------------------------------------- migrations

func TestOpenAplicaMigrationsEEIdempotente(t *testing.T) {
	_, path := openTemp(t)

	// reabrir o mesmo arquivo não pode falhar nem reaplicar nada
	db2 := openAt(t, path)

	ok, err := db2.ForeignKeysEnabled(context.Background())
	if err != nil {
		t.Fatalf("consultando PRAGMA foreign_keys: %v", err)
	}
	if !ok {
		t.Fatal("foreign keys desligadas — a exclusão em cascata não funcionaria")
	}
}

func TestOpenCriaDiretorioInexistente(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "dir", "torneio.db")
	openAt(t, path)
}

// ---------------------------------------------------------------- round-trip

func TestSaveELoadPreservamOChaveamento(t *testing.T) {
	for _, n := range []int{2, 3, 5, 8, 12} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			db, _ := openTemp(t)
			original := criarTorneio(t, db, "Copa Teste", n, model.Options{})

			lido, err := db.Load(context.Background(), original.ID)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			conferirIguais(t, original, lido)
		})
	}
}

func TestOpcoesDoFormatoPersistem(t *testing.T) {
	db, _ := openTemp(t)
	opts := model.Options{singleelim.OptThirdPlace: true}
	original := criarTorneio(t, db, "Com 3º lugar", 8, opts)

	lido, err := db.Load(context.Background(), original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !lido.Options.Bool(singleelim.OptThirdPlace, false) {
		t.Fatalf("opção third_place não sobreviveu: %+v", lido.Options)
	}

	last := lido.Rounds[len(lido.Rounds)-1]
	if len(last.Matches) != 2 {
		t.Fatalf("última rodada com %d confrontos, esperado 2 (final + 3º lugar)", len(last.Matches))
	}
	if tp := last.MatchAtSlot(1); tp == nil || tp.Kind != model.MatchThirdPlace {
		t.Error("o confronto de 3º lugar não foi recuperado do banco")
	}
	// as ligações de perdedor da semifinal precisam ter voltado
	semi := lido.Rounds[len(lido.Rounds)-2]
	for _, m := range semi.Matches {
		if m.LoserTo == nil {
			t.Errorf("semifinal slot %d perdeu o LoserTo na ida ao banco", m.SlotIndex)
		}
	}
}

// TestRetomarTorneioAposFecharOApp é o teste que sustenta o requisito de
// "retomar um torneio em andamento": o banco é fechado e reaberto entre as
// rodadas, como acontece quando o usuário fecha o aplicativo.
func TestRetomarTorneioAposFecharOApp(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "torneio.db")
	e := singleelim.New()

	db := openAt(t, path)
	tour := criarTorneio(t, db, "Copa da Retomada", 5, model.Options{})
	id := tour.ID
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	for volta := 0; ; volta++ {
		if volta > 8 {
			t.Fatal("o torneio não terminou")
		}

		db := openAt(t, path)
		carregado, err := db.Load(ctx, id)
		if err != nil {
			t.Fatalf("Load na volta %d: %v", volta, err)
		}
		if carregado.Status == model.StatusFinished {
			if carregado.ChampionID == nil {
				t.Fatal("torneio finalizado sem campeão gravado")
			}
			if len(carregado.ActiveParticipants()) != 1 {
				t.Fatalf("participantes ativos = %d, esperado 1", len(carregado.ActiveParticipants()))
			}
			return
		}

		cur := carregado.CurrentRoundObj()
		if cur == nil {
			t.Fatalf("rodada corrente %d não veio do banco", carregado.CurrentRound)
		}
		for _, m := range cur.Matches {
			if m.Status == model.MatchDone {
				continue
			}
			if err := e.ApplyResult(carregado, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatalf("ApplyResult (rodada %d, slot %d): %v", cur.Number, m.SlotIndex, err)
			}
		}
		if err := e.AdvanceRound(carregado); err != nil {
			t.Fatalf("AdvanceRound na volta %d: %v", volta, err)
		}
		if err := db.Save(ctx, carregado); err != nil {
			t.Fatalf("Save na volta %d: %v", volta, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResultadoAtualizaSemDuplicarLinhas(t *testing.T) {
	ctx := context.Background()
	db, _ := openTemp(t)
	e := singleelim.New()

	tour := criarTorneio(t, db, "Copa Idempotente", 4, model.Options{})
	confrontosAntes := contarConfrontos(t, db, tour.ID)

	m := tour.Rounds[0].Matches[0]
	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 3, Wins2: 1}); err != nil {
		t.Fatal(err)
	}
	// salvar várias vezes não pode inserir nada novo
	for i := 0; i < 3; i++ {
		if err := db.Save(ctx, tour); err != nil {
			t.Fatal(err)
		}
	}
	if depois := contarConfrontos(t, db, tour.ID); depois != confrontosAntes {
		t.Fatalf("confrontos = %d após salvar 3x, esperado %d", depois, confrontosAntes)
	}

	lido, err := db.Load(ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	lm, _ := lido.FindMatch(m.ID)
	if lm.Score1 != 3 || lm.Score2 != 1 || lm.Status != model.MatchDone {
		t.Fatalf("placar não persistiu: %+v", lm)
	}
	if lm.WinnerID == nil || *lm.WinnerID != *m.WinnerID {
		t.Error("vencedor não persistiu")
	}
	// o perdedor precisa ter voltado como eliminado
	perdedor := lido.Participant(*m.LoserID)
	if perdedor.Status != model.ParticipantEliminated || perdedor.EliminatedInRound != 1 {
		t.Errorf("eliminação não persistiu: %+v", perdedor)
	}
}

func contarConfrontos(t *testing.T, db *storage.DB, tournamentID int64) int {
	t.Helper()
	tour, err := db.Load(context.Background(), tournamentID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range tour.Rounds {
		n += len(r.Matches)
	}
	return n
}

// O repositório não conhece formato nenhum. Este teste grava e recupera um
// torneio por pontos — com empate e com folga, coisas que o Mata-Mata nunca
// produz — sem que uma linha de storage tenha mudado para isso.
func TestPersisteFormatoPorPontos(t *testing.T) {
	ctx := context.Background()
	db, _ := openTemp(t)

	opts := model.Options{
		roundrobin.OptPointsWin: 2,
		roundrobin.OptTiebreak:  roundrobin.DesempateConfronto,
	}
	tour := &model.Tournament{
		Name:         "Copa por pontos",
		FormatID:     roundrobin.FormatID,
		Options:      opts,
		Status:       model.StatusDraft,
		Participants: participants(5),
	}
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}

	rounds, err := roundrobin.New().Build(bracket.Setup{
		Options:      opts,
		Participants: tour.Participants,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	tour.Rounds = rounds
	tour.Status = model.StatusInProgress
	tour.CurrentRound = 1
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save do chaveamento: %v", err)
	}

	// lança um empate: resultado que o Mata-Mata recusaria
	var confronto *model.Match
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind != model.MatchBye {
			confronto = m
			break
		}
	}
	if confronto == nil {
		t.Fatal("nenhum confronto real na primeira rodada")
	}
	if err := roundrobin.New().ApplyResult(tour, confronto.ID, model.Score{Wins1: 1, Wins2: 1}); err != nil {
		t.Fatalf("ApplyResult: %v", err)
	}
	if err := db.Save(ctx, tour); err != nil {
		t.Fatal(err)
	}

	lido, err := db.Load(ctx, tour.ID)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	conferirIguais(t, tour, lido)

	// o empate volta encerrado e sem vencedor
	lm, _ := lido.FindMatch(confronto.ID)
	if lm.Status != model.MatchDone || lm.Score1 != 1 || lm.Score2 != 1 {
		t.Errorf("o empate não persistiu: %+v", lm)
	}
	if lm.WinnerID != nil || lm.LoserID != nil {
		t.Error("o empate voltou do banco com vencedor ou perdedor")
	}

	// a folga volta como confronto encerrado, de um participante só e sem vencedor
	folgas := 0
	for _, m := range lido.Rounds[0].Matches {
		if m.Kind != model.MatchBye {
			continue
		}
		folgas++
		if m.Status != model.MatchDone || m.P2ID != nil || m.WinnerID != nil {
			t.Errorf("a folga voltou errada do banco: %+v", m)
		}
	}
	if folgas != 1 {
		t.Errorf("%d folgas recuperadas, esperado 1", folgas)
	}

	// e as opções do formato sobreviveram ao JSON
	if lido.Options.Int(roundrobin.OptPointsWin, 0) != 2 {
		t.Errorf("pontos por vitória = %d", lido.Options.Int(roundrobin.OptPointsWin, 0))
	}
	if lido.Options.String(roundrobin.OptTiebreak, "") != roundrobin.DesempateConfronto {
		t.Errorf("critério de desempate = %q", lido.Options.String(roundrobin.OptTiebreak, ""))
	}
}

// O suíço cria rodadas DURANTE o torneio: só dá para saber os pares da rodada
// seguinte depois que a atual termina.
//
// Gravar rodadas que aparecem depois da criação é capacidade prevista desde a
// etapa 2 — o Save insere o que chega com id zero — mas até aqui nenhum formato
// real havia exercitado isso. O banco é fechado e reaberto entre as rodadas,
// como acontece quando o organizador fecha o aplicativo.
func TestPersisteRodadasCriadasDuranteOTorneio(t *testing.T) {
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "torneio.db")
	e := swiss.New()

	db := openAt(t, caminho)
	tour := &model.Tournament{
		Name:         "Copa Suíça",
		FormatID:     swiss.FormatID,
		Options:      model.Options{},
		Status:       model.StatusDraft,
		Participants: participants(6),
	}
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}

	rounds, err := e.Build(bracket.Setup{
		Options:      tour.Options,
		Participants: tour.Participants,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	tour.Rounds = rounds
	tour.Status = model.StatusInProgress
	tour.CurrentRound = 1
	if err := db.Save(ctx, tour); err != nil {
		t.Fatal(err)
	}
	id := tour.ID

	// no início existe uma única rodada gravada
	if lido, err := db.Load(ctx, id); err != nil {
		t.Fatal(err)
	} else if len(lido.Rounds) != 1 {
		t.Fatalf("%d rodadas no banco logo após a criação, esperado 1", len(lido.Rounds))
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	rodadasEsperadas := 3 // 6 participantes → ceil(log2 6)
	for volta := 0; ; volta++ {
		if volta > 8 {
			t.Fatal("o torneio não terminou")
		}

		db := openAt(t, caminho)
		carregado, err := db.Load(ctx, id)
		if err != nil {
			t.Fatalf("Load na volta %d: %v", volta, err)
		}
		if carregado.Status == model.StatusFinished {
			if len(carregado.Rounds) != rodadasEsperadas {
				t.Fatalf("%d rodadas no banco ao final, esperado %d", len(carregado.Rounds), rodadasEsperadas)
			}
			conferirRodadasIntegras(t, carregado)
			return
		}

		for _, m := range carregado.CurrentRoundObj().Matches {
			if m.Status == model.MatchDone {
				continue
			}
			if err := e.ApplyResult(carregado, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatalf("ApplyResult na volta %d: %v", volta, err)
			}
		}
		if err := e.AdvanceRound(carregado); err != nil {
			t.Fatalf("AdvanceRound na volta %d: %v", volta, err)
		}

		// A rodada recém-criada chega aqui com id zero — é isso que o Save
		// precisa saber inserir.
		if err := db.Save(ctx, carregado); err != nil {
			t.Fatalf("Save na volta %d: %v", volta, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// conferirRodadasIntegras garante que as rodadas nascidas no meio do torneio
// voltaram do banco numeradas, sem duplicata e com os confrontos completos.
func conferirRodadasIntegras(t *testing.T, tour *model.Tournament) {
	t.Helper()

	idsRodada := map[int64]bool{}
	idsConfronto := map[int64]bool{}

	for i, r := range tour.Rounds {
		if r.Number != i+1 {
			t.Errorf("rodada na posição %d veio numerada como %d", i+1, r.Number)
		}
		if r.ID == 0 || idsRodada[r.ID] {
			t.Errorf("rodada %d com id inválido ou repetido: %d", r.Number, r.ID)
		}
		idsRodada[r.ID] = true

		if len(r.Matches) == 0 {
			t.Errorf("rodada %d voltou sem confrontos", r.Number)
		}
		for _, m := range r.Matches {
			if m.ID == 0 || idsConfronto[m.ID] {
				t.Errorf("confronto com id inválido ou repetido na rodada %d: %d", r.Number, m.ID)
			}
			idsConfronto[m.ID] = true

			if m.RoundID != r.ID {
				t.Errorf("confronto %d aponta para a rodada %d, esperado %d", m.ID, m.RoundID, r.ID)
			}
			if m.Status != model.MatchDone {
				t.Errorf("confronto %d da rodada %d voltou sem resultado", m.ID, r.Number)
			}
			// o bye do suíço volta com vencedor; os demais, com os dois lados
			if m.Kind == model.MatchBye {
				if m.WinnerID == nil {
					t.Errorf("o bye da rodada %d perdeu o vencedor na ida ao banco", r.Number)
				}
			} else if !m.HasBothPlayers() {
				t.Errorf("confronto %d voltou sem os dois participantes", m.ID)
			}
		}
	}
}

// ---------------------------------------------------------------- histórico

func TestListMontaOHistorico(t *testing.T) {
	ctx := context.Background()
	db, _ := openTemp(t)
	e := singleelim.New()

	criarTorneio(t, db, "Em andamento", 8, model.Options{})

	terminado := criarTorneio(t, db, "Terminado", 4, model.Options{})
	for terminado.Status != model.StatusFinished {
		cur := terminado.CurrentRoundObj()
		for _, m := range cur.Matches {
			if m.Status != model.MatchDone {
				if err := e.ApplyResult(terminado, m.ID, model.Score{Wins1: 2, Wins2: 0}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := e.AdvanceRound(terminado); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Save(ctx, terminado); err != nil {
		t.Fatal(err)
	}

	lista, err := db.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("histórico com %d torneios, esperado 2", len(lista))
	}

	porNome := map[string]storage.Summary{}
	for _, s := range lista {
		porNome[s.Name] = s
	}

	andamento := porNome["Em andamento"]
	if andamento.Status != model.StatusInProgress || andamento.Participants != 8 ||
		andamento.TotalRounds != 3 || andamento.CurrentRound != 1 {
		t.Errorf("resumo do torneio em andamento incorreto: %+v", andamento)
	}
	if andamento.ChampionName != "" {
		t.Errorf("torneio em andamento não deveria ter campeão: %q", andamento.ChampionName)
	}
	if andamento.FormatID != singleelim.FormatID {
		t.Errorf("format_id = %q", andamento.FormatID)
	}

	fim := porNome["Terminado"]
	if fim.Status != model.StatusFinished {
		t.Errorf("status do torneio terminado = %q, esperado %q", fim.Status, model.StatusFinished)
	}
	// FinishedAt continua nulo de propósito: quem carimba a data é o service,
	// para que o motor de chaveamento permaneça independente do relógio.
	if fim.FinishedAt != nil {
		t.Errorf("FinishedAt = %v, esperado nulo (quem carimba é o service)", fim.FinishedAt)
	}
	if fim.ChampionName == "" {
		t.Error("torneio terminado deveria trazer o nome do campeão no resumo")
	}
	esperado := terminado.DisplayOf(terminado.ChampionID)
	if fim.ChampionName != esperado {
		t.Errorf("campeão = %q, esperado %q", fim.ChampionName, esperado)
	}
}

func TestListVazio(t *testing.T) {
	db, _ := openTemp(t)
	lista, err := db.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 0 {
		t.Fatalf("histórico deveria estar vazio, veio com %d", len(lista))
	}
}

// ---------------------------------------------------------------- exclusão

func TestDeleteApagaEmCascata(t *testing.T) {
	ctx := context.Background()
	db, _ := openTemp(t)

	alvo := criarTorneio(t, db, "Para excluir", 8, model.Options{})
	manter := criarTorneio(t, db, "Para manter", 4, model.Options{})

	if err := db.Delete(ctx, alvo.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := db.Load(ctx, alvo.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("erro = %v, esperado ErrNotFound", err)
	}

	// o outro torneio precisa ter sobrevivido inteiro
	sobrevivente, err := db.Load(ctx, manter.ID)
	if err != nil {
		t.Fatalf("o torneio mantido sumiu: %v", err)
	}
	conferirIguais(t, manter, sobrevivente)

	lista, err := db.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 {
		t.Fatalf("histórico com %d torneios após a exclusão, esperado 1", len(lista))
	}
}

func TestDeleteInexistente(t *testing.T) {
	db, _ := openTemp(t)
	if err := db.Delete(context.Background(), 404); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("erro = %v, esperado ErrNotFound", err)
	}
}

func TestLoadInexistente(t *testing.T) {
	db, _ := openTemp(t)
	if _, err := db.Load(context.Background(), 404); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("erro = %v, esperado ErrNotFound", err)
	}
}

// A fase de grupos exige do banco duas coisas que nenhum formato anterior pediu
// juntas: a seção que diz de qual grupo é cada confronto, e um chaveamento que
// só é preenchido no MEIO do torneio. Este teste recarrega o torneio a cada
// rodada, como o app faz de verdade — se a seção não voltasse do banco, o motor
// não teria como reencontrar os grupos na hora de apurar.
func TestPersisteFaseDeGruposEViradaParaOMataMata(t *testing.T) {
	ctx := context.Background()
	db, _ := openTemp(t)

	e := groupknockout.New()
	opts := model.Options{groupknockout.OptGroupSize: 4}

	tour := &model.Tournament{
		Name:         "Copa de grupos",
		FormatID:     groupknockout.FormatID,
		Options:      opts,
		Status:       model.StatusDraft,
		Participants: participants(12),
	}
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save inicial: %v", err)
	}

	rounds, err := e.Build(bracket.Setup{
		Options:      opts,
		Participants: tour.Participants,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	tour.Rounds = rounds
	tour.Status = model.StatusInProgress
	tour.CurrentRound = 1
	if err := db.Save(ctx, tour); err != nil {
		t.Fatalf("Save do chaveamento: %v", err)
	}

	// Três grupos de quatro: três rodadas de grupo, cada uma jogada sobre um
	// torneio recém-lido do banco.
	for rodada := 1; rodada <= 3; rodada++ {
		lido, err := db.Load(ctx, tour.ID)
		if err != nil {
			t.Fatalf("Load da rodada %d: %v", rodada, err)
		}
		for _, m := range lido.CurrentRoundObj().Matches {
			if m.Status == model.MatchDone {
				continue
			}
			if err := e.ApplyResult(lido, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatalf("ApplyResult (rodada %d): %v", rodada, err)
			}
		}
		if err := e.AdvanceRound(lido); err != nil {
			t.Fatalf("AdvanceRound (rodada %d): %v", rodada, err)
		}
		if err := db.Save(ctx, lido); err != nil {
			t.Fatalf("Save da rodada %d: %v", rodada, err)
		}
	}

	lido, err := db.Load(ctx, tour.ID)
	if err != nil {
		t.Fatalf("Load após a virada: %v", err)
	}

	if lido.CurrentRound != 4 {
		t.Errorf("rodada corrente = %d, esperado 4 (primeira do mata-mata)", lido.CurrentRound)
	}
	if ativos := len(lido.ActiveParticipants()); ativos != 6 {
		t.Errorf("%d participantes ativos, esperado 6 classificados", ativos)
	}

	// As seções voltaram, e é por elas que a classificação continua por grupo.
	secoes := map[string]bool{}
	for _, m := range lido.Rounds[0].Matches {
		secoes[m.Section] = true
	}
	if len(secoes) != 3 {
		t.Errorf("%d seções de grupo na rodada 1, esperado 3: %v", len(secoes), secoes)
	}
	grupos := map[string]int{}
	for _, l := range e.Standings(lido) {
		grupos[l.Grupo]++
	}
	if len(grupos) != 3 {
		t.Errorf("classificação com %d grupos, esperado 3", len(grupos))
	}

	// Seis classificados numa chave de oito: dois byes, gravados já resolvidos e
	// com o classificado empurrado para a rodada seguinte.
	byes := 0
	for _, m := range lido.Rounds[3].Matches {
		if m.Kind != model.MatchBye {
			continue
		}
		byes++
		if m.Status != model.MatchDone || m.WinnerID == nil {
			t.Errorf("bye do mata-mata voltou errado do banco: %+v", m)
		}
	}
	if byes != 2 {
		t.Errorf("%d byes recuperados, esperado 2", byes)
	}
	naSemifinal := 0
	for _, m := range lido.Rounds[4].Matches {
		naSemifinal += len(m.PlayerIDs())
	}
	if naSemifinal != 2 {
		t.Errorf("%d já posicionados na semifinal, esperado 2", naSemifinal)
	}
}
