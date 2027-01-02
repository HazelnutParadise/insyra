package lpgen

import (
	"reflect"
	"strings"
	"testing"
)

// LINGO's own manual writes the objective as "MAX = 100 * STANDARD + 150 * TURBO;"
// (lindo.com, "Developing a LINGO Model"), so the spacing around '=' and the
// keyword's case must not change what is read (#774).
func TestParseLingoObjectiveSpacing(t *testing.T) {
	want, err := ParseLingo("MAX=40*x+50*y; x+2*y<=40; 4*x+3*y<=120;")
	if err != nil {
		t.Fatal(err)
	}
	if want.ObjectiveType != "Maximize" || want.Objective == "" {
		t.Fatalf("reference model has objective %q %q", want.ObjectiveType, want.Objective)
	}
	for _, src := range []string{
		"MAX = 40*x + 50*y; x + 2*y <= 40; 4*x + 3*y <= 120;",
		"max =40*x+50*y; x+2*y<=40; 4*x+3*y<=120;",
		"Max\t= 40*x+50*y; x+2*y<=40; 4*x+3*y<=120;",
		"MODEL:\nMAX = 40*x\n + 50*y;\nx + 2*y <= 40;\n4*x + 3*y <= 120;\nEND",
	} {
		got, err := ParseLingo(src)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if got.ObjectiveType != want.ObjectiveType || normalizeSpaces([]string{got.Objective})[0] != normalizeSpaces([]string{want.Objective})[0] {
			t.Errorf("%q: objective %q %q, want %q %q", src, got.ObjectiveType, got.Objective, want.ObjectiveType, want.Objective)
		}
		if !reflect.DeepEqual(normalizeSpaces(got.Constraints), normalizeSpaces(want.Constraints)) {
			t.Errorf("%q: constraints %q, want %q", src, got.Constraints, want.Constraints)
		}
	}

	m, err := ParseLingo("MIN = 3*x + 2*y; x + y >= 4;")
	if err != nil {
		t.Fatal(err)
	}
	if m.ObjectiveType != "Minimize" || len(m.Constraints) != 1 {
		t.Fatalf("MIN = read as %q %q %q", m.ObjectiveType, m.Objective, m.Constraints)
	}

	// The deprecated lenient reader takes the same path. It reads one
	// statement per line.
	lenient := ParseLingoModel_str("MAX = 40*x + 50*y;\nx + 2*y <= 40;")
	if lenient == nil || lenient.ObjectiveType != "Maximize" || len(lenient.Constraints) != 1 {
		t.Fatalf("lenient reader: %+v", lenient)
	}
}

// A name that only starts with MAX or MIN is a variable, not the objective.
func TestParseLingoVariableStartingWithMax(t *testing.T) {
	m, err := ParseLingo("MIN = MAXX + MINIMUM; MAXX = 3; MINIMUM >= 1;")
	if err != nil {
		t.Fatal(err)
	}
	if m.ObjectiveType != "Minimize" || !strings.Contains(m.Objective, "MAXX") {
		t.Fatalf("objective %q %q", m.ObjectiveType, m.Objective)
	}
}

// LINGO allows at most one objective; a second one is an error rather than
// silently replacing the first.
func TestParseLingoRefusesSecondObjective(t *testing.T) {
	_, err := ParseLingo("MAX = x; MIN = y; x + y <= 1;")
	if err == nil || !strings.Contains(err.Error(), "second objective") {
		t.Fatalf("err = %v, want a second-objective error", err)
	}
}

func normalizeSpaces(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strings.Join(strings.Fields(s), "")
	}
	return out
}

// The spelling without spaces must read, in the objective and in a relation,
// and a stray '*' is an error rather than a space (#774).
func TestParseLingoCompactSigns(t *testing.T) {
	m, err := ParseLingo("MAX=40*x+50*y-2*z; x+2*y-z<=40; 4*x+3*y<=120; z>=-1e-5;")
	if err != nil {
		t.Fatal(err)
	}
	if m.ObjectiveType != "Maximize" || len(m.Constraints)+len(m.Bounds) != 3 {
		t.Fatalf("read %+v", m)
	}
	if _, err := ParseLingo("MAX=40*x+*y;"); err == nil {
		t.Fatal("a sign with no term after it was read as linear")
	}
}
