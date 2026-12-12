package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/deosjr/nand2tetris/cm"
)

// cmWhereYouAre is where you are in the exercises: the one to fix first, or the
// one that is next. TestMain prints it after everything else, so that it
// is the last thing on the screen.
var cmWhereYouAre string

func TestMain(m *testing.M) {
	code := m.Run()
	if cmWhereYouAre != "" {
		fmt.Printf("\n>>> %s\n\n", cmWhereYouAre)
	}
	os.Exit(code)
}

// TestCM walks the Connection Machine exercises that are built on the
// SAP3 (sets 5, 6 and 8 to 12):
//
//	go test -run TestCM -v
//
// It checks every exercise you have started. The first one that fails, or
// failing that the first one you have not started, is where you are: it
// is printed in full, and named again on the last lines of the output.
// With CM_HINT=1 in the environment a hint is added. With CM_SHOW=NANO
// the exercise of that name is printed again and nothing is checked.
func TestCM(t *testing.T) {
	hint := os.Getenv("CM_HINT") != ""
	if key := os.Getenv("CM_SHOW"); key != "" {
		// read an exercise again, whether or not it is done
		var keys []string
		for _, ex := range cmExercises {
			keys = append(keys, ex.Key)
			if strings.EqualFold(ex.Key, key) {
				t.Logf("%s\n%s", ex.Title, cm.Brief(ex, hint))
				return
			}
		}
		t.Fatalf("CM_SHOW=%s: there is no exercise by that name. The names are: %s", key, strings.Join(keys, " "))
	}
	shown, passed, failed := false, 0, 0
	cmWhereYouAre = ""
	for _, ex := range cmExercises {
		ex := ex
		t.Run(fmt.Sprintf("set%d/%s", ex.Set, ex.Key), func(t *testing.T) {
			if !ex.Begun() {
				if !shown {
					shown = true
					cmWhereYouAre = "NEXT UP: " + ex.Title + cmNextUpWhere()
					t.Skipf("NEXT UP: %s\n%s", ex.Title, cm.Brief(ex, hint))
				}
				t.Skipf("not started: %s", ex.Title)
			}
			cmNote = ""
			err := ex.Run()
			if err == nil {
				passed++
				if cmNote != "" {
					t.Logf("ok  %s\n  %s", ex.Title, cmNote)
					return
				}
				t.Logf("ok  %s", ex.Title)
				return
			}
			failed++
			if failed > 1 {
				t.Errorf("FAILS: %s\n  %v", ex.Title, err)
				return
			}
			// The first failure is where you are, so nothing after it is
			// offered as next, and its own text is printed again.
			shown = true
			cmWhereYouAre = fmt.Sprintf("FIX FIRST: %s\n  %v", ex.Title, err)
			t.Errorf("FAILS: %s\n  %v\n\nThe exercise once more:\n%s", ex.Title, err, cm.Brief(ex, hint))
		})
	}
	t.Logf("%d of %d exercises pass, %d fail", passed, len(cmExercises), failed)
}

// cmNextUpWhere says where the text of the next exercise is to be found.
func cmNextUpWhere() string {
	if testing.Verbose() {
		return " (printed in full above)"
	}
	return " (add -v to read it)"
}
