package companion

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestEveryGradleBuildIsKnown reads the app's Gradle file and checks that
// every application id it builds, one for each build type, is one the core
// starts for, with the socket the app's BuildConfig gives it. A build the
// core didn't know (the old Play debug build, app.pinky.companion.play.dev)
// was refused ("not Guide's app"), and the app said only that Guide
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
	if strings.Contains(gradle, "productFlavors") {
		t.Fatal("build.gradle.kts has flavors again: add their ids to Builds and update this test")
	}
	types := section(t, gradle, "buildTypes {", "\n    }\n")
	suffix := regexp.MustCompile(`applicationIdSuffix = "([^"]*)"`)
	open := regexp.MustCompile(`\n        (\w+) \{`)
	bt := map[string]string{}
	locs := open.FindAllStringSubmatchIndex(types, -1)
	for i, l := range locs {
		end := len(types)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		s := ""
		if m := suffix.FindStringSubmatch(types[l[1]:end]); m != nil {
			s = m[1]
		}
		bt[types[l[2]:l[3]]] = s
	}
	if bt["debug"] == "" || len(bt) < 2 {
		t.Fatalf("could not read the build types %v", bt)
	}
	if !strings.Contains(gradle, `if (variant.buildType == "debug") "_dev" else ""`) ||
		!strings.Contains(gradle, `pinky_companion$suffix`) {
		t.Fatal("build.gradle.kts names the sockets another way: update this test and Builds")
	}
	for typ, ts := range bt {
		pkg := base[1] + ts
		app, ok := AppFor(pkg)
		if !ok {
			t.Errorf("%s builds %s, which the core refuses: add it to Builds", typ, pkg)
			continue
		}
		want := "pinky_companion"
		if typ == "debug" {
			want += "_dev"
		}
		if app.Socket != want {
			t.Errorf("%s: socket %s, the app's BuildConfig says %s", pkg, app.Socket, want)
		}
		if !Own(pkg) {
			t.Errorf("Own(%s) = false", pkg)
		}
	}
	if len(bt) != len(Builds) {
		t.Errorf("Gradle makes %d builds, Builds has %d", len(bt), len(Builds))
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
