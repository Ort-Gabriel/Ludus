package bracket

import (
	"fmt"
	"sort"
	"sync"
)

var (
	mu       sync.RWMutex
	registry = map[string]Engine{}
)

// Register anuncia um formato de chaveamento. Chamado no init() de cada
// subpacote de formato, no mesmo espírito dos drivers de database/sql.
//
// Entra em panic em erro de programação (ID vazio ou duplicado) porque isso só
// pode acontecer na carga do binário, nunca em runtime por dado do usuário.
func Register(e Engine) {
	mu.Lock()
	defer mu.Unlock()

	d := e.Descriptor()
	if d.ID == "" {
		panic("bracket: formato registrado sem ID")
	}
	if _, dup := registry[d.ID]; dup {
		panic("bracket: formato duplicado: " + d.ID)
	}
	registry[d.ID] = e
}

func Get(id string) (Engine, error) {
	mu.RLock()
	defer mu.RUnlock()

	e, ok := registry[id]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, id)
	}
	return e, nil
}

// All lista os formatos disponíveis para a tela de criação de torneio,
// ordenados por nome.
func All() []Descriptor {
	mu.RLock()
	defer mu.RUnlock()

	out := make([]Descriptor, 0, len(registry))
	for _, e := range registry {
		out = append(out, e.Descriptor())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
