package bracket

import (
	"testing"

	"ludus/internal/model"
)

// A apuração de tabela é compartilhada pelos formatos por pontos, então tem
// testes próprios em vez de depender dos testes de cada formato.

func confronto(id, p1, p2 int64, s1, s2 int) *model.Match {
	m := &model.Match{ID: id, Kind: model.MatchNormal}
	m.SetPlayer(1, p1)
	m.SetPlayer(2, p2)
	m.Score1, m.Score2 = s1, s2
	m.Status = model.MatchDone

	switch {
	case s1 > s2:
		m.WinnerID, m.LoserID = m.P1ID, m.P2ID
	case s2 > s1:
		m.WinnerID, m.LoserID = m.P2ID, m.P1ID
	}
	return m
}

// byeCom monta um bye. Com vencedor é o do suíço, que vale ponto; sem vencedor
// é a folga do todos contra todos, que não conta.
func byeCom(id, p int64, valePonto bool) *model.Match {
	m := &model.Match{ID: id, Kind: model.MatchBye}
	m.SetPlayer(1, p)
	if valePonto {
		m.WinnerID = model.Ptr(p)
	}
	m.Status = model.MatchDone
	return m
}

func torneioCom(participantes int, matches ...*model.Match) *model.Tournament {
	t := &model.Tournament{ID: 1}
	for i := 1; i <= participantes; i++ {
		t.Participants = append(t.Participants, &model.Participant{
			ID: int64(i), Name: "Jogador", Status: model.ParticipantActive,
		})
	}
	t.Rounds = []*model.Round{{ID: 1, Number: 1, Matches: matches}}
	return t
}

func porID(linhas []*Standing) map[int64]Standing {
	out := make(map[int64]Standing, len(linhas))
	for _, l := range linhas {
		out[l.ParticipantID] = *l
	}
	return out
}

// ---------------------------------------------------------------- Tally

func TestTallySomaVitoriaEmpateEDerrota(t *testing.T) {
	tour := torneioCom(4,
		confronto(1, 1, 2, 3, 1), // 1 vence
		confronto(2, 3, 4, 2, 2), // empate
	)

	linhas := porID(Tally(tour, 3, 1))

	if l := linhas[1]; l.Points != 3 || l.Wins != 1 || l.Played != 1 || l.ScoreFor != 3 || l.ScoreAgainst != 1 {
		t.Errorf("vencedor: %+v", l)
	}
	if l := linhas[2]; l.Points != 0 || l.Losses != 1 || l.ScoreFor != 1 || l.ScoreAgainst != 3 {
		t.Errorf("perdedor: %+v", l)
	}
	for _, id := range []int64{3, 4} {
		if l := linhas[id]; l.Points != 1 || l.Draws != 1 || l.Wins != 0 || l.Losses != 0 {
			t.Errorf("empatado %d: %+v", id, l)
		}
	}
}

// A regra do bye vem do dado, não do formato: com vencedor pontua, sem vencedor
// é folga e é ignorado.
func TestTallyDistingueByeDeFolga(t *testing.T) {
	comPonto := torneioCom(2, byeCom(1, 1, true))
	if l := porID(Tally(comPonto, 2, 1))[1]; l.Points != 2 || l.Wins != 1 || l.Played != 1 {
		t.Errorf("bye com vencedor deveria valer ponto cheio: %+v", l)
	}

	folga := torneioCom(2, byeCom(1, 1, false))
	if l := porID(Tally(folga, 2, 1))[1]; l.Points != 0 || l.Wins != 0 || l.Played != 0 {
		t.Errorf("folga não deveria pontuar nem contar como jogo: %+v", l)
	}
}

func TestTallyIgnoraConfrontosNaoEncerrados(t *testing.T) {
	pendente := confronto(1, 1, 2, 0, 0)
	pendente.Status = model.MatchReady

	incompleto := &model.Match{ID: 2, Kind: model.MatchNormal, Status: model.MatchDone}
	incompleto.SetPlayer(1, 3)
	incompleto.Status = model.MatchDone

	tour := torneioCom(4, pendente, incompleto)

	for id, l := range porID(Tally(tour, 3, 1)) {
		if l.Played != 0 || l.Points != 0 {
			t.Errorf("participante %d pontuou sem confronto válido: %+v", id, l)
		}
	}
}

func TestTallyIncluiTodosOsParticipantes(t *testing.T) {
	tour := torneioCom(5, confronto(1, 1, 2, 2, 0))

	linhas := Tally(tour, 3, 1)
	if len(linhas) != 5 {
		t.Fatalf("%d linhas, esperado uma por participante", len(linhas))
	}
	if l := porID(linhas)[5]; l.Played != 0 {
		t.Errorf("quem não jogou deveria aparecer zerado: %+v", l)
	}
}

// ---------------------------------------------------------------- ordenação

func TestCompararPadraoAplicaOsCriteriosEmOrdem(t *testing.T) {
	casos := []struct {
		nome string
		a, b Standing
		want bool
	}{
		{"pontos decidem", Standing{Points: 6}, Standing{Points: 3}, true},
		{"desempate decide", Standing{Points: 3, Tiebreak: 5}, Standing{Points: 3, Tiebreak: 2}, true},
		{"saldo decide", Standing{Points: 3, ScoreFor: 5, ScoreAgainst: 1}, Standing{Points: 3, ScoreFor: 2, ScoreAgainst: 1}, true},
		{"vitórias decidem", Standing{Points: 3, Wins: 2}, Standing{Points: 3, Wins: 1}, true},
		{"tudo igual não separa", Standing{Points: 3}, Standing{Points: 3}, false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := CompararPadrao(c.a, c.b); got != c.want {
				t.Errorf("CompararPadrao = %v, esperado %v", got, c.want)
			}
		})
	}
}

func TestOrdenarNumeraRepetindoEntreEmpatados(t *testing.T) {
	linhas := []*Standing{
		{ParticipantID: 1, Points: 3},
		{ParticipantID: 2, Points: 9},
		{ParticipantID: 3, Points: 6},
		{ParticipantID: 4, Points: 6},
	}

	tabela := Ordenar(linhas, CompararPadrao)

	esperado := []struct {
		id      int64
		posicao int
		pontos  int
	}{
		{2, 1, 9},
		{3, 2, 6},
		{4, 2, 6},
		{1, 4, 3},
	}
	for i, e := range esperado {
		got := tabela[i]
		if got.ParticipantID != e.id || got.Position != e.posicao || got.Points != e.pontos {
			t.Errorf("linha %d = %+v, esperado id %d na posição %d com %d pontos",
				i, got, e.id, e.posicao, e.pontos)
		}
	}
}

func TestOrdenarEEstavelEntreIguais(t *testing.T) {
	linhas := []*Standing{
		{ParticipantID: 9, Points: 3},
		{ParticipantID: 2, Points: 3},
		{ParticipantID: 5, Points: 3},
	}

	tabela := Ordenar(linhas, CompararPadrao)
	// nenhum critério separa: a ordem por id só existe para a exibição não dançar
	for i, id := range []int64{2, 5, 9} {
		if tabela[i].ParticipantID != id {
			t.Errorf("posição %d = participante %d, esperado %d", i, tabela[i].ParticipantID, id)
		}
		if tabela[i].Position != 1 {
			t.Errorf("todos empatados deveriam dividir o 1º lugar, %d está em %d", id, tabela[i].Position)
		}
	}
}

// ---------------------------------------------------------------- liderança

func TestLiderIsolado(t *testing.T) {
	comLider := Ordenar([]*Standing{
		{ParticipantID: 1, Points: 9},
		{ParticipantID: 2, Points: 6},
	}, CompararPadrao)
	if id := LiderIsolado(comLider, CompararPadrao); id == nil || *id != 1 {
		t.Errorf("líder = %v, esperado o participante 1", id)
	}

	empatado := Ordenar([]*Standing{
		{ParticipantID: 1, Points: 9},
		{ParticipantID: 2, Points: 9},
	}, CompararPadrao)
	if id := LiderIsolado(empatado, CompararPadrao); id != nil {
		t.Errorf("com a liderança empatada não deveria haver campeão, veio %v", *id)
	}

	if id := LiderIsolado(nil, CompararPadrao); id != nil {
		t.Errorf("tabela vazia não tem líder, veio %v", *id)
	}

	unico := Ordenar([]*Standing{{ParticipantID: 7, Points: 3}}, CompararPadrao)
	if id := LiderIsolado(unico, CompararPadrao); id == nil || *id != 7 {
		t.Errorf("com um só participante ele é o líder, veio %v", id)
	}
}

func TestSaldo(t *testing.T) {
	if got := Saldo(Standing{ScoreFor: 7, ScoreAgainst: 3}); got != 4 {
		t.Errorf("Saldo = %d, esperado 4", got)
	}
	if got := Saldo(Standing{ScoreFor: 1, ScoreAgainst: 6}); got != -5 {
		t.Errorf("Saldo = %d, esperado -5", got)
	}
}
