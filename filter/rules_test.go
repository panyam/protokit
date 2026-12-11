package filter

import (
	"reflect"
	"strings"
	"testing"

	"github.com/panyam/protokit/testutil"
	"google.golang.org/protobuf/compiler/protogen"
)

// library builds lib.proto with LibraryService (GetBook, FindBooks, DeleteBookInternal) and
// AdminService (Purge), and a message Book. annotations.proto holds package ann with a Tag
// message and nothing else.
func library(t *testing.T) []*protogen.File {
	t.Helper()
	plugin := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{
		{
			Name: "lib.proto",
			Pkg:  "lib",
			Messages: []testutil.TestMessage{
				{Name: "Book", Fields: []testutil.TestField{{Name: "title", Number: 1, TypeName: "string"}}},
			},
			Services: []testutil.TestService{
				{Name: "LibraryService", Methods: []testutil.TestMethod{
					{Name: "GetBook", InputType: "lib.Book", OutputType: "lib.Book"},
					{Name: "FindBooks", InputType: "lib.Book", OutputType: "lib.Book"},
					{Name: "DeleteBookInternal", InputType: "lib.Book", OutputType: "lib.Book"},
				}},
				{Name: "AdminService", Methods: []testutil.TestMethod{
					{Name: "Purge", InputType: "lib.Book", OutputType: "lib.Book"},
				}},
			},
		},
		{
			Name:     "annotations.proto",
			Pkg:      "ann",
			Messages: []testutil.TestMessage{{Name: "Tag", Fields: []testutil.TestField{{Name: "name", Number: 1, TypeName: "string"}}}},
		},
	}})
	return plugin.Files
}

func serviceNames(services []*protogen.Service) []string {
	var out []string
	for _, s := range services {
		out = append(out, string(s.Desc.Name()))
	}
	return out
}

func methodNames(methods []*protogen.Method) []string {
	var out []string
	for _, m := range methods {
		out = append(out, string(m.Desc.Name()))
	}
	return out
}

func TestServices(t *testing.T) {
	files := library(t)

	if got := serviceNames(Services(files, NewCriteria(), Hooks{})); !reflect.DeepEqual(got, []string{"LibraryService", "AdminService"}) {
		t.Errorf("Services with no rules = %v", got)
	}

	only := ServiceCriteria(map[string]bool{"AdminService": true})
	if got := serviceNames(Services(files, only, Hooks{})); !reflect.DeepEqual(got, []string{"AdminService"}) {
		t.Errorf("Services with a services set = %v, want AdminService", got)
	}

	hooks := Hooks{ExcludeService: func(s *protogen.Service) string {
		if s.Desc.Name() == "AdminService" {
			return "excluded by annotation"
		}
		return ""
	}}
	if got := serviceNames(Services(files, NewCriteria(), hooks)); !reflect.DeepEqual(got, []string{"LibraryService"}) {
		t.Errorf("Services with an excluding hook = %v, want LibraryService", got)
	}
	admin := files[0].Services[1]
	if r := Service(admin, only, hooks); r.Include || r.Reason != "excluded by annotation" {
		t.Errorf("the hook goes before the services set: got %+v", r)
	}
}

func TestMethods(t *testing.T) {
	svc := library(t)[0].Services[0]

	if got := methodNames(Methods(svc, NewCriteria(), Hooks{})); len(got) != 3 {
		t.Errorf("Methods with no rules = %v, want all 3", got)
	}

	excl := MethodCriteria(nil, []string{"*Internal"}, nil)
	if got := methodNames(Methods(svc, excl, Hooks{})); !reflect.DeepEqual(got, []string{"GetBook", "FindBooks"}) {
		t.Errorf("Methods excluding *Internal = %v", got)
	}

	incl := MethodCriteria([]string{"Get*", "*Internal"}, []string{"*Internal"}, nil)
	if got := methodNames(Methods(svc, incl, Hooks{})); !reflect.DeepEqual(got, []string{"GetBook"}) {
		t.Errorf("an exclude glob beats an include glob: got %v, want GetBook", got)
	}
	if r := Method(svc.Methods[1], incl, Hooks{}); r.Include || !strings.Contains(r.Reason, "doesn't match any include") {
		t.Errorf("FindBooks with include globs = %+v", r)
	}

	hooks := Hooks{ExcludeMethod: func(m *protogen.Method) string {
		if m.Desc.Name() == "GetBook" {
			return "client streaming"
		}
		return ""
	}}
	if r := Method(svc.Methods[0], incl, hooks); r.Include || r.Reason != "client streaming" {
		t.Errorf("the hook goes before the globs: got %+v", r)
	}
}

func TestIncludeMessage(t *testing.T) {
	c, err := Parse(Flags{Messages: "Book,Author,Draft", MessageInclude: "B*,D*", MessageExclude: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"Book":   true,  // in the set, matches B*
		"Author": false, // in the set, matches no include glob
		"Draft":  false, // in the set, excluded by glob
		"Bin":    false, // matches B*, not in the set
	} {
		if got := c.IncludeMessage(name); got != want {
			t.Errorf("IncludeMessage(%q) = %v, want %v", name, got, want)
		}
	}
	if !NewCriteria().IncludeMessage("Anything") {
		t.Error("IncludeMessage with no rules = false, want true")
	}
}

func TestValidatePatterns(t *testing.T) {
	if err := NewCriteria().ValidatePatterns(); err != nil {
		t.Errorf("no patterns: %v", err)
	}
	c := NewCriteria()
	c.MessageExcludes = []string{"["}
	if err := c.ValidatePatterns(); err == nil || !strings.Contains(err.Error(), "invalid message exclude pattern '['") {
		t.Errorf("bad message glob: err = %v", err)
	}
	c = MethodCriteria([]string{"["}, nil, nil)
	if err := c.ValidatePatterns(); err == nil || !strings.Contains(err.Error(), "invalid method include pattern '['") {
		t.Errorf("bad method glob: err = %v", err)
	}
}

func TestPackages(t *testing.T) {
	files := library(t)
	for _, f := range files {
		f.Generate = true
	}

	c := NewCriteria()
	got, stats := Packages(files, c)
	if len(got) != 2 || stats.PackagesTotal != 2 {
		t.Errorf("Packages = %v (%d total), want lib and ann", PackageNames(got), stats.PackagesTotal)
	}

	c.ExcludePackages = append(c.ExcludePackages, "ann")
	got, _ = Packages(files, c)
	if _, ok := got["ann"]; ok || len(got) != 1 {
		t.Errorf("Packages excluding ann = %v, want lib only", PackageNames(got))
	}
	if r := Package("ann", files[1:], c); r.Include || r.Reason != "package is in the excluded packages list" {
		t.Errorf("Package(ann) = %+v", r)
	}
	if r := Package("lib", files[:1], c); !r.Include || !r.HasServices || !r.HasMessages || r.HasEnums {
		t.Errorf("Package(lib) = %+v, want services and messages", r)
	}
}
