package bracket

// O método do círculo, compartilhado entre os formatos por pontos.
//
// Nasceu dentro do todos contra todos, mas não é dele: a fase de grupos roda o
// mesmo método uma vez por grupo. Por isso mora aqui, ao lado das demais contas
// de chaveamento.

// Par é um confronto entre dois índices de uma lista de participantes.
// O índice Folga marca quem descansa na rodada.
type Par struct{ A, B int }

// Folga é o participante fantasma usado quando o total é ímpar.
const Folga = -1

// RodadasDoCirculo distribui os confrontos pelo método do círculo.
//
// Fixa-se o primeiro participante e giram-se os demais em torno dele. Isso
// garante que cada um jogue exatamente uma vez por rodada e que cada dupla se
// encontre uma única vez.
//
//	n par   → n-1 rodadas de n/2 confrontos
//	n ímpar → n rodadas de (n-1)/2 confrontos, com um folgando por rodada
//
// O participante fantasma resolve o caso ímpar sem código separado: quem for
// pareado com ele simplesmente descansa naquela rodada.
func RodadasDoCirculo(n int) [][]Par {
	if n < 2 {
		return nil
	}

	tamanho := n
	if n%2 == 1 {
		tamanho = n + 1
	}

	lista := make([]int, tamanho)
	for i := range lista {
		lista[i] = i
	}
	if n%2 == 1 {
		lista[tamanho-1] = Folga
	}

	rodadas := make([][]Par, 0, tamanho-1)
	for r := 0; r < tamanho-1; r++ {
		atual := make([]Par, 0, tamanho/2)
		for i := 0; i < tamanho/2; i++ {
			a, b := lista[i], lista[tamanho-1-i]
			// Alterna os lados a cada rodada: sem isso o participante fixo
			// ficaria sempre do mesmo lado do placar.
			if r%2 == 1 {
				a, b = b, a
			}
			atual = append(atual, Par{a, b})
		}
		rodadas = append(rodadas, atual)
		girar(lista)
	}
	return rodadas
}

// RodadasNoCirculo é quantas rodadas o método do círculo produz para n
// participantes, sem montá-las. Serve para dimensionar a fase de grupos, onde o
// número de rodadas é o do maior grupo.
func RodadasNoCirculo(n int) int {
	if n < 2 {
		return 0
	}
	if n%2 == 1 {
		return n
	}
	return n - 1
}

// girar leva o último elemento para a segunda posição, mantendo a primeira fixa.
// É o giro do círculo em torno do participante ancorado.
func girar(lista []int) {
	if len(lista) < 3 {
		return
	}
	ultimo := lista[len(lista)-1]
	copy(lista[2:], lista[1:len(lista)-1])
	lista[1] = ultimo
}

// Inverter devolve as mesmas rodadas com os lados trocados — o returno.
func Inverter(rodadas [][]Par) [][]Par {
	out := make([][]Par, 0, len(rodadas))
	for _, r := range rodadas {
		nova := make([]Par, len(r))
		for i, p := range r {
			nova[i] = Par{p.B, p.A}
		}
		out = append(out, nova)
	}
	return out
}
