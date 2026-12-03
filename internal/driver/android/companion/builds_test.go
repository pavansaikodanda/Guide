package companion

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestEveryGradleBuildIsKnown reads the app's Gradle file and checks that
// every application id it builds, each flavor with each build type, is one
// the core starts for, with the socket the app's BuildConfig gives it. The
// Play debug build (app.pinky.companion.play.dev) once had no entry here:
// the core refused it ("not Guide's app") and the app said only that Guide
// couldn't start.
func TestEveryGradleBuildIsKnown(t *testing.T) {
	b, err := os.ReadFile("../../../../android/companion/app/build.gradle.kts")
	if err != nil {
		t.Fatal(err)
	}
	gradle := string(b)
	base := regexp.MustCompile(`applicationId = "([^"]+)"`).FindStringSubmatch(gradle)
	if base == nil {
		t.Fatal("no applicationId in build.gradle.kts")
	}
	flavors := section(t, gradle, "productFlavors {", "\n    }\n")
	types := section(t, gradle, "buildTypes {", "\n    }\n")
	suffix := regexp.MustCompile(`applicationIdSuffix = "([^"]*)"`)
	blocks := func(text string, open *regexp.Regexp) map[string]string {
		out := map[string]string{}
		locs := open.FindAllStringSubmatchIndex(text, -1)
		for i, l := range locs {
			end := len(text)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			s := ""
			if m := suffix.FindStringSubmatch(text[l[1]:end]); m != nil {
				s = m[1]
			}
			out[text[l[2]:l[3]]] = s
		}
		return out
	}
	fl := blocks(flavors, regexp.MustCompile(`create\("(\w+)"\) \{`))
	bt := blocks(types, regexp.MustCompile(`\n        (\w+) \{`))
	if len(fl) < 2 || bt["debug"] == "" || len(bt) < 2 {
		t.Fatalf("could not read the flavors %v and build types %v", fl, bt)
	}
	if !strings.Contains(gradle, `if (variant.flavorName == "play") "_play" else ""`) ||
		!strings.Contains(gradle, `pinky_companion$suffix`) {
		t.Fatal("build.gradle.kts names the sockets another way: update this test and Builds")
	}
	n := 0
	for flavor, fs := range fl {
		for typ, ts := range bt {
			pkg := base[1] + fs + ts
			app, ok := AppFor(pkg)
			if !ok {
				t.Errorf("%s %s builds %s, which the core refuses: add it to Builds", flavor, typ, pkg)
				continue
			}
			want := "pinky_companion"
			if flavor == "play" {
				want += "_play"
			}
			if typ == "debug" {
				want += "_dev"
			}
			if app.Socket != want {
				t.Errorf("%s: socket %s, the app's BuildConfig says %s", pkg, app.Socket, want)
			}
			if !Own(pkg) {
				t.Errorf("Own(%s) = false", pkg)
			}
			n++
		}
	}
	if n != len(Builds) {
		t.Errorf("Gradle makes %d builds, Builds has %d", n, len(Builds))
	}
}

func section(t *testing.T, text, start, end string) string {
	t.Helper()
	i := strings.Index(text, start)
	if i < 0 {
		t.Fatalf("no %q in build.gradle.kts", start)
	}
	rest := text[i+len(start):]
	if j := strings.Index(rest, end); j >= 0 {
		return rest[:j]
	}
	return rest
}
