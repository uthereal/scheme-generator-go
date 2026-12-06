package parser

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ettle/strcase"

	"github.com/uthereal/scheme-generator-psql-go/internal/ast"
	"github.com/uthereal/scheme-generator-psql-go/internal/inflection"
)

// deriveBelongsToFieldName extracts a clean PascalCase field name from the
// foreign key column name by stripping common suffixes (_id, _uuid, _fk).
func deriveBelongsToFieldName(
	fk *ast.ForeignKey,
	fallbackModelName string,
) string {
	if len(fk.FkColumns) == 1 && fk.FkColumns[0] != nil {
		colName := strings.ToLower(fk.FkColumns[0].Name)
		suffixes := []string{"_id", "_uuid", "_fk"}
		trimmed := colName
		for _, suffix := range suffixes {
			if strings.HasSuffix(trimmed, suffix) {
				trimmed = strings.TrimSuffix(trimmed, suffix)
				break
			}
		}
		if trimmed != "" {
			return strcase.ToGoPascal(trimmed)
		}
	}
	return fallbackModelName
}

// deriveRelationFKPrefix extracts a PascalCase disambiguation prefix from a
// foreign key's column name(s), stripping common FK suffixes and the
// referenced table's singular name when present as a suffix.
func deriveRelationFKPrefix(
	fk *ast.ForeignKey,
	refTable *ast.Table,
) string {
	if len(fk.FkColumns) == 0 || fk.FkColumns[0] == nil {
		return ""
	}
	if len(fk.FkColumns) > 1 {
		parts := make([]string, 0, len(fk.FkColumns))
		for _, col := range fk.FkColumns {
			if col != nil {
				parts = append(parts, strcase.ToGoPascal(col.Name))
			}
		}
		return strings.Join(parts, "")
	}

	trimmed := strings.ToLower(fk.FkColumns[0].Name)
	for _, suffix := range []string{"_id", "_uuid", "_fk"} {
		if strings.HasSuffix(trimmed, suffix) {
			trimmed = strings.TrimSuffix(trimmed, suffix)
			break
		}
	}
	if refTable != nil && refTable.Name != "" {
		refSingular := strings.ToLower(inflection.Singular(refTable.Name))
		refSuffix := "_" + refSingular
		if strings.HasSuffix(trimmed, refSuffix) {
			candidate := strings.TrimSuffix(trimmed, refSuffix)
			if candidate != "" {
				trimmed = candidate
			}
		}
	}
	return strcase.ToGoPascal(trimmed)
}

// resolveFKTarget resolves the qualified name and target Table for a foreign
// key.
func resolveFKTarget(
	fk *ast.ForeignKey,
	mapQualifiedTableNameToTable map[string]*ast.Table,
) (string, *ast.Table, bool) {
	refScName := defaultSchemaName
	if fk.RefSchema != nil && fk.RefSchema.Name != "" {
		refScName = fk.RefSchema.Name
	}
	if fk.RefSchema == nil &&
		fk.RefTable.Schema != nil &&
		fk.RefTable.Schema.Name != "" {
		refScName = fk.RefTable.Schema.Name
	}

	refQualifiedName := fmt.Sprintf("%s.%s", refScName, fk.RefTable.Name)
	refTable, exists := mapQualifiedTableNameToTable[refQualifiedName]
	if !exists {
		refTable, exists = mapQualifiedTableNameToTable[fk.RefTable.Name]
		if !exists {
			return "", nil, false
		}
	}
	return refQualifiedName, refTable, true
}

// isUniqueFK reports whether fk's columns match a unique constraint or the
// primary key of tbl.
func isUniqueFK(tbl *ast.Table, fk *ast.ForeignKey) bool {
	for _, unique := range tbl.UniqueConstraints {
		if slices.Equal(unique.ColumnNames(), fk.FkColumnNames()) {
			return true
		}
	}
	return slices.Equal(
		ast.ColumnNames(tbl.PrimaryKey),
		fk.FkColumnNames(),
	)
}

// buildRelations analyzes foreign keys and constraints across all schemas and
// tables to populate BelongsTo, BelongsToMany, HasOne, and HasMany relations.
func (p *PostgresAccumulator) buildRelations() {
	var tables []*ast.Table
	mapQualifiedTableNameToTable := make(map[string]*ast.Table)
	mapModelNameToTable := make(map[string]*ast.Table)

	for _, sc := range p.mapSchemaNameToSchema {
		for _, tbl := range sc.Tables {
			tables = append(tables, tbl)
			qualifiedName := fmt.Sprintf("%s.%s", sc.Name, tbl.Name)
			mapQualifiedTableNameToTable[qualifiedName] = tbl
			_, exists := mapQualifiedTableNameToTable[tbl.Name]
			if !exists {
				mapQualifiedTableNameToTable[tbl.Name] = tbl
			}
		}
	}

	for _, tbl := range tables {
		mapModelNameToTable[tbl.ToGoModelName()] = tbl
	}

	mapQualifiedTableNameToBelongsTo := make(
		map[string][]*ast.RelationBelongsTo,
	)
	mapQualifiedTableNameToBelongsToMany := make(
		map[string][]*ast.RelationBelongsToMany,
	)
	mapQualifiedTableNameToHasOne := make(
		map[string][]*ast.RelationHasOne,
	)
	mapQualifiedTableNameToHasMany := make(
		map[string][]*ast.RelationHasMany,
	)
	mapQualifiedTableNameToIsPivot := make(map[string]bool)

	for _, tbl := range tables {
		qualifiedName := fmt.Sprintf("%s.%s", tbl.Schema.Name, tbl.Name)
		if len(tbl.ForeignKeys) == 2 {
			hasCompositePK := len(tbl.PrimaryKey) >= 2 ||
				(len(tbl.PrimaryKey) == 0 && len(tbl.UniqueConstraints) > 0)
			if hasCompositePK {
				mapQualifiedTableNameToIsPivot[qualifiedName] = true
			}
		}
	}

	for _, tbl := range tables {
		tblQualifiedName := fmt.Sprintf(
			"%s.%s",
			tbl.Schema.Name,
			tbl.Name,
		)
		if mapQualifiedTableNameToIsPivot[tblQualifiedName] {
			fk1 := tbl.ForeignKeys[0]
			fk2 := tbl.ForeignKeys[1]

			t1 := ""
			sc1 := defaultSchemaName
			if fk1.RefTable != nil {
				t1 = fk1.RefTable.Name
				if fk1.RefTable.Schema != nil {
					sc1 = fk1.RefTable.Schema.Name
				}
			}
			t2 := ""
			sc2 := defaultSchemaName
			if fk2.RefTable != nil {
				t2 = fk2.RefTable.Name
				if fk2.RefTable.Schema != nil {
					sc2 = fk2.RefTable.Schema.Name
				}
			}

			col1 := ""
			if len(fk1.FkColumns) > 0 && fk1.FkColumns[0] != nil {
				col1 = fk1.FkColumns[0].Name
			}
			col2 := ""
			if len(fk2.FkColumns) > 0 && fk2.FkColumns[0] != nil {
				col2 = fk2.FkColumns[0].Name
			}

			m1 := strcase.ToGoPascal(inflection.Singular(t1))
			m2 := strcase.ToGoPascal(inflection.Singular(t2))

			q1 := fmt.Sprintf("%s.%s", sc1, t1)
			q2 := fmt.Sprintf("%s.%s", sc2, t2)

			refT1, exists := mapQualifiedTableNameToTable[q1]
			if !exists {
				refT1, exists = mapQualifiedTableNameToTable[t1]
			}
			if exists {
				m1 = refT1.ToGoModelName()
			}

			refT2, exists := mapQualifiedTableNameToTable[q2]
			if !exists {
				refT2, exists = mapQualifiedTableNameToTable[t2]
			}
			if exists {
				m2 = refT2.ToGoModelName()
			}

			var childCol1 *ast.Column
			if len(fk2.RefColumns) > 0 {
				childCol1 = fk2.RefColumns[0]
			} else if refT2 != nil && len(refT2.PrimaryKey) > 0 {
				childCol1 = refT2.PrimaryKey[0]
			} else if refT2 != nil && len(refT2.Columns) > 0 {
				childCol1 = refT2.Columns[0]
			}

			var parentCol1 *ast.Column
			if len(fk1.RefColumns) > 0 {
				parentCol1 = fk1.RefColumns[0]
			} else if refT1 != nil && len(refT1.PrimaryKey) > 0 {
				parentCol1 = refT1.PrimaryKey[0]
			} else if refT1 != nil && len(refT1.Columns) > 0 {
				parentCol1 = refT1.Columns[0]
			}

			r1 := &ast.RelationBelongsToMany{
				Name:               strcase.ToGoPascal(t2),
				FieldName:          strcase.ToGoPascal(t2),
				ParentModel:        m1,
				ChildModel:         m2,
				ChildMutator:       m2 + "Mutator",
				ChildTable:         mapModelNameToTable[m2],
				JoinTableSchema:    tbl.Schema.Name,
				JoinTable:          tbl.Name,
				JoinTableFK1:       col1,
				JoinTableFK2:       col2,
				ChildForeignKeyCol: childCol1,
				ParentKeyCol:       parentCol1,
			}
			mapQualifiedTableNameToBelongsToMany[q1] = append(
				mapQualifiedTableNameToBelongsToMany[q1],
				r1,
			)

			r2 := &ast.RelationBelongsToMany{
				Name:               strcase.ToGoPascal(t1),
				FieldName:          strcase.ToGoPascal(t1),
				ParentModel:        m2,
				ChildModel:         m1,
				ChildMutator:       m1 + "Mutator",
				ChildTable:         mapModelNameToTable[m1],
				JoinTableSchema:    tbl.Schema.Name,
				JoinTable:          tbl.Name,
				JoinTableFK1:       col2,
				JoinTableFK2:       col1,
				ChildForeignKeyCol: parentCol1,
				ParentKeyCol:       childCol1,
			}
			mapQualifiedTableNameToBelongsToMany[q2] = append(
				mapQualifiedTableNameToBelongsToMany[q2],
				r2,
			)

			continue
		}

		hasOneCountByRef := make(map[string]int)
		hasManyCountByRef := make(map[string]int)
		for _, fk := range tbl.ForeignKeys {
			if fk.RefTable == nil {
				continue
			}
			refQualifiedName, _, exists := resolveFKTarget(
				fk,
				mapQualifiedTableNameToTable,
			)
			if !exists {
				continue
			}
			if isUniqueFK(tbl, fk) {
				hasOneCountByRef[refQualifiedName]++
			} else {
				hasManyCountByRef[refQualifiedName]++
			}
		}

		for _, fk := range tbl.ForeignKeys {
			if fk.RefTable == nil {
				continue
			}

			refQualifiedName, refTable, exists := resolveFKTarget(
				fk,
				mapQualifiedTableNameToTable,
			)
			if !exists {
				continue
			}

			bModel := tbl.ToGoModelName()
			aModel := refTable.ToGoModelName()

			isUnique := isUniqueFK(tbl, fk)

			var localKeys []*ast.Column
			if len(fk.RefColumns) > 0 {
				for _, col := range fk.RefColumns {
					for _, c := range refTable.Columns {
						if c.Name == col.Name {
							localKeys = append(localKeys, c)
							break
						}
					}
				}
			}
			if len(fk.RefColumns) == 0 {
				localKeys = refTable.PrimaryKey
			}
			if len(localKeys) == 0 && len(refTable.Columns) > 0 {
				localKeys = []*ast.Column{refTable.Columns[0]}
			}

			belongsToFieldName := deriveBelongsToFieldName(fk, aModel)
			existingBelongsTo := mapQualifiedTableNameToBelongsTo[tblQualifiedName]
			isCollision := false
			for _, existing := range existingBelongsTo {
				if existing.FieldName == belongsToFieldName {
					isCollision = true
					break
				}
			}
			if isCollision && len(fk.FkColumns) > 0 && fk.FkColumns[0] != nil {
				belongsToFieldName = fmt.Sprintf(
					"%s%s",
					belongsToFieldName,
					strcase.ToGoPascal(fk.FkColumns[0].Name),
				)
			}

			bRel := &ast.RelationBelongsTo{
				Name:           belongsToFieldName,
				FieldName:      belongsToFieldName,
				ParentModel:    bModel,
				ChildModel:     aModel,
				ChildMutator:   aModel + "Mutator",
				ChildTable:     refTable,
				ForeignKeyCols: fk.FkColumns,
				LocalKeyCols:   localKeys,
			}
			mapQualifiedTableNameToBelongsTo[tblQualifiedName] = append(
				mapQualifiedTableNameToBelongsTo[tblQualifiedName],
				bRel,
			)

			if isUnique {
				hasOneName := bModel
				if hasOneCountByRef[refQualifiedName] > 1 {
					prefix := deriveRelationFKPrefix(fk, refTable)
					if prefix != "" {
						hasOneName = prefix + bModel
					}
				}
				aRel := &ast.RelationHasOne{
					Name:           hasOneName,
					FieldName:      hasOneName,
					ParentModel:    aModel,
					ChildModel:     bModel,
					ChildMutator:   bModel + "Mutator",
					ChildTable:     tbl,
					ForeignKeyCols: fk.FkColumns,
					LocalKeyCols:   localKeys,
				}
				mapQualifiedTableNameToHasOne[refQualifiedName] = append(
					mapQualifiedTableNameToHasOne[refQualifiedName],
					aRel,
				)
				continue
			}

			hasManyName := strcase.ToGoPascal(inflection.Plural(tbl.Name))
			if hasManyCountByRef[refQualifiedName] > 1 {
				prefix := deriveRelationFKPrefix(fk, refTable)
				if prefix != "" {
					hasManyName = prefix + hasManyName
				}
			}
			aRel := &ast.RelationHasMany{
				Name:           hasManyName,
				FieldName:      hasManyName,
				ParentModel:    aModel,
				ChildModel:     bModel,
				ChildMutator:   bModel + "Mutator",
				ChildTable:     tbl,
				ForeignKeyCols: fk.FkColumns,
				LocalKeyCols:   localKeys,
			}
			mapQualifiedTableNameToHasMany[refQualifiedName] = append(
				mapQualifiedTableNameToHasMany[refQualifiedName],
				aRel,
			)
		}

	}

	for _, tbl := range tables {
		tblQualifiedName := fmt.Sprintf(
			"%s.%s",
			tbl.Schema.Name,
			tbl.Name,
		)
		tbl.BelongsTo = mapQualifiedTableNameToBelongsTo[tblQualifiedName]
		tbl.BelongsToMany = mapQualifiedTableNameToBelongsToMany[tblQualifiedName]
		tbl.HasOne = mapQualifiedTableNameToHasOne[tblQualifiedName]
		tbl.HasMany = mapQualifiedTableNameToHasMany[tblQualifiedName]
	}
}
