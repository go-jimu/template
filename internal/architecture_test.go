package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Intent: a comment pointer into the README, a quoted heading followed by
// "in README.md", names a heading the README has, so README edits cannot
// leave it dangling.
func TestCommentPointersNameReadmeSections(t *testing.T) {
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	headings := map[string]bool{}
	for _, line := range strings.Split(string(readme), "\n") {
		if title, ok := strings.CutPrefix(strings.TrimLeft(line, "#"), " "); ok && strings.HasPrefix(line, "#") {
			headings[title] = true
		}
	}
	commentBreak := regexp.MustCompile(`\n\s*//\s*`)
	pointer := regexp.MustCompile(`"([^"]+)"\s+in\s+README\.md`)
	for _, root := range []string{".", "../cmd"} {
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || path == "architecture_test.go" {
				return walkErr
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, match := range pointer.FindAllStringSubmatch(commentBreak.ReplaceAllString(string(source), " "), -1) {
				if !headings[match[1]] {
					t.Errorf("%s points to %q in README.md, which has no such heading", path, match[1])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestBusinessPackagesRespectDependencyDirection(t *testing.T) {
	module := readModulePath(t)
	err := filepath.WalkDir("business", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}

		relativePath, err := filepath.Rel("business", path)
		if err != nil {
			return err
		}
		parts := strings.Split(relativePath, string(filepath.Separator))
		if len(parts) < 2 {
			return nil
		}
		contextName := parts[0]
		layer, subpackage := "", ""
		if len(parts) > 2 {
			layer = parts[1]
		}
		if len(parts) > 3 {
			subpackage = parts[2]
		}

		for _, imported := range importsOf(t, path) {
			if reason := forbiddenBusinessImport(module, contextName, layer, subpackage, imported); reason != "" {
				t.Errorf("%s imports %q: %s", path, imported, reason)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEntrypointsImportModulesNotBusinessInternals(t *testing.T) {
	module := readModulePath(t)
	err := filepath.WalkDir("../cmd", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}
		businessPrefix := module + "/internal/business/"
		for _, imported := range importsOf(t, path) {
			if !strings.HasPrefix(imported, businessPrefix) {
				continue
			}
			relativeImport := strings.TrimPrefix(imported, businessPrefix)
			if strings.Count(relativeImport, "/") > 0 {
				t.Errorf(
					"%s imports business internal %q; cmd may import only bounded-context root modules",
					path,
					imported,
				)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Intent: the shared runtime serves every bounded context and knows none, so
// a context's packages and generated contracts stay out of internal/pkg.
func TestSharedRuntimeImportsNoBusinessOrContracts(t *testing.T) {
	module := readModulePath(t)
	err := filepath.WalkDir("pkg", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}
		for _, imported := range importsOf(t, path) {
			if hasAnyPrefix(imported, module+"/internal/business/", module+"/gen/") {
				t.Errorf("%s imports %q; internal/pkg may not depend on a bounded context or its contracts", path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readModulePath(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(data))
	for index := 0; index+1 < len(fields); index++ {
		if fields[index] == "module" {
			return fields[index+1]
		}
	}
	t.Fatal("go.mod does not declare a module path")
	return ""
}

func importsOf(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse imports from %s: %v", path, err)
	}
	imports := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("unquote import %s in %s: %v", spec.Path.Value, path, err)
		}
		imports = append(imports, imported)
	}
	return imports
}

func forbiddenBusinessImport(module, contextName, layer, subpackage, imported string) string {
	businessPrefix := module + "/internal/business/"
	if strings.HasPrefix(imported, businessPrefix) {
		relativeImport := strings.TrimPrefix(imported, businessPrefix)
		parts := strings.Split(relativeImport, "/")
		importedContext := parts[0]
		if importedContext != contextName {
			return "bounded contexts may collaborate only through published contracts"
		}

		importedLayer := ""
		if len(parts) > 1 {
			importedLayer = parts[1]
		}
		switch layer {
		case "domain":
			if importedLayer != "domain" {
				return "Domain may depend only on its own Domain packages"
			}
		case "application":
			if importedLayer == "infrastructure" || importedLayer == "transport" {
				return "Application may not depend on outward adapters"
			}
		case "transport":
			if importedLayer == "infrastructure" {
				return "Transport may not depend on Infrastructure"
			}
		case "infrastructure":
			if importedLayer == "transport" {
				return "Infrastructure may not depend on Transport"
			}
		}
	}

	localPrefix := module + "/"
	if taskContext, ok := taskContractContext(module, imported); ok && taskContext != contextName {
		return "a task contract is internal to its context; collaborate through published contracts"
	}
	if layer == "application" || layer == "infrastructure" {
		if isRPCContract(module, imported) {
			return "only Transport may import a private or public RPC contract"
		}
	}
	switch layer {
	case "domain":
		if strings.HasPrefix(imported, localPrefix) &&
			!strings.HasPrefix(imported, businessPrefix+contextName+"/domain") {
			return "Domain may not import generated code, shared runtime, or outward layers"
		}
		if hasAnyPrefix(imported,
			"connectrpc.com/",
			"github.com/go-jimu/contrib/",
			"github.com/go-sql-driver/",
			"github.com/hibiken/",
			"github.com/redis/",
			"github.com/twmb/franz-go/",
			"go.uber.org/fx",
			"google.golang.org/grpc",
			"google.golang.org/protobuf",
			"xorm.io/",
		) || imported == "database/sql" || imported == "net/http" {
			return "Domain may not import protocol, persistence, broker, or runtime mechanics"
		}
	case "application":
		if strings.HasPrefix(imported, module+"/internal/pkg/") {
			return "Application may not import shared runtime adapters"
		}
		// The one generated contract Application builds is its own context's
		// task payload, in application/task.
		if taskContext, ok := taskContractContext(module, imported); ok && taskContext == contextName && subpackage != "task" {
			return "only application/task builds the context's task payloads"
		}
		if strings.HasPrefix(imported, module+"/gen/") &&
			!strings.HasPrefix(imported, module+"/gen/"+contextName+"/task/") {
			return "Application may not import generated contracts; Transport and Infrastructure translate them"
		}
		// The Inbox deduplicates consumed messages inside a use case's own
		// Within, through JoinTx; it publishes nothing.
		if imported == "github.com/go-jimu/components/message" ||
			(strings.HasPrefix(imported, "github.com/go-jimu/components/message/") &&
				imported != "github.com/go-jimu/components/message/inbox") ||
			strings.HasPrefix(imported, "github.com/go-jimu/components/event/outbox/publish") {
			return "Application may not publish Integration Messages; infrastructure/publication translates and binds them"
		}
		if hasAnyPrefix(imported,
			"connectrpc.com/",
			"github.com/go-jimu/contrib/",
			"github.com/go-sql-driver/",
			"github.com/hibiken/",
			"github.com/redis/",
			"github.com/twmb/franz-go/",
			"go.uber.org/fx",
			"xorm.io/",
		) || imported == "database/sql" || imported == "net/http" {
			return "Application may not import protocol, persistence, broker, or runtime mechanics"
		}
	case "infrastructure":
		if hasAnyPrefix(imported, "connectrpc.com/", "google.golang.org/grpc") || imported == "net/http" {
			return "Infrastructure may not import request protocol mechanics"
		}
	case "transport":
		if strings.HasPrefix(imported, module+"/internal/pkg/") {
			return "Transport may not own shared runtime mechanics"
		}
		if hasAnyPrefix(imported,
			"github.com/go-jimu/contrib/",
			"github.com/go-sql-driver/",
			"github.com/hibiken/",
			"github.com/redis/",
			"github.com/twmb/franz-go/",
			"go.uber.org/fx",
			"xorm.io/",
		) || imported == "database/sql" {
			return "Transport may not import persistence, broker, or runtime mechanics"
		}
	}
	return ""
}

// taskContractContext returns the context of a generated gen/<context>/task
// package, a context's internal task payloads.
func taskContractContext(module, imported string) (string, bool) {
	relativeImport, ok := strings.CutPrefix(imported, module+"/gen/")
	if !ok {
		return "", false
	}
	parts := strings.Split(relativeImport, "/")
	if len(parts) < 2 || parts[1] != "task" {
		return "", false
	}
	return parts[0], true
}

// isRPCContract reports imports of generated gen/<context>/private or
// gen/<context>/public packages, the RPC contracts that Transport adapts.
func isRPCContract(module, imported string) bool {
	relativeImport, ok := strings.CutPrefix(imported, module+"/gen/")
	if !ok {
		return false
	}
	parts := strings.Split(relativeImport, "/")
	return len(parts) > 1 && (parts[1] == "private" || parts[1] == "public")
}

func hasAnyPrefix(value string, prefixes ...string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func TestForbiddenBusinessImportRules(t *testing.T) {
	const module = "example.com/app"
	for _, test := range []struct {
		layer, subpackage, imported string
		forbidden                   bool
	}{
		{"application", "", module + "/gen/user/private/v1", true},
		{"application", "", module + "/gen/user/integration/v1", true},
		{"infrastructure", "", module + "/gen/user/integration/v1", false},
		{"application", "", "github.com/go-jimu/components/message", true},
		{"application", "", "github.com/go-jimu/components/event/outbox", false},
		{"application", "", "github.com/go-jimu/components/event/outbox/publish", true},
		{"application", "", "github.com/go-jimu/components/event", false},
		{"application", "", "github.com/go-jimu/components/messaging", false},
		{"infrastructure", "", module + "/gen/user/private/v1/userv1connect", true},
		{"infrastructure", "", module + "/internal/business/user/transport/connectrpc", true},
		{"infrastructure", "", module + "/internal/business/user/application/query", false},
		{"infrastructure", "", "connectrpc.com/connect/v2", true},
		{"transport", "", module + "/gen/user/private/v1", false},
		{"application", "", module + "/gen/user/public/v1", true},
		{"infrastructure", "", module + "/gen/user/public/v1/userpublicv1connect", true},
		{"transport", "", module + "/gen/user/public/v1", false},
		{"application", "task", module + "/gen/user/task/v1", false},
		{"application", "eventhandler", module + "/gen/user/task/v1", true},
		{"application", "task", module + "/gen/notification/task/v1", true},
		{"transport", "taskhandler", module + "/gen/user/task/v1", false},
		{"transport", "taskhandler", module + "/gen/notification/task/v1", true},
		{"infrastructure", "", module + "/gen/notification/task/v1", true},
		{"application", "", "github.com/go-jimu/components/message/inbox", false},
		{"application", "", "github.com/go-jimu/components/message/kafka", true},
		{"application", "eventhandler", "github.com/hibiken/asynq", true},
		{"transport", "taskhandler", "github.com/redis/go-redis/v9", true},
		{"domain", "", "github.com/hibiken/asynq", true},
	} {
		reason := forbiddenBusinessImport(module, "user", test.layer, test.subpackage, test.imported)
		if (reason != "") != test.forbidden {
			t.Errorf("%s importing %s: reason %q, forbidden want %v", test.layer, test.imported, reason, test.forbidden)
		}
	}
}
