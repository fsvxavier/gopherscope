// File stack_test.go checks the compose file of examples/dashboards: the pinned images and the local ports (RFC-0017 §4.4, §9 T6)
// and the absence of credentials in the stack folder (RFC-0017 §7, §9 T7). The standard library has no YAML parser, so the
// checks read compose.yaml line by line and look only at the shape this file uses: the image: line of each service and the
// items of its ports: list. A file in another shape (anchors, flow style, ports as mappings) fails here; that is the limit of
// this test, not a proof about the file.

package dashboards

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	composeFile   = "../../examples/dashboards/compose.yaml"
	dashboardsDir = "../../examples/dashboards"
)

// wantImages is the table of RFC-0017 §4.4 (ADR-0026 item 4): each service with its image and exact tag. The tag is never latest
// and never only the major line (v3, 13.0). Each tag was taken from the official source of the same version.
var wantImages = map[string]string{
	"otel-collector": "otel/opentelemetry-collector-contrib:0.166.0",
	"prometheus":     "prom/prometheus:v3.16.0",
	"loki":           "grafana/loki:3.7.11",
	"tempo":          "grafana/tempo:3.1.1",
	"grafana":        "grafana/grafana:13.3.2",
}

// wantPorts is the set of host ports published by the stack (RFC-0017 §4.4). All of them must bind to 127.0.0.1.
var wantPorts = []string{"4317", "4318", "9090", "3100", "3200", "3000"}

// secretLine matches a credential assignment (RFC-0017 §9 T7). The matched value is never printed.
var secretLine = regexp.MustCompile(`(?i)(password|token|secret|apikey)\s*[:=]\s*\S+`)

var (
	topLevelKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*:`)
	serviceKey  = regexp.MustCompile(`^  ([A-Za-z0-9_-]+):\s*$`)
	imageLine   = regexp.MustCompile(`^    image:\s*(\S+)\s*$`)
	portsKey    = regexp.MustCompile(`^    ports:\s*$`)
	portItem    = regexp.MustCompile(`^      - (\S.*?)\s*$`)
)

// service is what the line scan of compose.yaml keeps for one service.
type service struct {
	image string
	ports []string
}

// parseCompose reads compose.yaml line by line and returns the services under the top-level services: key. It fails the test
// when the file cannot be read, so a missing stack never passes as an empty one.
func parseCompose(t *testing.T) map[string]*service {
	t.Helper()
	f, err := os.Open(composeFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })

	services := map[string]*service{}
	var cur *service
	inServices, inPorts := false, false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if topLevelKey.MatchString(line) {
			inServices = line == "services:"
			cur, inPorts = nil, false
			continue
		}
		if !inServices {
			continue
		}
		if m := serviceKey.FindStringSubmatch(line); m != nil {
			cur = &service{}
			services[m[1]] = cur
			inPorts = false
			continue
		}
		if cur == nil {
			continue
		}
		if m := imageLine.FindStringSubmatch(line); m != nil {
			cur.image = strings.Trim(m[1], `"'`)
			inPorts = false
			continue
		}
		if portsKey.MatchString(line) {
			inPorts = true
			continue
		}
		if inPorts {
			if m := portItem.FindStringSubmatch(line); m != nil {
				cur.ports = append(cur.ports, strings.Trim(m[1], `"'`))
				continue
			}
			inPorts = false
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return services
}

// TestComposeImagesPinned checks RFC-0017 §9 T6 for the images: the five services of §4.4, each with the tag of its table, and no
// other service. Any other tag, latest included, fails the exact comparison.
func TestComposeImagesPinned(t *testing.T) {
	services := parseCompose(t)
	for name, want := range wantImages {
		s, ok := services[name]
		if !ok {
			t.Errorf("service %q is missing from compose.yaml", name)
			continue
		}
		if s.image != want {
			t.Errorf("service %q: image %q, want %q (RFC-0017 §4.4)", name, s.image, want)
		}
	}
	for name := range services {
		if _, ok := wantImages[name]; !ok {
			t.Errorf("service %q is not in the table of RFC-0017 §4.4", name)
		}
	}
}

// TestComposePortsLocal checks RFC-0017 §9 T6 for the ports: every published port starts with 127.0.0.1:, and the host ports are
// exactly the six of §4.4. A mapping such as 3000:3000 binds to every interface and fails the prefix check.
func TestComposePortsLocal(t *testing.T) {
	services := parseCompose(t)
	var got []string
	for name, s := range services {
		for _, p := range s.ports {
			host, ok := strings.CutPrefix(p, "127.0.0.1:")
			if !ok {
				t.Errorf("service %q: published port %q does not start with 127.0.0.1:", name, p)
				continue
			}
			got = append(got, strings.Split(host, ":")[0])
		}
	}
	want := slices.Clone(wantPorts)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("host ports = %v, want %v (RFC-0017 §4.4)", got, want)
	}
}

// TestNoSecrets checks RFC-0017 §9 T7: no file under examples/dashboards assigns a value to password, token, secret or apikey.
// The check reads every file, not only the YAML ones, because a README or a JSON file can carry a credential too.
func TestNoSecrets(t *testing.T) {
	err := filepath.WalkDir(dashboardsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if secretLine.MatchString(line) {
				t.Errorf("%s:%d: credential assignment (value not printed, RFC-0017 §7)", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestStackSettings checks two settings the review focus of BE-F5-003 names: the anonymous Grafana user is a Viewer only
// (RFC-0017 §7) and Prometheus translates OTLP names with the strategy that §4.2 assumes. Both are plain line checks.
func TestStackSettings(t *testing.T) {
	cases := []struct{ file, want string }{
		{"compose.yaml", "GF_AUTH_ANONYMOUS_ORG_ROLE=Viewer"},
		{filepath.Join("prometheus", "prometheus.yaml"), "translation_strategy: UnderscoreEscapingWithSuffixes"},
	}
	for _, c := range cases {
		data, err := os.ReadFile(filepath.Join(dashboardsDir, c.file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), c.want) {
			t.Errorf("%s: missing %q", c.file, c.want)
		}
	}
}
