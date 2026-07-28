package bracket

import (
	"fmt"
	"math/rand/v2"

	"ludus/internal/model"
)

// Utilitários de chaveamento compartilhados entre formatos. Ficam aqui, e não
// dentro de singleelim, porque Dupla Eliminação e Fase de Grupos vão precisar
// exatamente das mesmas contas.

// NextPow2 devolve a menor potência de 2 maior ou igual a n.
func NextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

// RoundsFor é quantas rodadas um chaveamento de eliminação precisa para n
// participantes: log2(NextPow2(n)).
func RoundsFor(n int) int {
	r := 0
	for s := NextPow2(n); s > 1; s >>= 1 {
		r++
	}
	return r
}

// ByesFor é quantos participantes avançam sem jogar a primeira rodada.
func ByesFor(n int) int { return NextPow2(n) - n }

func Shuffle(ps []*model.Participant, r *rand.Rand) {
	r.Shuffle(len(ps), func(i, j int) { ps[i], ps[j] = ps[j], ps[i] })
}

// RoundLabel nomeia a rodada contando de trás para frente, como se fala num
// torneio de verdade.
func RoundLabel(number, total int) string {
	switch total - number {
	case 0:
		return "Final"
	case 1:
		return "Semifinal"
	case 2:
		return "Quartas de final"
	case 3:
		return "Oitavas de final"
	case 4:
		return "16 avos de final"
	case 5:
		return "32 avos de final"
	default:
		return fmt.Sprintf("Rodada %d", number)
	}
}
