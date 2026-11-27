package main

import (
	"strings"
	"testing"
)

// TestExercises is the artifact for the Forth exercises: each exercise
// in `exercises` becomes a subtest. Exercises you have not started are
// skipped, and the first one prints its explanation, so
//
//	go test -run TestExercises -v
//
// always shows what to build next and whether what you built works.
func TestExercises(t *testing.T) {
	s, err := newForthScenario("asm/interpreter.asm", "")
	if err != nil {
		t.Fatalf("assembling kernel: %v", err)
	}
	t.Logf("kernel: %d words, dictionary: %s", s.codeSize, dictionaryNames(s))

	shown := false
	for _, ex := range exercises {
		ex := ex
		t.Run(ex.Key, func(t *testing.T) {
			if !ex.started(s) {
				if !shown {
					shown = true
					t.Skipf("NEXT UP: %s\n%s\n", ex.Title, exerciseText(ex))
				}
				t.Skipf("not started: %s (needs %s)", ex.Title, needs(ex))
			}
			if ex.Worked {
				t.Logf("worked example: %s", ex.Title)
			}
			for _, r := range ex.evaluate(s) {
				if r.Pass {
					t.Logf("%-40q ok  stack %v", r.Input, r.GotStack)
					continue
				}
				t.Errorf("%-40q %s", r.Input, r.Message)
			}
		})
	}
}

func exerciseText(ex exercise) string {
	var b strings.Builder
	b.WriteString("\nGOAL\n  " + ex.Goal + "\n\n")
	b.WriteString("WHAT\n" + indent(ex.Explain) + "\n\n")
	b.WriteString("HOW ON SAP3\n" + indent(ex.Hints) + "\n\n")
	b.WriteString("PICTURE\n" + indent(ex.Diagram) + "\n\n")
	b.WriteString("CASES (input -> expected stack)\n")
	for _, c := range ex.Cases {
		if c.WantStack != nil {
			b.WriteString("  " + c.Input + "  ->  " + stackString(c.WantStack) + "\n")
		} else {
			b.WriteString("  " + c.Input + "  ->  (custom check)\n")
		}
	}
	b.WriteString("\nIn the debugger: go run . -web localhost:8093 and pick this exercise.\n")
	return b.String()
}

func needs(ex exercise) string {
	parts := []string{}
	if len(ex.Words) > 0 {
		parts = append(parts, "words "+strings.Join(ex.Words, " "))
	}
	if len(ex.Labels) > 0 {
		parts = append(parts, "labels "+strings.Join(ex.Labels, " "))
	}
	return strings.Join(parts, ", ")
}

func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n")
}

func stackString(st []uint16) string {
	parts := make([]string, len(st))
	for i, v := range st {
		if v > 0x7FFF {
			parts[i] = strings.ToUpper(strings.TrimPrefix(hex4(v), "0x")) + "(-" + itoa(int(0x10000-int(v))) + ")"
		} else {
			parts[i] = itoa(int(v))
		}
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func dictionaryNames(s *Scenario) string {
	var names []string
	for _, e := range scenarioDictionary(s) {
		if e.Name != "" {
			names = append(names, e.Name)
		}
	}
	return strings.Join(names, " ")
}
