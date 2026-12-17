package generator

import (
	"strings"
	"testing"

	"github.com/panyam/protokit/filter"
	"github.com/panyam/protokit/mcp/internal/assert"
	"github.com/panyam/protokit/mcp/internal/require"
	ptestutil "github.com/panyam/protokit/mcp/internal/testutil"
	"github.com/panyam/protokit/names"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/types/descriptorpb"
)

// collectFile builds one test.proto holding svcs and runs collectFileData on it.
func collectFile(t *testing.T, svcs ...ptestutil.Service) (fileData, error) {
	t.Helper()
	plugin := ptestutil.CreatePlugin(t, &ptestutil.ProtoSet{
		Files: []ptestutil.File{{
			Name: "test.proto",
			Pkg:  "test.v1",
			Messages: []ptestutil.Message{
				{Name: "GetUserRequest", Fields: []ptestutil.Field{{Name: "user_id", Number: 1, TypeName: "string"}}},
				{Name: "GetUserResponse", Fields: []ptestutil.Field{{Name: "name", Number: 1, TypeName: "string"}}},
			},
			Services: svcs,
		}},
	})
	_, protoFile := ptestutil.FindServiceFile(t, plugin, svcs[0].Name)
	return collectFileData(protoFile, plugin.NewGeneratedFile("_test.go", ""), Config{})
}

func method(name string, opts ...map[protowire.Number]any) ptestutil.Method {
	m := ptestutil.Method{Name: name, InputType: "test.v1.GetUserRequest", OutputType: "test.v1.GetUserResponse"}
	if len(opts) > 0 {
		m.Options = methodOptionsWithTool(opts[0])
	}
	return m
}

// TestFinalToolNameIsValidated covers #44's first case: the namespace pushes a valid method
// name past the 64-character limit, and codegen fails naming the method.
func TestFinalToolNameIsValidated(t *testing.T) {
	long := "ReconcileStockLevelsAcrossRegionalDistributionHubs" // 56 characters in snake_case
	require.True(t, len(names.SnakeCaser{}.ToSnakeCase(long)) <= maxToolNameLen)

	_, err := collectFile(t, ptestutil.Service{
		Name:    "InventoryService",
		Options: serviceOptionsWithNamespace("inventory_management"),
		Methods: []ptestutil.Method{method(long)},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "test.v1.InventoryService."+long)
	assert.Contains(t, err.Error(), "64")

	custom := strings.Repeat("x", 61) // valid alone, 65 characters as inv_xxx…
	_, err = collectFile(t, ptestutil.Service{
		Name:    "InventoryService",
		Options: serviceOptionsWithNamespace("inv"),
		Methods: []ptestutil.Method{method("GetUser", map[protowire.Number]any{1: custom})},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "test.v1.InventoryService.GetUser")
}

// TestLongDerivedNameFails checks a method name past 64 characters with no namespace. Before
// #44 no check saw a derived name at all.
func TestLongDerivedNameFails(t *testing.T) {
	long := "ReconcileWarehouseStockLevelsAcrossEveryRegionalDistributionCenter"
	_, err := collectFile(t, ptestutil.Service{Name: "InventoryService", Methods: []ptestutil.Method{method(long)}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "test.v1.InventoryService."+long)
}

// TestNamespaceMustMakeAValidName checks a namespace that breaks the name rules on its own.
func TestNamespaceMustMakeAValidName(t *testing.T) {
	_, err := collectFile(t, ptestutil.Service{
		Name:    "UserService",
		Options: serviceOptionsWithNamespace("9users"),
		Methods: []ptestutil.Method{method("GetUser")},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "test.v1.UserService.GetUser")
}

// TestDuplicateToolNamesFail covers #44's second case: two services without namespaces both
// have rpc Get, and the second registration would replace the first.
func TestDuplicateToolNamesFail(t *testing.T) {
	_, err := collectFile(t,
		ptestutil.Service{Name: "UserService", Methods: []ptestutil.Method{method("Get")}},
		ptestutil.Service{Name: "OrderService", Methods: []ptestutil.Method{method("Get")}},
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"get"`)
	assert.Contains(t, err.Error(), "test.v1.UserService.Get")
	assert.Contains(t, err.Error(), "test.v1.OrderService.Get")
	assert.Contains(t, err.Error(), "namespace")

	// Inside one service, a custom name can collide with a derived one.
	_, err = collectFile(t, ptestutil.Service{Name: "UserService", Methods: []ptestutil.Method{
		method("Get"),
		method("GetUser", map[protowire.Number]any{1: "get"}),
	}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "test.v1.UserService.GetUser")
}

func TestDistinctNamespacesDontCollide(t *testing.T) {
	data, err := collectFile(t,
		ptestutil.Service{Name: "UserService", Options: serviceOptionsWithNamespace("users"), Methods: []ptestutil.Method{method("Get")}},
		ptestutil.Service{Name: "OrderService", Options: serviceOptionsWithNamespace("orders"), Methods: []ptestutil.Method{method("Get")}},
	)
	require.NoError(t, err)
	require.Len(t, data.Services, 2)
	assert.Equal(t, "users_get", data.Services[0].Tools[0].ToolName)
	assert.Equal(t, "orders_get", data.Services[1].Tools[0].ToolName)
}

// TestFilterSkipsServicesAndMethods checks Config.Filter: a service outside the set and a
// method outside the globs generate nothing.
func TestFilterSkipsServicesAndMethods(t *testing.T) {
	plugin := ptestutil.CreatePlugin(t, &ptestutil.ProtoSet{Files: []ptestutil.File{{
		Name: "test.proto", Pkg: "test.v1",
		Messages: []ptestutil.Message{
			{Name: "GetUserRequest", Fields: []ptestutil.Field{{Name: "user_id", Number: 1, TypeName: "string"}}},
			{Name: "GetUserResponse", Fields: []ptestutil.Field{{Name: "name", Number: 1, TypeName: "string"}}},
		},
		Services: []ptestutil.Service{
			{Name: "UserService", Methods: []ptestutil.Method{method("GetUser"), method("GetInternal"), method("DeleteUser")}},
			{Name: "AdminService", Options: serviceOptionsWithNamespace("admin"), Methods: []ptestutil.Method{method("Get")}},
		},
	}}})
	_, protoFile := ptestutil.FindServiceFile(t, plugin, "UserService")
	criteria := filter.NewCriteria()
	criteria.ServicesSet = map[string]bool{"UserService": true}
	criteria.MethodIncludes = []string{"Get*"}
	criteria.MethodExcludes = []string{"*Internal"}
	data, err := collectFileData(protoFile, plugin.NewGeneratedFile("_test.go", ""), Config{Filter: criteria})
	require.NoError(t, err)
	require.Len(t, data.Services, 1)
	require.Len(t, data.Services[0].Tools, 1)
	assert.Equal(t, "get_user", data.Services[0].Tools[0].ToolName)
}

// TestToolHints checks mcp_tool's hints, and their defaults from idempotency_level.
func TestToolHints(t *testing.T) {
	noSideEffects := methodOptionsWithTool(map[protowire.Number]any{})
	noSideEffects.IdempotencyLevel = descriptorpb.MethodOptions_NO_SIDE_EFFECTS.Enum()
	idempotent := methodOptionsWithTool(map[protowire.Number]any{7: true})
	idempotent.IdempotencyLevel = descriptorpb.MethodOptions_IDEMPOTENT.Enum()
	overridden := methodOptionsWithTool(map[protowire.Number]any{6: false, 9: false})
	overridden.IdempotencyLevel = descriptorpb.MethodOptions_NO_SIDE_EFFECTS.Enum()

	data, err := collectFile(t, ptestutil.Service{Name: "UserService", Methods: []ptestutil.Method{
		method("Plain"),
		{Name: "Read", InputType: "test.v1.GetUserRequest", OutputType: "test.v1.GetUserResponse", Options: noSideEffects},
		{Name: "Upsert", InputType: "test.v1.GetUserRequest", OutputType: "test.v1.GetUserResponse", Options: idempotent},
		{Name: "Local", InputType: "test.v1.GetUserRequest", OutputType: "test.v1.GetUserResponse", Options: overridden},
	}})
	require.NoError(t, err)
	tools := data.Services[0].Tools
	require.Len(t, tools, 4)
	yes, no := true, false
	assert.Nil(t, tools[0].Hints)
	assert.Equal(t, &toolHints{ReadOnly: &yes, Idempotent: &yes}, tools[1].Hints)
	assert.Equal(t, &toolHints{Destructive: &yes, Idempotent: &yes}, tools[2].Hints)
	// An explicit hint wins over idempotency_level.
	assert.Equal(t, &toolHints{ReadOnly: &no, Idempotent: &yes, OpenWorld: &no}, tools[3].Hints)
}
