// Package syspath lê o PATH que o usuário tem de fato. Um app aberto pelo
// Explorer herda o ambiente do explorer.exe da hora do logon: um Node ou Git
// instalado depois não aparece no PATH do processo até o próximo logon, mas
// já está no PATH de máquina/usuário gravado no registro. Aqui os dois se
// juntam, nessa ordem.
package syspath

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Split quebra uma lista no formato PATH, tira aspas e entradas vazias.
func Split(list string) []string {
	var out []string
	for _, p := range filepath.SplitList(list) {
		p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Key normaliza um caminho para deduplicar (case-insensitive no Windows).
func Key(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return strings.TrimRight(p, `\/`)
}

// Merge concatena listas na ordem dada, sem repetir pastas.
func Merge(lists ...[]string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range lists {
		for _, p := range list {
			k := Key(p)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// ProcessDirs é o PATH do processo atual.
func ProcessDirs() []string {
	return Split(os.Getenv("PATH"))
}

// Lookup lê uma variável do processo e, se faltar, do ambiente gravado no
// registro (usuário, depois máquina) — expandida.
func Lookup(name string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	if v, ok := registryVar(name); ok {
		return Expand(v, lookupNoRecurse)
	}
	return ""
}

func lookupNoRecurse(name string) (string, bool) {
	if v, ok := os.LookupEnv(name); ok {
		return v, true
	}
	return registryVar(name)
}

// RegistryDirs é o PATH de máquina seguido do PATH de usuário (como o
// Windows monta um ambiente novo), com %VAR% expandido. Vazio fora do Windows.
func RegistryDirs() []string {
	var out []string
	for _, raw := range registryPaths() {
		out = append(out, Split(Expand(raw, lookupNoRecurse))...)
	}
	return out
}

// Expand troca %NOME% pelo valor de lookup; nomes desconhecidos ficam como estão.
func Expand(s string, lookup func(string) (string, bool)) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			b.WriteString(s)
			return b.String()
		}
		name := s[i+1 : i+1+j]
		b.WriteString(s[:i])
		if v, ok := lookup(name); ok && name != "" {
			b.WriteString(v)
		} else {
			b.WriteString(s[i : i+2+j])
		}
		s = s[i+2+j:]
	}
}
