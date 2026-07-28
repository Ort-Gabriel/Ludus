package bracket

import (
	"sort"

	"ludus/internal/model"
)

// Apuração de classificação compartilhada entre os formatos por pontos.
//
// A soma dos resultados e a ordenação são iguais em todos eles; o que muda é o
// critério de desempate, que cada formato calcula e grava em Standing.Tiebreak
// antes de chamar Ordenar.

// Tally soma os confrontos encerrados numa tabela crua, sem ordenar nem
// desempatar.
//
// O tratamento de bye vem do próprio dado e não do formato: um bye **com
// vencedor** vale ponto cheio e conta como jogo (é o bye do suíço, que premia
// quem ficou sem adversário); um bye **sem vencedor** é folga de rodada e é
// ignorado (é o do todos contra todos, onde quem descansa não pontua).
func Tally(t *model.Tournament, pontosVitoria, pontosEmpate int) []*Standing {
	indice := make(map[int64]*Standing, len(t.Participants))
	linhas := make([]*Standing, 0, len(t.Participants))
	for _, p := range t.Participants {
		l := &Standing{ParticipantID: p.ID}
		indice[p.ID] = l
		linhas = append(linhas, l)
	}

	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.Status != model.MatchDone {
				continue
			}

			if m.Kind == model.MatchBye {
				if m.WinnerID == nil {
					continue // folga: não pontua nem conta como jogo
				}
				if l := indice[*m.WinnerID]; l != nil {
					l.Played++
					l.Wins++
					l.Points += pontosVitoria
				}
				continue
			}

			if !m.HasBothPlayers() {
				continue
			}
			a, b := indice[*m.P1ID], indice[*m.P2ID]
			if a == nil || b == nil {
				continue
			}

			a.Played++
			b.Played++
			a.ScoreFor += m.Score1
			a.ScoreAgainst += m.Score2
			b.ScoreFor += m.Score2
			b.ScoreAgainst += m.Score1

			switch {
			case m.Score1 > m.Score2:
				a.Wins++
				b.Losses++
				a.Points += pontosVitoria
			case m.Score2 > m.Score1:
				b.Wins++
				a.Losses++
				b.Points += pontosVitoria
			default:
				a.Draws++
				b.Draws++
				a.Points += pontosEmpate
				b.Points += pontosEmpate
			}
		}
	}
	return linhas
}

// CompararPadrao é a ordenação comum: pontos, o desempate do formato, saldo e
// número de vitórias.
//
// Saldo e vitórias entram como critérios finais mesmo quando não são o
// escolhido: são gratuitos e evitam empates que ninguém quer ver numa tabela.
func CompararPadrao(a, b Standing) bool {
	if a.Points != b.Points {
		return a.Points > b.Points
	}
	if a.Tiebreak != b.Tiebreak {
		return a.Tiebreak > b.Tiebreak
	}
	if sa, sb := Saldo(a), Saldo(b); sa != sb {
		return sa > sb
	}
	return a.Wins > b.Wins
}

func Saldo(l Standing) int { return l.ScoreFor - l.ScoreAgainst }

// Ordenar classifica e numera a tabela. Participantes que nenhum critério
// separou dividem a mesma posição — 1º, 2º, 2º, 4º.
func Ordenar(linhas []*Standing, melhorQue func(a, b Standing) bool) []Standing {
	sort.SliceStable(linhas, func(i, j int) bool {
		a, b := *linhas[i], *linhas[j]
		if melhorQue(a, b) {
			return true
		}
		if melhorQue(b, a) {
			return false
		}
		// Genuinamente empatados: ordena pelo id só para a exibição ser estável.
		return a.ParticipantID < b.ParticipantID
	})

	posicao := 1
	for i, l := range linhas {
		if i > 0 && !Empatados(*linhas[i-1], *l, melhorQue) {
			posicao = i + 1
		}
		l.Position = posicao
	}

	out := make([]Standing, 0, len(linhas))
	for _, l := range linhas {
		out = append(out, *l)
	}
	return out
}

// Empatados diz que nenhum critério separou os dois.
func Empatados(a, b Standing, melhorQue func(a, b Standing) bool) bool {
	return !melhorQue(a, b) && !melhorQue(b, a)
}

// DesempatePorConfrontoDireto pontua cada grupo de empatados considerando
// apenas os confrontos entre os próprios membros do grupo — a regra clássica do
// futebol. O resultado vai para Standing.Tiebreak.
//
// Não cabe num único número calculado de forma isolada, porque depende de quem
// mais está empatado; por isso o cálculo é feito grupo a grupo.
//
// Fica aqui, e não dentro do todos contra todos, porque a fase de grupos aplica
// exatamente o mesmo critério — só que a um grupo de cada vez.
func DesempatePorConfrontoDireto(t *model.Tournament, linhas []*Standing, pontosVitoria, pontosEmpate int) {
	grupos := make(map[int][]*Standing)
	for _, l := range linhas {
		grupos[l.Points] = append(grupos[l.Points], l)
	}

	for _, grupo := range grupos {
		if len(grupo) < 2 {
			continue // sozinho na pontuação, não há confronto direto a considerar
		}

		membros := make(map[int64]bool, len(grupo))
		for _, l := range grupo {
			membros[l.ParticipantID] = true
		}

		pontos := make(map[int64]int, len(grupo))
		PercorrerConfrontos(t, func(m *model.Match) {
			if !membros[*m.P1ID] || !membros[*m.P2ID] {
				return
			}
			switch {
			case m.Score1 > m.Score2:
				pontos[*m.P1ID] += pontosVitoria
			case m.Score2 > m.Score1:
				pontos[*m.P2ID] += pontosVitoria
			default:
				pontos[*m.P1ID] += pontosEmpate
				pontos[*m.P2ID] += pontosEmpate
			}
		})

		for _, l := range grupo {
			l.Tiebreak = float64(pontos[l.ParticipantID])
		}
	}
}

// PercorrerConfrontos visita os confrontos entre dois participantes que já foram
// encerrados. Folgas e slots vazios ficam de fora, então quem visita pode
// desreferenciar P1ID e P2ID sem verificar.
func PercorrerConfrontos(t *model.Tournament, visita func(*model.Match)) {
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.Status != model.MatchDone || m.Kind == model.MatchBye || !m.HasBothPlayers() {
				continue
			}
			visita(m)
		}
	}
}

// LiderIsolado devolve o campeão, ou nil quando a liderança terminou empatada.
//
// Preferimos exibir o empate a inventar um vencedor: se nenhum critério separou
// os dois primeiros, não há campeão a declarar.
func LiderIsolado(tabela []Standing, melhorQue func(a, b Standing) bool) *int64 {
	if len(tabela) == 0 {
		return nil
	}
	if len(tabela) > 1 && Empatados(tabela[0], tabela[1], melhorQue) {
		return nil
	}
	return model.Ptr(tabela[0].ParticipantID)
}
