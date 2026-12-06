package parser

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pganalyze/pg_query_go/v6"

	"github.com/uthereal/scheme-generator-psql-go/internal/ast"
)

// alterTableAddColumn appends a new column definition to the specified table.
func (p *PostgresAccumulator) alterTableAddColumn(
	atCmd *pg_query.AlterTableCmd, schemaName string, tableName string,
) error {
	if atCmd.Def == nil {
		return nil
	}

	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	colDefNode, ok := atCmd.Def.Node.(*pg_query.Node_ColumnDef)
	if !ok || colDefNode.ColumnDef == nil {
		return errors.New("expected column definition in add column")
	}

	colDef := colDefNode.ColumnDef
	col := &ast.Column{
		Name:       colDef.Colname,
		IsNullable: true,
	}

	if colDef.TypeName != nil {
		col.Type = extractTypeName(colDef.TypeName)
		col.IsArray = len(colDef.TypeName.ArrayBounds) > 0
	}

	for _, constrNode := range colDef.Constraints {
		if constrNode == nil {
			continue
		}

		constr, okConstr := constrNode.Node.(*pg_query.Node_Constraint)
		if !okConstr || constr.Constraint == nil {
			continue
		}

		err = p.applyColumnConstraint(constr.Constraint, col, tbl)
		if err != nil {
			return err
		}
	}

	tbl.Columns = append(tbl.Columns, col)
	return nil
}

// alterTableDropColumn removes a column and cascades removal to primary key,
// foreign key, and unique constraints referencing it.
func (p *PostgresAccumulator) alterTableDropColumn(
	atCmd *pg_query.AlterTableCmd, schemaName string, tableName string,
) error {
	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	for i, col := range tbl.Columns {
		if col.Name != atCmd.Name {
			continue
		}
		tbl.Columns = append(tbl.Columns[:i], tbl.Columns[i+1:]...)
		break
	}

	filteredPK := make([]*ast.Column, 0, len(tbl.PrimaryKey))
	for _, col := range tbl.PrimaryKey {
		if col.Name != atCmd.Name {
			filteredPK = append(filteredPK, col)
		}
	}
	tbl.PrimaryKey = filteredPK
	if len(tbl.PrimaryKey) == 0 {
		tbl.PrimaryKeyName = ""
	}

	filteredFKs := make([]*ast.ForeignKey, 0, len(tbl.ForeignKeys))
	for _, fk := range tbl.ForeignKeys {
		if !containsColumn(fk.FkColumns, atCmd.Name) {
			filteredFKs = append(filteredFKs, fk)
		}
	}
	tbl.ForeignKeys = filteredFKs

	filteredUniques := make(
		[]*ast.UniqueConstraint, 0, len(tbl.UniqueConstraints),
	)
	for _, uc := range tbl.UniqueConstraints {
		if !containsColumn(uc.Columns, atCmd.Name) {
			filteredUniques = append(filteredUniques, uc)
		}
	}
	tbl.UniqueConstraints = filteredUniques

	return nil
}

// alterTableColumnDefault updates or clears a default value for a column.
func (p *PostgresAccumulator) alterTableColumnDefault(
	atCmd *pg_query.AlterTableCmd, schemaName string, tableName string,
) error {
	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	for idx := range tbl.Columns {
		if tbl.Columns[idx].Name != atCmd.Name {
			continue
		}

		switch atCmd.Def != nil {
		case true:
			val := "default"
			tbl.Columns[idx].Default = &val
		case false:
			tbl.Columns[idx].Default = nil
		}
		break
	}

	return nil
}

// alterTableColumnNullability alters the nullable constraint on a column.
func (p *PostgresAccumulator) alterTableColumnNullability(
	colName string, isNullable bool, schemaName string, tableName string,
) error {
	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	for idx := range tbl.Columns {
		if tbl.Columns[idx].Name != colName {
			continue
		}
		tbl.Columns[idx].IsNullable = isNullable
		break
	}

	return nil
}

// alterTableColumnType alters the data type of an existing column.
func (p *PostgresAccumulator) alterTableColumnType(
	atCmd *pg_query.AlterTableCmd, schemaName string, tableName string,
) error {
	if atCmd.Def == nil {
		return nil
	}

	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	colDefNode, ok := atCmd.Def.Node.(*pg_query.Node_ColumnDef)
	if !ok || colDefNode.ColumnDef == nil {
		return nil
	}

	colName := colDefNode.ColumnDef.Colname
	if colName == "" {
		colName = atCmd.Name
	}

	newType := ""
	newIsArray := false
	if colDefNode.ColumnDef.TypeName != nil {
		newType = extractTypeName(colDefNode.ColumnDef.TypeName)
		newIsArray = len(colDefNode.ColumnDef.TypeName.ArrayBounds) > 0
	}

	for idx := range tbl.Columns {
		if tbl.Columns[idx].Name != colName {
			continue
		}
		tbl.Columns[idx].Type = newType
		tbl.Columns[idx].IsArray = newIsArray
		tbl.Columns[idx].CustomType = ast.CustomNone
		break
	}

	return nil
}

// alterTableAddConstraint adds a primary key, unique, or foreign key
// constraint to an existing table.
func (p *PostgresAccumulator) alterTableAddConstraint(
	atCmd *pg_query.AlterTableCmd, schemaName string, tableName string,
) error {
	if atCmd.Def == nil {
		return nil
	}

	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	constrNode, ok := atCmd.Def.Node.(*pg_query.Node_Constraint)
	if !ok || constrNode.Constraint == nil {
		return errors.New("expected constraint in add constraint")
	}

	return p.applyTableConstraint(constrNode.Constraint, tbl)
}

// alterTableDropConstraint drops a named constraint from an existing table.
func (p *PostgresAccumulator) alterTableDropConstraint(
	atCmd *pg_query.AlterTableCmd, schemaName string, tableName string,
) error {
	tbl, err := p.getTable(schemaName, tableName)
	if err != nil {
		return err
	}

	constrName := atCmd.Name
	if constrName == "" {
		return nil
	}

	if tbl.PrimaryKeyName == constrName {
		tbl.PrimaryKey = nil
		tbl.PrimaryKeyName = ""
		return nil
	}

	filteredFKs := make([]*ast.ForeignKey, 0, len(tbl.ForeignKeys))
	removedFK := false
	for _, fk := range tbl.ForeignKeys {
		if fk.Name == constrName {
			removedFK = true
			continue
		}
		filteredFKs = append(filteredFKs, fk)
	}
	tbl.ForeignKeys = filteredFKs
	if removedFK {
		return nil
	}

	filteredUniques := make(
		[]*ast.UniqueConstraint, 0, len(tbl.UniqueConstraints),
	)
	for _, uc := range tbl.UniqueConstraints {
		if uc.Name == constrName {
			continue
		}
		filteredUniques = append(filteredUniques, uc)
	}
	tbl.UniqueConstraints = filteredUniques

	// Untracked constraints (such as CHECK) and DROP CONSTRAINT IF EXISTS
	// (MissingOk) are safe no-ops when absent from PK/FK/Unique lists.
	_ = atCmd.MissingOk
	return nil
}

// alterEnum appends a new enum value to an existing enum type.
func (p *PostgresAccumulator) alterEnum(n *pg_query.Node_AlterEnumStmt) error {
	stmt := n.AlterEnumStmt
	if len(stmt.TypeName) == 0 {
		return errors.New("missing type name in alter type")
	}

	scName, typeName := extractSchemaAndName(stmt.TypeName)
	schema, exists := p.mapSchemaNameToSchema[scName]
	if !exists {
		return fmt.Errorf("schema '%s' does not exist", scName)
	}
	enum, exists := schema.Enums[typeName]
	if !exists {
		return fmt.Errorf("enum '%s.%s' does not exist", scName, typeName)
	}

	if stmt.NewVal != "" {
		enum.Values = append(enum.Values, stmt.NewVal)
	}

	return nil
}

// alterObjectSchema moves an existing table to a new schema.
func (p *PostgresAccumulator) alterObjectSchema(
	n *pg_query.Node_AlterObjectSchemaStmt,
) error {
	stmt := n.AlterObjectSchemaStmt
	dstName := stmt.Newschema
	if dstName == "" {
		dstName = defaultSchemaName
	}
	dstSchema, err := p.getSchema(dstName)
	if err != nil {
		return err
	}

	if stmt.Relation != nil {
		srcName := stmt.Relation.Schemaname
		if srcName == "" {
			srcName = defaultSchemaName
		}
		objName := stmt.Relation.Relname
		srcSchema, errSrc := p.getSchema(srcName)
		if errSrc != nil {
			return errSrc
		}

		tbl, exists := srcSchema.Tables[objName]
		switch exists {
		case true:
			_, targetExists := dstSchema.Tables[objName]
			if targetExists {
				return fmt.Errorf(
					"table '%s.%s' already exists", dstName, objName,
				)
			}
			tbl.Schema = dstSchema
			dstSchema.Tables[objName] = tbl
			delete(srcSchema.Tables, objName)
		case false:
			if !stmt.MissingOk {
				return fmt.Errorf(
					"table '%s.%s' does not exist", srcName, objName,
				)
			}
		}
	}

	return nil
}

// resolveForeignKeyTarget retrieves or creates target schema/table for FKs.
func (p *PostgresAccumulator) resolveForeignKeyTarget(
	pktable *pg_query.RangeVar,
) (*ast.Schema, *ast.Table) {
	refScName := pktable.Schemaname
	if refScName == "" {
		refScName = defaultSchemaName
	}

	refSc, exists := p.mapSchemaNameToSchema[refScName]
	if !exists {
		refSc = &ast.Schema{
			Name:   refScName,
			Enums:  make(map[string]*ast.Enum),
			Tables: make(map[string]*ast.Table),
		}
		p.mapSchemaNameToSchema[refScName] = refSc
	}

	refTblName := pktable.Relname
	refTbl, existsTbl := refSc.Tables[refTblName]
	if !existsTbl {
		refTbl = &ast.Table{
			Name:   refTblName,
			Schema: refSc,
		}
		refSc.Tables[refTblName] = refTbl
	}

	return refSc, refTbl
}

// appendForeignKeyReferences populates referenced column pointers on an FK.
func appendForeignKeyReferences(fk *ast.ForeignKey, pkAttrs []*pg_query.Node) {
	for _, pkNode := range pkAttrs {
		refColName := pgQueryNodeToString(pkNode)
		var refColPtr *ast.Column
		if fk.RefTable != nil {
			refColPtr = findTableColumn(fk.RefTable, refColName)
			if refColPtr == nil {
				refColPtr = &ast.Column{Name: refColName}
				fk.RefTable.Columns = append(fk.RefTable.Columns, refColPtr)
			}
		} else {
			refColPtr = &ast.Column{Name: refColName}
		}
		fk.RefColumns = append(fk.RefColumns, refColPtr)
	}
}

// applyColumnConstraint applies an inline column constraint to column/table.
func (p *PostgresAccumulator) applyColumnConstraint(
	c *pg_query.Constraint, col *ast.Column, table *ast.Table,
) error {
	switch c.Contype {
	case pg_query.ConstrType_CONSTR_PRIMARY:
		table.PrimaryKey = append(table.PrimaryKey, col)
		pkName := c.Conname
		if pkName == "" {
			pkName = table.Name + "_pkey"
		}
		table.PrimaryKeyName = pkName

	case pg_query.ConstrType_CONSTR_NOTNULL:
		col.IsNullable = false

	case pg_query.ConstrType_CONSTR_NULL:
		col.IsNullable = true

	case pg_query.ConstrType_CONSTR_DEFAULT:
		val := "default"
		col.Default = &val

	case pg_query.ConstrType_CONSTR_UNIQUE:
		name := c.Conname
		if name == "" {
			name = defaultConstraintName(table.Name, []string{col.Name}, "key")
		}
		table.UniqueConstraints = append(
			table.UniqueConstraints,
			&ast.UniqueConstraint{
				Name:    name,
				Columns: []*ast.Column{col},
			},
		)

	case pg_query.ConstrType_CONSTR_FOREIGN:
		fk := ast.ForeignKey{
			Name:      c.Conname,
			FkColumns: []*ast.Column{col},
		}
		if fk.Name == "" {
			fk.Name = defaultConstraintName(
				table.Name, []string{col.Name}, "fkey",
			)
		}
		if c.Pktable != nil {
			fk.RefSchema, fk.RefTable = p.resolveForeignKeyTarget(c.Pktable)
		}
		appendForeignKeyReferences(&fk, c.PkAttrs)
		table.ForeignKeys = append(table.ForeignKeys, &fk)
	}

	return nil
}

// applyTableConstraint applies a table-level constraint to table metadata.
func (p *PostgresAccumulator) applyTableConstraint(
	c *pg_query.Constraint, table *ast.Table,
) error {
	switch c.Contype {
	case pg_query.ConstrType_CONSTR_PRIMARY:
		cols := resolveTableColumns(table, c.Keys)
		table.PrimaryKey = append(table.PrimaryKey, cols...)
		pkName := c.Conname
		if pkName == "" {
			pkName = table.Name + "_pkey"
		}
		table.PrimaryKeyName = pkName

	case pg_query.ConstrType_CONSTR_UNIQUE:
		cols := resolveTableColumns(table, c.Keys)
		if len(cols) == 0 {
			if c.Indexname != "" && c.Conname != "" {
				for _, uc := range table.UniqueConstraints {
					if uc.Name == c.Indexname {
						uc.Name = c.Conname
						break
					}
				}
			}
			return nil
		}
		name := c.Conname
		if name == "" {
			name = defaultConstraintName(
				table.Name, ast.ColumnNames(cols), "key",
			)
		}
		table.UniqueConstraints = append(
			table.UniqueConstraints,
			&ast.UniqueConstraint{
				Name:    name,
				Columns: cols,
			},
		)

	case pg_query.ConstrType_CONSTR_FOREIGN:
		fk := ast.ForeignKey{
			Name: c.Conname,
		}
		if c.Pktable != nil {
			fk.RefSchema, fk.RefTable = p.resolveForeignKeyTarget(c.Pktable)
		}
		for _, fkNode := range c.FkAttrs {
			colName := pgQueryNodeToString(fkNode)
			colPtr := findTableColumn(table, colName)
			if colPtr == nil {
				colPtr = &ast.Column{Name: colName}
			}
			fk.FkColumns = append(fk.FkColumns, colPtr)
		}
		if fk.Name == "" {
			fk.Name = defaultConstraintName(
				table.Name, fk.FkColumnNames(), "fkey",
			)
		}
		appendForeignKeyReferences(&fk, c.PkAttrs)
		table.ForeignKeys = append(table.ForeignKeys, &fk)
	}

	return nil
}

// defaultConstraintName builds a PostgreSQL default constraint name.
func defaultConstraintName(
	tableName string, colNames []string, suffix string,
) string {
	if len(colNames) == 0 {
		return tableName + "_" + suffix
	}
	return tableName + "_" + strings.Join(colNames, "_") + "_" + suffix
}

// findTableColumn returns the column named colName on table, or nil if absent.
func findTableColumn(table *ast.Table, colName string) *ast.Column {
	for _, col := range table.Columns {
		if col.Name == colName {
			return col
		}
	}
	return nil
}

// resolveTableColumns resolves column pointers on table matching keyNodes.
func resolveTableColumns(
	table *ast.Table, keyNodes []*pg_query.Node,
) []*ast.Column {
	cols := make([]*ast.Column, 0, len(keyNodes))
	for _, keyNode := range keyNodes {
		colName := pgQueryNodeToString(keyNode)
		colPtr := findTableColumn(table, colName)
		if colPtr != nil {
			cols = append(cols, colPtr)
		}
	}
	return cols
}

// containsColumn reports whether cols includes a column named colName.
func containsColumn(cols []*ast.Column, colName string) bool {
	for _, col := range cols {
		if col != nil && col.Name == colName {
			return true
		}
	}
	return false
}
