package realm

import (
	"reflect"
	"testing"
)

// nilFuncs são os campos func nulos de um struct (e dos structs por valor
// dentro dele): uma porta que o realm esqueceu de ligar, que só aparece
// como nil pointer quando o jogo a chama (a fix 001: o Identify dos canais
// derrubava o servidor em toda fala privada).
func nilFuncs(v any) []string {
	var out []string
	var walk func(rv reflect.Value, path string)
	walk = func(rv reflect.Value, path string) {
		for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
			if rv.IsNil() {
				return
			}
			rv = rv.Elem()
		}
		if rv.Kind() != reflect.Struct {
			return
		}
		t := rv.Type()
		for i := 0; i < t.NumField(); i++ {
			f, name := rv.Field(i), path+"."+t.Field(i).Name
			switch {
			case f.Kind() == reflect.Func && f.IsNil():
				out = append(out, name)
			case f.Kind() == reflect.Struct && t.Field(i).IsExported():
				walk(f, name)
			}
		}
	}
	walk(reflect.ValueOf(v), reflect.TypeOf(v).String())
	return out
}

// Os adaptadores do realm com portas em campos func estão todos ligados.
func TestPortsWired(t *testing.T) {
	t.Parallel()
	c := &capture{}
	r := New(copyWorld(t), c.logger())
	if err := r.ReadConfig(); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"InitStrings", "InitObjects", "InitMap", "InitInfo", "InitMoveUse", "InitMagic"} {
		if err := r.InitModule(m); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	for name, v := range map[string]any{
		"channels": r.channels(), "parties": r.parties(), "talker": r.talker(),
		"communication": r.communication(), "looker": r.looker(), "operator": r.operator(),
		"raids": r.raids(), "Commands": r.Commands(),
	} {
		if missing := nilFuncs(v); len(missing) != 0 {
			t.Errorf("%s: campos func sem ligar: %v", name, missing)
		}
	}
}
