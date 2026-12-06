package generator_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/uthereal/scheme-generator-psql-go/pkg/generator"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		ddl     string
		pkgName string
		files   []string
		verify  func(t *testing.T, outDir string)
	}{
		{
			name:    "core postgres types and relations",
			ddl:     testDDL,
			pkgName: "testdb",
			files: []string{
				"models.go", "mutator.go", "schema.go", "table.go",
				"hydrate.go", "dehydrate.go", "relations.go", "query.go",
				"enums.go",
			},
			verify: func(t *testing.T, outDir string) {
				t.Helper()
				modelsBytes, err := os.ReadFile(
					filepath.Join(outDir, "models.go"),
				)
				require.NoError(t, err)
				modelsStr := string(modelsBytes)
				assert.Contains(t, modelsStr, `"net"`)
				assert.Contains(t, modelsStr, `"net/netip"`)
				assert.Regexp(t, `IPAddress\s+netip\.Addr`, modelsStr)
				assert.Regexp(t, `OptionalIP\s+\*netip\.Addr`, modelsStr)
				assert.Regexp(t, `Subnet\s+netip\.Prefix`, modelsStr)
				assert.Regexp(t, `OptionalSubnet\s+\*netip\.Prefix`, modelsStr)
				assert.Regexp(t, `MacAddr\s+net\.HardwareAddr`, modelsStr)
				assert.Regexp(t, `OptionalMac\s+net\.HardwareAddr`, modelsStr)
				assert.Regexp(t, `LogSeq\s+\*uint64`, modelsStr)
				assert.Regexp(t, `Flags\s+\*pgtype\.Bits`, modelsStr)
				assert.Regexp(
					t, `ActiveInterval\s+\*pgtype\.Interval`, modelsStr,
				)
				assert.Regexp(t, `Preferences\s+\[\]byte`, modelsStr)

				schemaBytes, err := os.ReadFile(
					filepath.Join(outDir, "schema.go"),
				)
				require.NoError(t, err)
				schemaStr := string(schemaBytes)
				assert.Contains(
					t, schemaStr, "column.Column[PublicDevice, netip.Addr]",
				)
				assert.Contains(
					t, schemaStr,
					"column.NullableColumn[PublicDevice, netip.Addr]",
				)
				assert.Contains(
					t, schemaStr, "column.Column[PublicDevice, netip.Prefix]",
				)
				assert.Contains(
					t, schemaStr,
					"column.NullableColumn[PublicDevice, netip.Prefix]",
				)
				assert.Contains(
					t, schemaStr,
					"column.Column[PublicDevice, net.HardwareAddr]",
				)
				assert.Contains(t, schemaStr, "NullableIntervalColumn")
			},
		},
		{
			name:    "composite keys",
			ddl:     compositeDDL,
			pkgName: "testcomp",
			files: []string{
				"models.go", "mutator.go", "schema.go", "table.go",
				"hydrate.go", "dehydrate.go", "relations.go", "query.go",
			},
			verify: func(t *testing.T, outDir string) {
				t.Helper()
				relBytes, err := os.ReadFile(
					filepath.Join(outDir, "relations.go"),
				)
				require.NoError(t, err)
				content := string(relBytes)
				assert.Contains(t, content, "Schema.Public.Child.TenantID")
				assert.Contains(t, content, "Schema.Public.Child.ParentID")
				assert.Contains(t, content, "[]any{")
			},
		},
		{
			name:    "nexus schema",
			ddl:     nexusDDL,
			pkgName: "nexusdb",
			files: []string{
				"models.go", "mutator.go", "schema.go", "table.go",
				"hydrate.go", "dehydrate.go", "relations.go", "query.go",
			},
			verify: func(t *testing.T, outDir string) {
				t.Helper()
				modelsBytes, err := os.ReadFile(
					filepath.Join(outDir, "models.go"),
				)
				require.NoError(t, err)
				assert.Contains(
					t, string(modelsBytes), "type NexusUser struct {",
				)
				assert.NotContains(t, string(modelsBytes), "NexuUser")

				schemaBytes, err := os.ReadFile(
					filepath.Join(outDir, "schema.go"),
				)
				require.NoError(t, err)
				assert.Contains(
					t, string(schemaBytes),
					"Nexus struct {\n\t\tUser struct {",
				)
				assert.Contains(
					t, string(schemaBytes), "column.UUIDColumn[NexusUser]",
				)
			},
		},
		{
			name:    "franchise inquiries enum",
			ddl:     franchiseInquiriesDDL,
			pkgName: "nexus",
			files: []string{
				"models.go", "mutator.go", "schema.go", "table.go",
				"hydrate.go", "dehydrate.go", "relations.go", "query.go",
				"enums.go",
			},
			verify: func(t *testing.T, outDir string) {
				t.Helper()
				enumsBytes, err := os.ReadFile(
					filepath.Join(outDir, "enums.go"),
				)
				require.NoError(t, err)
				enumsStr := string(enumsBytes)
				assert.Contains(
					t, enumsStr, "type FranchiseInquiryStatus string",
				)
				assert.Contains(
					t, enumsStr,
					`const FranchiseInquiryStatusPending FranchiseInquiryStatus = "pending"`,
				)
				assert.Contains(
					t, enumsStr,
					`const FranchiseInquiryStatusContacted FranchiseInquiryStatus = "contacted"`,
				)
				assert.Contains(
					t, enumsStr,
					`const FranchiseInquiryStatusArchived FranchiseInquiryStatus = "archived"`,
				)
			},
		},
		{
			name:    "fleet custom relation",
			ddl:     fleetDDL,
			pkgName: "fleetdb",
			files: []string{
				"models.go", "mutator.go", "schema.go", "table.go",
				"hydrate.go", "dehydrate.go", "relations.go", "query.go",
			},
			verify: func(t *testing.T, outDir string) {
				t.Helper()
				modelsBytes, err := os.ReadFile(
					filepath.Join(outDir, "models.go"),
				)
				require.NoError(t, err)
				assert.Contains(
					t, string(modelsBytes), "AddressBilling *FleetAddress",
				)
				assert.NotContains(
					t, string(modelsBytes), "FleetAddress *FleetAddress",
				)
			},
		},
		{
			name:    "laravel blueprint ddl",
			ddl:     laravelDDL,
			pkgName: "models",
			files: []string{
				"models.go", "mutator.go", "schema.go", "table.go",
				"hydrate.go", "dehydrate.go", "relations.go", "query.go",
			},
			verify: func(t *testing.T, outDir string) {
				t.Helper()
				modelsBytes, err := os.ReadFile(
					filepath.Join(outDir, "models.go"),
				)
				require.NoError(t, err)
				modelsStr := string(modelsBytes)
				assert.Contains(t, modelsStr, "type PublicUser struct {")
				assert.Contains(t, modelsStr, "type PublicPost struct {")
				assert.Contains(t, modelsStr, "Posts []*PublicPost")
				assert.Contains(t, modelsStr, "User *PublicUser")
				assert.NotContains(t, modelsStr, "LegacyNote")

				queryBytes, err := os.ReadFile(
					filepath.Join(outDir, "query.go"),
				)
				require.NoError(t, err)
				queryStr := string(queryBytes)
				assert.Contains(t, queryStr, "func NewPublicUserQuery(")
				assert.Contains(t, queryStr, "func NewPublicPostQuery(")
				assert.Contains(t, queryStr, "grammar.NewPostgresGrammar()")

				relBytes, err := os.ReadFile(
					filepath.Join(outDir, "relations.go"),
				)
				require.NoError(t, err)
				relStr := string(relBytes)
				assert.Contains(t, relStr, "NewPublicPostQuery(db)")
				assert.Contains(t, relStr, "NewPublicUserQuery(db)")
			},
		},
	}

	errTests := []struct {
		name         string
		fSys         fs.FS
		opts         generator.Options
		wantErr      error
		wantContains string
	}{
		{
			name: "nil filesystem",
			fSys: nil,
			opts: generator.Options{
				PackageName: "models",
				OutputDir:   t.TempDir(),
			},
			wantErr: generator.ErrNilFS,
		},
		{
			name: "empty package name",
			fSys: fstest.MapFS{},
			opts: generator.Options{
				PackageName: "",
				OutputDir:   t.TempDir(),
			},
			wantErr: generator.ErrEmptyPackageName,
		},
		{
			name: "empty output dir",
			fSys: fstest.MapFS{},
			opts: generator.Options{
				PackageName: "models",
				OutputDir:   "",
			},
			wantErr: generator.ErrEmptyOutputDir,
		},
		{
			name: "invalid sql syntax",
			fSys: fstest.MapFS{
				"bad.sql": &fstest.MapFile{Data: []byte("NOT VALID SQL;")},
			},
			opts: generator.Options{
				PackageName: "models",
				OutputDir:   t.TempDir(),
			},
			wantContains: "failed to parse DDL",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outDir := t.TempDir()
			fSys := fstest.MapFS{
				"schema.sql": &fstest.MapFile{Data: []byte(tt.ddl)},
			}
			opts := generator.Options{
				PackageName: tt.pkgName,
				OutputDir:   outDir,
			}

			err := generator.Run(fSys, opts)
			require.NoError(t, err)

			assertLineLength(t, outDir, tt.files)
			assertNoStructTags(t, filepath.Join(outDir, "models.go"))
			tt.verify(t, outDir)
		})
	}

	for _, tt := range errTests {
		t.Run(tt.name, func(t *testing.T) {
			err := generator.Run(tt.fSys, tt.opts)
			require.Error(t, err)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			assert.ErrorContains(t, err, tt.wantContains)
		})
	}
}
