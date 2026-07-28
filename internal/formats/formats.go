// Package formats é o único lugar que conhece a lista de formatos de
// chaveamento disponíveis no aplicativo.
//
// Importar este pacote (com _) dispara o init() de cada formato, que se
// registra em bracket. Quem consome — main, cmd/demo, testes — importa daqui e
// não precisa saber quais formatos existem.
//
// Adicionar um formato novo é acrescentar UMA linha abaixo.
package formats

import (
	_ "ludus/internal/bracket/doubleelim"
	_ "ludus/internal/bracket/groupknockout"
	_ "ludus/internal/bracket/roundrobin"
	_ "ludus/internal/bracket/singleelim"
	_ "ludus/internal/bracket/swiss"
)
