package service_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"
	"time"

	"ludus/internal/bracket"
	"ludus/internal/bracket/singleelim"
	_ "ludus/internal/formats"
	"ludus/internal/model"
	"ludus/internal/service"
	"ludus/internal/storage"
)

// ---------------------------------------------------------------- helpers

var relogio = time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)

func novoService(t *testing.T) *service.Service {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "torneio.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return service.NewWithClock(db, func() time.Time { return relogio })
}

func entradas(n int) []service.ParticipantInput {
	out := make([]service.ParticipantInput, n)
	for i := range out {
		out[i] = service.ParticipantInput{Name: fmt.Sprintf("Jogador %d", i+1)}
	}
	return out
}

func pedido(n int) service.CreateRequest {
	return service.CreateRequest{
		Name:         "Copa de Teste",
		FormatID:     singleelim.FormatID,
		Options:      model.Options{},
		Participants: entradas(n),
		Rand:         rand.New(rand.NewPCG(42, 7)),
	}
}

// jogarTudo roda o torneio até o fim usando apenas a API pública do service,
// como a interface gráfica fará.
func jogarTudo(t *testing.T, svc *service.Service, tour *model.Tournament) *model.Tournament {
	t.Helper()
	ctx := context.Background()

	for volta := 0; tour.Status != model.StatusFinished; volta++ {
		if volta > 16 {
			t.Fatal("o torneio não terminou")
		}
		cur := tour.CurrentRoundObj()
		if cur == nil {
			t.Fatalf("rodada corrente %d não existe", tour.CurrentRound)
		}
		for _, m := range cur.Matches {
			if m.Status == model.MatchDone {
				continue
			}
			var err error
			if tour, err = svc.SubmitScore(ctx, tour.ID, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatalf("SubmitScore (rodada %d, slot %d): %v", cur.Number, m.SlotIndex, err)
			}
		}
		var err error
		if tour, err = svc.CloseRound(ctx, tour.ID); err != nil {
			t.Fatalf("CloseRound (rodada %d): %v", cur.Number, err)
		}
	}
	return tour
}

// ---------------------------------------------------------------- formatos

func TestFormatsEOpcoes(t *testing.T) {
	svc := novoService(t)

	formatos := svc.Formats()
	if len(formatos) == 0 {
		t.Fatal("nenhum formato registrado — o import de internal/formats não surtiu efeito")
	}

	specs, err := svc.FormatOptions(singleelim.FormatID)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 || specs[0].Key != singleelim.OptThirdPlace {
		t.Fatalf("opções do Mata-Mata = %+v", specs)
	}

	opts, err := svc.DefaultOptions(singleelim.FormatID)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Bool(singleelim.OptThirdPlace, true) {
		t.Error("a disputa de 3º lugar deveria vir desligada")
	}

	if _, err := svc.FormatOptions("nao_existe"); !errors.Is(err, bracket.ErrUnknownFormat) {
		t.Fatalf("erro = %v, esperado ErrUnknownFormat", err)
	}
}

// ---------------------------------------------------------------- criação

func TestCreateMontaOTorneio(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	tour, err := svc.Create(ctx, pedido(8))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if tour.ID == 0 {
		t.Fatal("torneio ficou sem ID")
	}
	if tour.Status != model.StatusInProgress || tour.CurrentRound != 1 {
		t.Errorf("status = %q, rodada = %d", tour.Status, tour.CurrentRound)
	}
	if !tour.CreatedAt.Equal(relogio) {
		t.Errorf("CreatedAt = %v, esperado %v", tour.CreatedAt, relogio)
	}
	if len(tour.Rounds) != 3 {
		t.Errorf("rodadas = %d, esperado 3", len(tour.Rounds))
	}
	for _, p := range tour.Participants {
		if p.ID == 0 {
			t.Fatalf("participante %q ficou sem ID", p.Name)
		}
	}

	// precisa estar tudo no banco, não só em memória
	lido, err := svc.Open(ctx, tour.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(lido.Rounds) != len(tour.Rounds) || len(lido.Participants) != len(tour.Participants) {
		t.Error("o torneio recarregado não bate com o criado")
	}
}

func TestCreateLimpaEspacosNosNomes(t *testing.T) {
	svc := novoService(t)
	req := pedido(4)
	req.Name = "   Copa com espaços   "
	req.Participants[0] = service.ParticipantInput{Name: "  Alice  ", Nickname: "  Ali  "}

	tour, err := svc.Create(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if tour.Name != "Copa com espaços" {
		t.Errorf("nome = %q", tour.Name)
	}
	for _, p := range tour.Participants {
		if p.Name == "  Alice  " {
			t.Error("o nome do participante não foi limpo")
		}
		if p.Name == "Alice" && p.Display() != "Ali" {
			t.Errorf("Display() = %q, esperado o apelido limpo", p.Display())
		}
	}
}

func TestCreateRecusaEntradasInvalidas(t *testing.T) {
	ctx := context.Background()

	semNome := pedido(4)
	semNome.Name = "   "

	poucos := pedido(1)

	duplicado := pedido(4)
	duplicado.Participants[2].Name = duplicado.Participants[0].Name

	semNomeParticipante := pedido(4)
	semNomeParticipante.Participants[1].Name = "  "

	byeForaDaLista := pedido(5)
	byeForaDaLista.ByeIndexes = []int{0, 1, 99}

	byeRepetido := pedido(5)
	byeRepetido.ByeIndexes = []int{0, 0, 1}

	byeDeMenos := pedido(5)
	byeDeMenos.ByeIndexes = []int{0}

	terceiroSemGente := pedido(3)
	terceiroSemGente.Options = model.Options{singleelim.OptThirdPlace: true}

	casos := map[string]service.CreateRequest{
		"torneio sem nome":              semNome,
		"participantes de menos":        poucos,
		"participante repetido":         duplicado,
		"participante sem nome":         semNomeParticipante,
		"bye fora da lista":             byeForaDaLista,
		"bye repetido":                  byeRepetido,
		"quantidade errada de byes":     byeDeMenos,
		"3º lugar com poucos jogadores": terceiroSemGente,
	}

	for nome, req := range casos {
		t.Run(nome, func(t *testing.T) {
			svc := novoService(t)
			if _, err := svc.Create(ctx, req); !errors.Is(err, bracket.ErrInvalidSetup) {
				t.Fatalf("erro = %v, esperado ErrInvalidSetup", err)
			}
			// e o pedido recusado não pode ter deixado rastro no histórico
			hist, err := svc.History(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(hist) != 0 {
				t.Fatalf("o histórico ficou com %d torneio(s) após um Create recusado", len(hist))
			}
		})
	}
}

func TestCreateRecusaFormatoDesconhecido(t *testing.T) {
	svc := novoService(t)
	req := pedido(4)
	req.FormatID = "formato_inexistente"

	if _, err := svc.Create(context.Background(), req); !errors.Is(err, bracket.ErrUnknownFormat) {
		t.Fatalf("erro = %v, esperado ErrUnknownFormat", err)
	}
}

// Dois participantes com o mesmo nome são recusados, mas passam a conviver
// assim que o organizador dá um apelido a um deles.
func TestApelidoDiferenciaHomonimos(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	req := pedido(4)
	req.Participants[0] = service.ParticipantInput{Name: "João"}
	req.Participants[1] = service.ParticipantInput{Name: "João"}
	if _, err := svc.Create(ctx, req); !errors.Is(err, bracket.ErrInvalidSetup) {
		t.Fatalf("erro = %v, esperado ErrInvalidSetup para homônimos sem apelido", err)
	}

	req.Participants[1] = service.ParticipantInput{Name: "João", Nickname: "Joãozinho"}
	if _, err := svc.Create(ctx, req); err != nil {
		t.Fatalf("com apelido o cadastro deveria passar: %v", err)
	}
}

// ---------------------------------------------------------------- byes

func TestPreviewSetup(t *testing.T) {
	svc := novoService(t)

	casos := []struct{ n, rodadas, confrontos, byes int }{
		{4, 2, 2, 0},
		{5, 3, 4, 3},
		{6, 3, 4, 2},
		{12, 4, 8, 4},
	}
	for _, c := range casos {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			p, err := svc.PreviewSetup(pedido(c.n))
			if err != nil {
				t.Fatal(err)
			}
			if p.TotalRounds != c.rodadas || p.FirstRoundMatches != c.confrontos || p.ByesRequired != c.byes {
				t.Fatalf("prévia = %+v, esperado rodadas=%d confrontos=%d byes=%d",
					p, c.rodadas, c.confrontos, c.byes)
			}
			if len(p.SuggestedByeIndexes) != c.byes {
				t.Fatalf("sugestão com %d índices, esperado %d", len(p.SuggestedByeIndexes), c.byes)
			}
			for _, i := range p.SuggestedByeIndexes {
				if i < 0 || i >= c.n {
					t.Errorf("índice sugerido %d fora da lista de %d participantes", i, c.n)
				}
			}
		})
	}
}

// PreviewSetup não pode gravar nada: é só a prévia da tela de participantes.
func TestPreviewSetupNaoGrava(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	if _, err := svc.PreviewSetup(pedido(6)); err != nil {
		t.Fatal(err)
	}
	hist, err := svc.History(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 0 {
		t.Fatalf("PreviewSetup gravou %d torneio(s)", len(hist))
	}
}

func TestCreateRespeitaOsByesEscolhidos(t *testing.T) {
	svc := novoService(t)
	req := pedido(5)
	req.ByeIndexes = []int{0, 2, 4} // Jogador 1, 3 e 5

	tour, err := svc.Create(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	comBye := map[string]bool{}
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			comBye[tour.DisplayOf(m.P1ID)] = true
		}
	}
	for _, nome := range []string{"Jogador 1", "Jogador 3", "Jogador 5"} {
		if !comBye[nome] {
			t.Errorf("%s deveria ter recebido bye, byes concedidos: %v", nome, comBye)
		}
	}
	if len(comBye) != 3 {
		t.Errorf("byes concedidos = %d, esperado 3", len(comBye))
	}
}

// ---------------------------------------------------------------- andamento

func TestFluxoCompletoPeloService(t *testing.T) {
	ctx := context.Background()

	for _, n := range []int{2, 3, 5, 8} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			svc := novoService(t)
			tour, err := svc.Create(ctx, pedido(n))
			if err != nil {
				t.Fatal(err)
			}
			tour = jogarTudo(t, svc, tour)

			if tour.ChampionID == nil {
				t.Fatal("torneio terminou sem campeão")
			}
			if tour.FinishedAt == nil {
				t.Fatal("FinishedAt não foi carimbado pelo service")
			}
			if !tour.FinishedAt.Equal(relogio) {
				t.Errorf("FinishedAt = %v, esperado %v", tour.FinishedAt, relogio)
			}

			// e tudo isso precisa ter ido para o banco
			lido, err := svc.Open(ctx, tour.ID)
			if err != nil {
				t.Fatal(err)
			}
			if lido.Status != model.StatusFinished || lido.ChampionID == nil ||
				*lido.ChampionID != *tour.ChampionID || lido.FinishedAt == nil {
				t.Errorf("o torneio recarregado não reflete o encerramento: %+v", lido)
			}
		})
	}
}

func TestCloseRoundExigeRodadaCompleta(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	tour, err := svc.Create(ctx, pedido(4))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseRound(ctx, tour.ID); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete", err)
	}
}

func TestSubmitScoreRecusaEmpate(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	tour, err := svc.Create(ctx, pedido(4))
	if err != nil {
		t.Fatal(err)
	}
	m := tour.Rounds[0].Matches[0]
	if _, err := svc.SubmitScore(ctx, tour.ID, m.ID, model.Score{Wins1: 2, Wins2: 2}); !errors.Is(err, bracket.ErrDraw) {
		t.Fatalf("erro = %v, esperado ErrDraw", err)
	}

	// o empate recusado não pode ter alterado nada no banco
	lido, err := svc.Open(ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	lm, _ := lido.FindMatch(m.ID)
	if lm.Status == model.MatchDone || lm.Score1 != 0 || lm.Score2 != 0 {
		t.Errorf("o confronto foi alterado apesar do erro: %+v", lm)
	}
}

// SubmitScore recarrega o torneio do banco em vez de confiar no objeto que a
// tela está segurando. Este teste segura de propósito uma cópia velha.
func TestSubmitScoreIgnoraEstadoVelhoDaTela(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	tour, err := svc.Create(ctx, pedido(4))
	if err != nil {
		t.Fatal(err)
	}
	copiaVelha := tour // a tela guardou este objeto e não o atualiza mais

	if _, err := svc.SubmitScore(ctx, tour.ID, tour.Rounds[0].Matches[0].ID,
		model.Score{Wins1: 2, Wins2: 0}); err != nil {
		t.Fatal(err)
	}
	// lançar o segundo placar a partir da cópia velha precisa funcionar
	atual, err := svc.SubmitScore(ctx, copiaVelha.ID, copiaVelha.Rounds[0].Matches[1].ID,
		model.Score{Wins1: 1, Wins2: 3})
	if err != nil {
		t.Fatalf("SubmitScore com estado velho: %v", err)
	}

	prog, err := svc.Progress(atual)
	if err != nil {
		t.Fatal(err)
	}
	if !prog.RoundComplete || prog.MatchesDone != 2 {
		t.Fatalf("progresso = %+v, esperado a rodada completa com 2 confrontos", prog)
	}
}

func TestOpenInexistente(t *testing.T) {
	svc := novoService(t)
	if _, err := svc.Open(context.Background(), 404); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("erro = %v, esperado ErrNotFound", err)
	}
}

// ---------------------------------------------------------------- histórico

func TestHistoryResolveONomeDoFormato(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	emAndamento, err := svc.Create(ctx, service.CreateRequest{
		Name:         "Em andamento",
		FormatID:     singleelim.FormatID,
		Participants: entradas(8),
		Rand:         rand.New(rand.NewPCG(1, 2)),
	})
	if err != nil {
		t.Fatal(err)
	}

	terminado, err := svc.Create(ctx, service.CreateRequest{
		Name:         "Terminado",
		FormatID:     singleelim.FormatID,
		Participants: entradas(4),
		Rand:         rand.New(rand.NewPCG(3, 4)),
	})
	if err != nil {
		t.Fatal(err)
	}
	terminado = jogarTudo(t, svc, terminado)

	hist, err := svc.History(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 {
		t.Fatalf("histórico com %d itens, esperado 2", len(hist))
	}

	porNome := map[string]service.HistoryItem{}
	for _, h := range hist {
		porNome[h.Name] = h
		if h.FormatName != "Mata-Mata" {
			t.Errorf("%s: FormatName = %q, esperado \"Mata-Mata\"", h.Name, h.FormatName)
		}
	}

	a := porNome["Em andamento"]
	if a.ID != emAndamento.ID || a.Status != model.StatusInProgress ||
		a.Participants != 8 || a.TotalRounds != 3 || a.ChampionName != "" {
		t.Errorf("resumo em andamento incorreto: %+v", a)
	}

	f := porNome["Terminado"]
	if f.Status != model.StatusFinished || f.FinishedAt == nil {
		t.Errorf("resumo finalizado incorreto: %+v", f)
	}
	if esperado := terminado.DisplayOf(terminado.ChampionID); f.ChampionName != esperado {
		t.Errorf("campeão no histórico = %q, esperado %q", f.ChampionName, esperado)
	}
}

func TestDeleteRemoveDoHistorico(t *testing.T) {
	ctx := context.Background()
	svc := novoService(t)

	alvo, err := svc.Create(ctx, pedido(8))
	if err != nil {
		t.Fatal(err)
	}
	manter, err := svc.Create(ctx, service.CreateRequest{
		Name:         "Para manter",
		FormatID:     singleelim.FormatID,
		Participants: entradas(4),
		Rand:         rand.New(rand.NewPCG(9, 9)),
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Delete(ctx, alvo.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Open(ctx, alvo.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("erro = %v, esperado ErrNotFound", err)
	}
	if _, err := svc.Open(ctx, manter.ID); err != nil {
		t.Fatalf("o outro torneio deveria ter sobrevivido: %v", err)
	}

	hist, err := svc.History(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 1 || hist[0].ID != manter.ID {
		t.Fatalf("histórico após a exclusão = %+v", hist)
	}
}
