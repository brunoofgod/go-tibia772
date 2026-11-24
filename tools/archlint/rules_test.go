package main

import "testing"

const mod = "github.com/brunoofgod/go-tibia772"

func rulesOf(vs []Violation) []string {
	var r []string
	for _, v := range vs {
		r = append(r, v.Rule)
	}
	return r
}

func TestCheck(t *testing.T) {
	cases := []struct {
		name string
		pkg  Package
		want []string // regras esperadas; vazio = nenhuma violação
	}{
		// Permitidos
		{"application importa domain", Package{"internal/game/application/movement", []string{mod + "/internal/game/domain/world"}}, nil},
		{"interfaces importa application", Package{"internal/game/interfaces/protocol/decode", []string{mod + "/internal/game/application/movement"}}, nil},
		{"infra importa interfaces de outro módulo", Package{"internal/network/infrastructure/dispatch", []string{mod + "/internal/game/interfaces/protocol/decode"}}, nil},
		{"infra importa platform", Package{"internal/game/infrastructure/filestore", []string{mod + "/internal/platform/config"}}, nil},
		{"test importa platform", Package{"test/differential", []string{mod + "/internal/platform/glibcrand"}}, nil},
		{"cmd importa tudo", Package{"cmd/gameserver", []string{mod + "/internal/game/infrastructure/loop", mod + "/internal/platform/config"}}, nil},
		{"domain usa stdlib pura", Package{"internal/game/domain/combat", []string{"math", "errors"}}, nil},
		{"kernel usa time", Package{"internal/kernel", []string{"time"}}, nil},
		{"qualquer um importa kernel", Package{"internal/game/domain/world", []string{mod + "/internal/kernel"}}, nil},

		// Dependency Rule
		{"domain importa infrastructure", Package{"internal/game/domain/world", []string{mod + "/internal/game/infrastructure/filestore"}}, []string{"cleanarch"}},
		{"interfaces importa infrastructure", Package{"internal/game/interfaces/persistence/sectorfile", []string{mod + "/internal/game/infrastructure/filestore"}}, []string{"cleanarch"}},
		{"application importa interfaces de outro módulo", Package{"internal/game/application/fight", []string{mod + "/internal/session/interfaces/gameapi"}}, []string{"cleanarch"}},
		{"infra importa application de outro módulo", Package{"internal/network/infrastructure/dispatch", []string{mod + "/internal/game/application/movement"}}, []string{"cleanarch"}},

		// Regras extras
		{"domain importa os", Package{"internal/game/domain/world", []string{"os"}}, []string{"domain-pure"}},
		{"domain importa sync", Package{"internal/game/domain/creature", []string{"sync"}}, []string{"domain-pure"}},
		{"domain importa lib externa", Package{"internal/game/domain/item", []string{"github.com/x/y"}}, []string{"domain-pure"}},
		{"kernel importa projeto", Package{"internal/kernel", []string{mod + "/internal/game/domain/world"}}, []string{"kernel"}},
		{"kernel importa kernel", Package{"internal/kernel/script", []string{mod + "/internal/kernel/text"}}, nil},
		{"kernel importa platform", Package{"internal/kernel/script", []string{mod + "/internal/platform/logging"}}, []string{"kernel", "platform"}},
		{"kernel importa net", Package{"internal/kernel", []string{"net"}}, []string{"kernel"}},
		{"application importa platform", Package{"internal/game/application/gameloop", []string{mod + "/internal/platform/logging"}}, []string{"platform"}},
		{"camada com alias não canônico", Package{"internal/game/usecase/movement", nil}, []string{"layout"}},
		{"subpacote com nome de alias", Package{"internal/game/domain/item/adapter", nil}, []string{"alias"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rulesOf(Check(mod, []Package{c.pkg}))
			if len(got) != len(c.want) {
				t.Fatalf("regras = %v, esperado %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("regras = %v, esperado %v", got, c.want)
				}
			}
		})
	}
}

func TestLayerOfMirrorsGoCleanarch(t *testing.T) {
	cases := map[string]meta{
		"internal/game/domain/world":               {"game", layerDomain},
		"internal/session/infrastructure/qmclient": {"session", layerInfrastructure},
		"internal/kernel":                          {},
		"cmd/gameserver":                           {},
		// o alias mais próximo do fim vence, como no go-cleanarch
		"internal/game/domain/item/adapter": {"item", layerInterfaces},
	}
	for path, want := range cases {
		if got := layerOf(path); got != want {
			t.Errorf("layerOf(%q) = %+v, esperado %+v", path, got, want)
		}
	}
}
