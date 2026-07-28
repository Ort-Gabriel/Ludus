// Command demo roda um torneio inteiro pelo terminal.
//
// Existe para validar as etapas 1 a 3 ponta a ponta — motor de chaveamento,
// banco e casos de uso — sem depender do Fyne, que exige um compilador C. Tudo
// que a interface gráfica vai fazer nas etapas seguintes já acontece aqui,
// chamando exatamente os mesmos métodos de service.
//
//	go run ./cmd/demo                      # 6 participantes, resultados sorteados
//	go run ./cmd/demo -n 5 -third          # com byes e disputa de 3º lugar
//	go run ./cmd/demo -n 4 -interactive    # você digita os placares
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"ludus/internal/bracket"
	_ "ludus/internal/formats"
	"ludus/internal/model"
	"ludus/internal/service"
	"ludus/internal/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "\nerro: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		n           = flag.Int("n", 6, "quantidade de participantes")
		formatID    = flag.String("format", "single_elimination", "id do formato de chaveamento")
		nome        = flag.String("nome", "Copa Ludus", "nome do torneio")
		third       = flag.Bool("third", false, "disputar 3º lugar")
		dbPath      = flag.String("db", defaultDBPath(), "caminho do banco SQLite")
		seed        = flag.Uint64("seed", 2024, "semente do sorteio (0 = aleatória)")
		interactive = flag.Bool("interactive", false, "digitar os placares manualmente")
		keep        = flag.Bool("keep", false, "manter o torneio e o banco ao final")
	)
	flag.Parse()

	ctx := context.Background()
	rng := newRand(*seed)

	if !*keep {
		os.Remove(*dbPath)
	}
	titulo("Ludus — demonstração das etapas 1 a 3")
	fmt.Printf("banco: %s\n", *dbPath)

	db, err := storage.Open(*dbPath)
	if err != nil {
		return err
	}
	// closure e não `defer db.Close()`: db é reaberto mais adiante para provar a
	// persistência, e o que precisa ser fechado é a conexão vigente no fim.
	defer func() { db.Close() }()
	svc := service.New(db)

	if err := listarFormatos(svc); err != nil {
		return err
	}

	participantes := gerarParticipantes(*n)
	req := service.CreateRequest{
		Name:         *nome,
		FormatID:     *formatID,
		Participants: participantes,
		Rand:         rng,
	}
	if opts, err := svc.DefaultOptions(*formatID); err == nil {
		req.Options = opts
	}
	if *third {
		// Só aplica se o formato escolhido declarar a opção: "3º lugar" é do
		// Mata-Mata, e enfiá-la num formato por pontos não faria sentido.
		specs, err := svc.FormatOptions(*formatID)
		if err != nil {
			return err
		}
		for _, s := range specs {
			if s.Key == "third_place" {
				req.Options["third_place"] = true
			}
		}
	}

	byes, err := previa(svc, req, participantes)
	if err != nil {
		return err
	}
	req.ByeIndexes = byes

	t, err := svc.Create(ctx, req)
	if err != nil {
		return err
	}
	fmt.Printf("\ntorneio #%d criado com %d participantes em %d rodadas\n",
		t.ID, len(t.Participants), len(t.Rounds))

	leitor := bufio.NewReader(os.Stdin)
	for t.Status != model.StatusFinished {
		rodada := t.CurrentRoundObj()
		if rodada == nil {
			return fmt.Errorf("rodada corrente %d não existe", t.CurrentRound)
		}
		secao(rodada.Label)
		imprimirRodada(t, rodada)

		for _, m := range pendentes(rodada) {
			if t, err = lancarPlacar(ctx, svc, t, m, leitor, rng, *interactive); err != nil {
				return err
			}
			atual, _ := t.FindMatch(m.ID)
			fmt.Printf("  %s\n", linhaConfronto(t, atual))
		}

		prog, err := svc.Progress(t)
		if err != nil {
			return err
		}
		fmt.Printf("\n  rodada %d/%d — confrontos encerrados: %d/%d\n",
			prog.CurrentRound, prog.TotalRounds, prog.MatchesDone, prog.MatchesTotal)

		if t, err = svc.CloseRound(ctx, t.ID); err != nil {
			return err
		}
	}

	imprimirResultado(svc, t)
	imprimirChaveamento(t)

	if db, svc, err = provarPersistencia(ctx, db, *dbPath, t.ID); err != nil {
		return err
	}

	if *keep {
		fmt.Printf("\ntorneio mantido em %s (rode de novo sem -keep para limpar)\n", *dbPath)
		return nil
	}
	return limpar(ctx, svc, t.ID)
}

// ---------------------------------------------------------------- etapas

func listarFormatos(svc *service.Service) error {
	secao("Formatos de chaveamento registrados")
	for _, d := range svc.Formats() {
		fmt.Printf("  • %s (%s)\n    %s\n    de %d a %d participantes\n",
			d.Name, d.ID, d.Summary, d.MinPlayers, d.MaxPlayers)

		specs, err := svc.FormatOptions(d.ID)
		if err != nil {
			return err
		}
		for _, o := range specs {
			fmt.Printf("    opção: %s (%s, padrão %v)\n", o.Label, o.Type, o.Default)
		}
	}
	fmt.Println("\n  (esta lista sai do registro em bracket — um formato novo aparece aqui sozinho)")
	return nil
}

// previa mostra o que vai acontecer antes de gravar e resolve os byes, que é
// exatamente o papel da tela de confirmação de byes na etapa 5.
func previa(svc *service.Service, req service.CreateRequest, ps []service.ParticipantInput) ([]int, error) {
	secao("Prévia do chaveamento")

	p, err := svc.PreviewSetup(req)
	if err != nil {
		return nil, err
	}
	fmt.Printf("  participantes:      %d\n", len(ps))
	fmt.Printf("  rodadas:            %d\n", p.TotalRounds)
	fmt.Printf("  confrontos na 1ª:   %d\n", p.FirstRoundMatches)
	fmt.Printf("  byes necessários:   %d\n", p.ByesRequired)

	if p.ByesRequired == 0 {
		fmt.Println("\n  (número de participantes é potência de 2 — a tela de byes não apareceria)")
		return nil, nil
	}

	nomes := make([]string, 0, len(p.SuggestedByeIndexes))
	for _, i := range p.SuggestedByeIndexes {
		nomes = append(nomes, ps[i].Name)
	}
	fmt.Printf("  sugestão de byes:   %s\n", strings.Join(nomes, ", "))
	fmt.Println("\n  (o organizador confirmaria ou trocaria esta seleção na tela de byes)")
	return p.SuggestedByeIndexes, nil
}

// provarPersistencia fecha o banco e reabre do zero, como quando o usuário
// fecha e reabre o aplicativo. Devolve a conexão nova, que passa a ser a vigente.
func provarPersistencia(ctx context.Context, db *storage.DB, path string, id int64) (*storage.DB, *service.Service, error) {
	secao("Persistência — fechando e reabrindo o banco")

	if err := db.Close(); err != nil {
		return nil, nil, err
	}
	novo, err := storage.Open(path)
	if err != nil {
		return nil, nil, err
	}
	svc := service.New(novo)

	t, err := svc.Open(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	fmt.Printf("  torneio #%d recarregado: %s, campeão %s\n",
		t.ID, t.Status, t.DisplayOf(t.ChampionID))

	hist, err := svc.History(ctx)
	if err != nil {
		return nil, nil, err
	}
	fmt.Println("\n  histórico (o que a tela inicial mostraria):")
	for _, h := range hist {
		linha := fmt.Sprintf("    #%d  %s — %s — %d participantes",
			h.ID, pad(h.Name, 22), h.FormatName, h.Participants)
		if h.ChampionName != "" {
			linha += fmt.Sprintf(" — campeão: %s", h.ChampionName)
		} else {
			linha += fmt.Sprintf(" — rodada %d/%d", h.CurrentRound, h.TotalRounds)
		}
		fmt.Println(linha)
	}
	return novo, svc, nil
}

func limpar(ctx context.Context, svc *service.Service, id int64) error {
	secao("Exclusão em cascata")

	if err := svc.Delete(ctx, id); err != nil {
		return err
	}
	hist, err := svc.History(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("  torneio #%d excluído — o histórico ficou com %d torneio(s)\n", id, len(hist))
	return nil
}

// ---------------------------------------------------------------- impressão

func imprimirRodada(t *model.Tournament, r *model.Round) {
	for _, m := range r.Matches {
		fmt.Printf("  %s\n", linhaConfronto(t, m))
	}
	fmt.Println()
}

func linhaConfronto(t *model.Tournament, m *model.Match) string {
	switch {
	case m.Kind == model.MatchBye:
		// Um bye com vencedor definido é avanço de chaveamento; sem vencedor, é
		// só uma folga de rodada. A diferença sai do próprio dado, sem a demo
		// precisar saber qual formato está rodando.
		if m.WinnerID != nil {
			return fmt.Sprintf("%s  %s  bye — avança sem jogar", marcador(m), pad(t.DisplayOf(m.P1ID), 14))
		}
		return fmt.Sprintf("%s  %s  folga nesta rodada", marcador(m), pad(t.DisplayOf(m.P1ID), 14))

	case !m.HasBothPlayers():
		p1 := t.DisplayOf(m.P1ID)
		p2 := t.DisplayOf(m.P2ID)
		if p1 == "" {
			p1 = "a definir"
		}
		if p2 == "" {
			p2 = "a definir"
		}
		return fmt.Sprintf("%s  %s  —  ×  —  %s%s", marcador(m), pad(p1, 14), pad(p2, 14), sufixo(m))

	case m.Status == model.MatchDone:
		desfecho := "empate"
		if m.WinnerID != nil {
			desfecho = "vencedor: " + t.DisplayOf(m.WinnerID)
		}
		return fmt.Sprintf("%s  %s  %d  ×  %d  %s%s   %s",
			marcador(m), pad(t.DisplayOf(m.P1ID), 14), m.Score1, m.Score2,
			pad(t.DisplayOf(m.P2ID), 14), sufixo(m), desfecho)

	default:
		return fmt.Sprintf("%s  %s  —  ×  —  %s%s",
			marcador(m), pad(t.DisplayOf(m.P1ID), 14), pad(t.DisplayOf(m.P2ID), 14), sufixo(m))
	}
}

func marcador(m *model.Match) string {
	if m.Status == model.MatchDone {
		return "[x]"
	}
	return "[ ]"
}

func sufixo(m *model.Match) string {
	if m.Kind == model.MatchThirdPlace {
		return "  (3º lugar)"
	}
	return ""
}

// imprimirResultado escolhe entre tabela e pódio conforme o formato: quem
// devolve classificação termina numa tabela, quem não devolve termina numa final.
func imprimirResultado(svc *service.Service, t *model.Tournament) {
	tabela, err := svc.Standings(t)
	if err == nil && len(tabela) > 0 {
		imprimirClassificacao(t, tabela)
		return
	}
	imprimirPodio(t)
}

func imprimirClassificacao(t *model.Tournament, tabela []bracket.Standing) {
	secao("Classificação final")

	fmt.Printf("  %-4s %s %4s %4s %4s %4s %4s %7s\n",
		"Pos", pad("Participante", 16), "P", "J", "V", "E", "D", "Saldo")

	for _, l := range tabela {
		id := l.ParticipantID
		fmt.Printf("  %-4d %s %4d %4d %4d %4d %4d %7d\n",
			l.Position, pad(t.DisplayOf(&id), 16),
			l.Points, l.Played, l.Wins, l.Draws, l.Losses, l.ScoreFor-l.ScoreAgainst)
	}

	fmt.Println()
	if t.ChampionID == nil {
		fmt.Println("  sem campeão: a liderança terminou empatada")
		return
	}
	fmt.Printf("  campeão: %s\n", t.DisplayOf(t.ChampionID))
}

func imprimirPodio(t *model.Tournament) {
	secao("Resultado final")

	ultima := t.Rounds[len(t.Rounds)-1]
	final := ultima.MatchAtSlot(0)

	fmt.Printf("  1º  %s\n", t.DisplayOf(t.ChampionID))
	if final != nil && final.LoserID != nil {
		fmt.Printf("  2º  %s\n", t.DisplayOf(final.LoserID))
	}
	if tp := ultima.MatchAtSlot(1); tp != nil && tp.Kind == model.MatchThirdPlace && tp.WinnerID != nil {
		fmt.Printf("  3º  %s\n", t.DisplayOf(tp.WinnerID))
	}
}

func imprimirChaveamento(t *model.Tournament) {
	secao("Chaveamento completo")
	for _, r := range t.Rounds {
		fmt.Printf("  %s (%s)\n", r.Label, r.Status)
		for _, m := range r.Matches {
			fmt.Printf("    %s\n", linhaConfronto(t, m))
		}
		fmt.Println()
	}
}

// ---------------------------------------------------------------- entrada

func pendentes(r *model.Round) []*model.Match {
	var out []*model.Match
	for _, m := range r.Matches {
		if m.Status != model.MatchDone {
			out = append(out, m)
		}
	}
	return out
}

// lancarPlacar pede o placar e o envia, deixando o motor do formato decidir o
// que é aceitável — o Mata-Mata recusa empate, o todos contra todos aceita.
// Repetir a regra aqui criaria uma segunda fonte de verdade.
func lancarPlacar(ctx context.Context, svc *service.Service, t *model.Tournament,
	m *model.Match, in *bufio.Reader, rng *rand.Rand, interativo bool) (*model.Tournament, error) {

	for tentativa := 0; tentativa < 20; tentativa++ {
		sc, err := lerPlacar(t, m, in, rng, interativo)
		if err != nil {
			return nil, err
		}

		atualizado, err := svc.SubmitScore(ctx, t.ID, m.ID, sc)
		if err == nil {
			return atualizado, nil
		}
		if !errors.Is(err, bracket.ErrDraw) && !errors.Is(err, bracket.ErrInvalidResult) {
			return nil, err
		}
		if interativo {
			fmt.Printf("    %v\n", err)
		}
		// No modo automático, sorteia de novo até sair algo que o formato aceite.
	}
	return nil, fmt.Errorf("não foi possível lançar o placar do confronto %d", m.ID)
}

func lerPlacar(t *model.Tournament, m *model.Match, in *bufio.Reader, rng *rand.Rand, interativo bool) (model.Score, error) {
	if !interativo {
		return placarSorteado(rng), nil
	}

	p1, p2 := t.DisplayOf(m.P1ID), t.DisplayOf(m.P2ID)
	for {
		fmt.Printf("  placar de %s × %s (ex: 2x1): ", p1, p2)
		linha, err := in.ReadString('\n')
		if err != nil {
			return model.Score{}, fmt.Errorf("lendo o placar: %w", err)
		}
		sc, err := parsePlacar(linha)
		if err != nil {
			fmt.Printf("    %v\n", err)
			continue
		}
		return sc, nil
	}
}

func parsePlacar(s string) (model.Score, error) {
	campos := strings.FieldsFunc(strings.TrimSpace(s), func(r rune) bool {
		return r == 'x' || r == 'X' || r == '-' || r == ' ' || r == '×'
	})
	if len(campos) != 2 {
		return model.Score{}, fmt.Errorf("formato inválido — use algo como 2x1")
	}
	a, err1 := strconv.Atoi(campos[0])
	b, err2 := strconv.Atoi(campos[1])
	if err1 != nil || err2 != nil {
		return model.Score{}, fmt.Errorf("formato inválido — use algo como 2x1")
	}
	// Empate não é recusado aqui: quem decide se ele vale é o motor do formato.
	return model.Score{Wins1: a, Wins2: b}, nil
}

// placarSorteado devolve um resultado qualquer, às vezes empatado — formatos que
// não admitem empate recusam, e quem chamou sorteia de novo.
func placarSorteado(rng *rand.Rand) model.Score {
	if rng.IntN(5) == 0 {
		n := rng.IntN(3)
		return model.Score{Wins1: n, Wins2: n}
	}
	perdedor := rng.IntN(2)
	if rng.IntN(2) == 0 {
		return model.Score{Wins1: 2, Wins2: perdedor}
	}
	return model.Score{Wins1: perdedor, Wins2: 2}
}

// ---------------------------------------------------------------- utilidades

var nomesDisponiveis = []string{
	"Alice", "Bruno", "Carla", "Diego", "Elisa", "Fábio", "Gabi", "Heitor",
	"Ingrid", "João", "Kelly", "Lucas", "Marina", "Nuno", "Olívia", "Pedro",
	"Quésia", "Rafa", "Sofia", "Tiago", "Úrsula", "Victor", "Wanda", "Yuri",
}

func gerarParticipantes(n int) []service.ParticipantInput {
	out := make([]service.ParticipantInput, 0, n)
	for i := 0; i < n; i++ {
		nome := nomesDisponiveis[i%len(nomesDisponiveis)]
		if i >= len(nomesDisponiveis) {
			nome = fmt.Sprintf("%s %d", nome, i/len(nomesDisponiveis)+1)
		}
		out = append(out, service.ParticipantInput{Name: nome})
	}
	return out
}

func newRand(seed uint64) *rand.Rand {
	if seed == 0 {
		return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	return rand.New(rand.NewPCG(seed, seed*2+1))
}

func defaultDBPath() string {
	return filepath.Join(os.TempDir(), "ludus-demo.db")
}

// pad alinha contando runas, e não bytes: nomes acentuados quebrariam o
// alinhamento com %-14s.
func pad(s string, w int) string {
	if d := w - utf8.RuneCountInString(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func titulo(s string) {
	fmt.Printf("\n%s\n%s\n%s\n", strings.Repeat("=", 62), s, strings.Repeat("=", 62))
}

func secao(s string) {
	fmt.Printf("\n── %s %s\n\n", s, strings.Repeat("─", max(0, 58-utf8.RuneCountInString(s))))
}
