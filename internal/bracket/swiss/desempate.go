package swiss

import (
	"sort"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

// Critérios de desempate disponíveis.
const (
	DesempateBuchholz  = "buchholz"
	DesempateMediano   = "buchholz_mediano"
	DesempateSonneborn = "sonneborn"
)

// A lógica de todos eles é a mesma: vencer quem foi bem no torneio vale mais do
// que vencer quem foi mal. O que muda é como a soma é feita.

// enfrentamento é um confronto do ponto de vista de um participante.
type enfrentamento struct {
	adversario int64
	// peso é 1 na vitória, 0,5 no empate e 0 na derrota.
	peso float64
}

// aplicarDesempate grava o critério escolhido em Standing.Tiebreak.
//
// Byes ficam de fora de todos os cálculos: não houve adversário para somar.
// Quem recebeu bye acaba com um somatório menor, o que é o comportamento comum
// nas implementações simples e aceitável num torneio deste porte.
func aplicarDesempate(t *model.Tournament, linhas []*bracket.Standing, modo string) {
	pontos := make(map[int64]int, len(linhas))
	for _, l := range linhas {
		pontos[l.ParticipantID] = l.Points
	}
	confrontos := enfrentamentos(t)

	for _, l := range linhas {
		lista := confrontos[l.ParticipantID]
		switch modo {
		case DesempateSonneborn:
			l.Tiebreak = sonneborn(lista, pontos)
		case DesempateMediano:
			l.Tiebreak = buchholzMediano(lista, pontos)
		default:
			l.Tiebreak = buchholz(lista, pontos)
		}
	}
}

// enfrentamentos monta, para cada participante, quem ele enfrentou e como se saiu.
func enfrentamentos(t *model.Tournament) map[int64][]enfrentamento {
	out := make(map[int64][]enfrentamento, len(t.Participants))

	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.Status != model.MatchDone || m.Kind == model.MatchBye || !m.HasBothPlayers() {
				continue
			}

			pesoA, pesoB := 0.5, 0.5
			switch {
			case m.Score1 > m.Score2:
				pesoA, pesoB = 1, 0
			case m.Score2 > m.Score1:
				pesoA, pesoB = 0, 1
			}

			a, b := *m.P1ID, *m.P2ID
			out[a] = append(out[a], enfrentamento{adversario: b, peso: pesoA})
			out[b] = append(out[b], enfrentamento{adversario: a, peso: pesoB})
		}
	}
	return out
}

// buchholz soma os pontos finais de todos os adversários enfrentados.
func buchholz(lista []enfrentamento, pontos map[int64]int) float64 {
	total := 0.0
	for _, e := range lista {
		total += float64(pontos[e.adversario])
	}
	return total
}

// buchholzMediano descarta o melhor e o pior adversário antes de somar, o que
// reduz o peso de ter pegado o líder ou o lanterna por acaso.
func buchholzMediano(lista []enfrentamento, pontos map[int64]int) float64 {
	if len(lista) < 3 {
		return buchholz(lista, pontos)
	}

	valores := make([]int, 0, len(lista))
	for _, e := range lista {
		valores = append(valores, pontos[e.adversario])
	}
	sort.Ints(valores)

	total := 0.0
	for _, v := range valores[1 : len(valores)-1] {
		total += float64(v)
	}
	return total
}

// sonneborn pondera cada adversário pelo resultado obtido contra ele: a pontuação
// de quem se venceu conta inteira, a de quem se empatou conta pela metade, e a de
// quem venceu não conta.
func sonneborn(lista []enfrentamento, pontos map[int64]int) float64 {
	total := 0.0
	for _, e := range lista {
		total += float64(pontos[e.adversario]) * e.peso
	}
	return total
}

func criterioValido(c string) bool {
	switch c {
	case DesempateBuchholz, DesempateMediano, DesempateSonneborn:
		return true
	}
	return false
}
