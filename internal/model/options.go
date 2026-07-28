package model

import "strconv"

// Options guarda as opções escolhidas para o formato do torneio.
//
// O conteúdo é livre porque cada formato de chaveamento define as suas próprias
// chaves (o Mata-Mata usa "third_place"). Como o mapa é gravado no banco como
// JSON, os getters abaixo toleram o fato de que números voltam do JSON como
// float64 e não como int.
type Options map[string]any

// Ptr devolve um ponteiro para v. Atalho para preencher campos opcionais.
func Ptr[T any](v T) *T { return &v }

func (o Options) Bool(key string, def bool) bool {
	v, ok := o[key]
	if !ok {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case string:
		if b, err := strconv.ParseBool(x); err == nil {
			return b
		}
	}
	return def
}

func (o Options) Int(key string, def int) int {
	v, ok := o[key]
	if !ok {
		return def
	}
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		if n, err := strconv.Atoi(x); err == nil {
			return n
		}
	}
	return def
}

func (o Options) String(key, def string) string {
	v, ok := o[key]
	if !ok {
		return def
	}
	if s, ok := v.(string); ok {
		return s
	}
	return def
}

// Clone evita que o chamador altere as opções já gravadas no torneio.
func (o Options) Clone() Options {
	if o == nil {
		return Options{}
	}
	out := make(Options, len(o))
	for k, v := range o {
		out[k] = v
	}
	return out
}
