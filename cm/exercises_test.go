package cm

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// whereYouAre is where you are in the exercises: the one to fix first, or the
// one that is next. TestMain prints it after everything else, so that it
// is the last thing on the screen.
var whereYouAre string

func TestMain(m *testing.M) {
	code := m.Run()
	if whereYouAre != "" {
		fmt.Printf("\n>>> %s\n\n", whereYouAre)
	}
	os.Exit(code)
}

// TestExercises is the way through this folder:
//
//	go test -run TestExercises -v
//
// It checks every exercise you have started. The first one that fails, or
// failing that the first one you have not started, is where you are: it
// is printed in full, and named again on the last lines of the output.
// Nothing further on is offered as next while something started fails.
// With CM_HINT=1 in the environment a hint is added. With CM_SET=7 the
// first exercise of set 7 you have not started is printed whatever fails
// elsewhere, for working on a set out of order. With CM_SHOW=ADD8 the
// exercise of that name is printed again and nothing is checked; the
// names are the ones after the slash in the test output (set1/ADD8).
func TestExercises(t *testing.T) {
	hint := os.Getenv("CM_HINT") != ""
	onlySet := 0
	fmt.Sscan(os.Getenv("CM_SET"), &onlySet)
	if key := os.Getenv("CM_SHOW"); key != "" {
		// read an exercise again, whether or not it is done
		var keys []string
		for _, ex := range exercises {
			keys = append(keys, ex.Key)
			if strings.EqualFold(ex.Key, key) {
				t.Logf("%s\n%s", ex.Title, Brief(ex, hint))
				return
			}
		}
		t.Fatalf("CM_SHOW=%s: there is no exercise by that name. The names are: %s", key, strings.Join(keys, " "))
	}
	shown, passed, failed := false, 0, 0
	whereYouAre = ""
	for _, ex := range exercises {
		ex := ex
		t.Run(fmt.Sprintf("set%d/%s", ex.Set, ex.Key), func(t *testing.T) {
			if !ex.Begun() {
				switch {
				case ex.Optional:
					t.Skipf("optional, not started: %s", ex.Title)
				case !shown && (onlySet == 0 || onlySet == ex.Set):
					shown = true
					whereYouAre = "NEXT UP: " + ex.Title + nextUpWhere()
					found := ""
					if l := ex.Lacking(); l != "" {
						found = "\nFOUND SO FAR\n" + indent(l) + "\n"
						whereYouAre += "\n  Not started yet: " + strings.ReplaceAll(l, "\n", "\n  ")
					}
					t.Skipf("NEXT UP: %s\n%s%s", ex.Title, Brief(ex, hint), found)
				default:
					t.Skipf("not started: %s", ex.Title)
				}
			}
			err := ex.RunWithin(time.Minute)
			if err == nil {
				passed++
				t.Logf("ok  %s", ex.Title)
				return
			}
			failed++
			if failed > 1 || onlySet != 0 {
				t.Errorf("FAILS: %s\n  %v", ex.Title, err)
				return
			}
			// The first failure is where you are, so nothing after it is
			// offered as next, and its own text is printed again.
			shown = true
			whereYouAre = fmt.Sprintf("FIX FIRST: %s\n  %v", ex.Title, err)
			t.Errorf("FAILS: %s\n  %v\n\nThe exercise once more:\n%s", ex.Title, err, Brief(ex, hint))
		})
	}
	t.Logf("%d of %d exercises pass, %d fail", passed, len(exercises), failed)
	if !shown && failed == 0 {
		t.Log("Everything written out in this folder is done. See README.md for which sets live where.")
	}
}

// The table itself has to be in order: unique keys, sets that do not go
// backwards, and nothing left blank.
func TestExerciseTable(t *testing.T) {
	seen := map[string]bool{}
	set := 0
	for _, ex := range exercises {
		if seen[ex.Key] {
			t.Errorf("key %s is used twice", ex.Key)
		}
		seen[ex.Key] = true
		if ex.Set < set {
			t.Errorf("%s: set %d comes after set %d", ex.Key, ex.Set, set)
		}
		set = ex.Set
		if setTitles[ex.Set] == "" || setGoals[ex.Set] == "" {
			t.Errorf("%s: set %d has no title or goal", ex.Key, ex.Set)
		}
		for name, v := range map[string]string{"Title": ex.Title, "Goal": ex.Goal, "Explain": ex.Explain, "Build": ex.Build, "Checked": ex.Checked} {
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s: %s is empty", ex.Key, name)
			}
		}
		if ex.Started == nil || ex.Check == nil {
			t.Errorf("%s: no Started or no Check", ex.Key)
		}
		for _, text := range []string{ex.Explain, ex.Build, ex.Examples, ex.Diagram, ex.Hint} {
			for _, line := range strings.Split(text, "\n") {
				if len(line) > 72 {
					t.Errorf("%s: a line is %d wide, which wraps in a terminal: %q", ex.Key, len(line), line)
				}
			}
		}
	}
}

// nextUpWhere says where the text of the next exercise is to be found.
func nextUpWhere() string {
	if testing.Verbose() {
		return " (printed in full above)"
	}
	return " (add -v to read it)"
}
